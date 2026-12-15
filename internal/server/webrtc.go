package server

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/pion/webrtc/v4"
)

// WebRTC transport (RP-03 / FASE 3): the data plane for large pushes travels
// over a Pion DataChannel while the control plane (manifest, ops, review,
// permissions) stays HTTP-only. One DataChannel transfers exactly one file;
// bytes land in the same uploadSession registry used by the chunked HTTP
// protocol, so resume and commit semantics are identical.
//
// Signaling is a single round trip through the existing HTTP server:
// POST /api/transport/offer carries the collaborator's offer and returns the
// owner's answer with all ICE candidates embedded (non-trickle).
//
// Wire protocol (DataChannel "espejosync", ordered/reliable):
//   C->O  text  {"t":"init", project_id,path,size,sha256,instance_id,instance_name}
//   O->C  text  {"t":"ready","offset":R}          (R>0 resumes a partial blob)
//   C->O  bin    [8-byte BE offset][chunk]        (chunks <= MaxChunkBytes)
//   O->C  text  {"t":"ack","offset":N}            after write+fsync
//   C->O  text  {"t":"complete"}
//   O->C  text  {"t":"done","change_id":X} | {"t":"error","error":"..."}
//
// Per-chunk SHA-256 is intentionally omitted here: SCTP (CRC32C) plus DTLS
// already guarantee integrity in order; the total hash is verified on commit,
// exactly like the HTTP path.

const webRTCChannelName = "espejosync"

// webrtcSettingHook lets tests tweak the setting engine (e.g. include
// loopback candidates); nil in production builds.
var webrtcSettingHook func(*webrtc.SettingEngine)

func newSyncPeerConnection() (*webrtc.PeerConnection, error) {
	cfg := webrtc.Configuration{} // LAN host candidates only; STUN optional later
	if webrtcSettingHook == nil {
		return webrtc.NewPeerConnection(cfg)
	}
	se := webrtc.SettingEngine{}
	webrtcSettingHook(&se)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	return api.NewPeerConnection(cfg)
}

type transportOfferRequest struct {
	ProjectID int64                     `json:"project_id"`
	SDP       webrtc.SessionDescription `json:"sdp"`
}

// handleTransportOffer answers a collaborator's WebRTC offer over HTTP
// (Basic Auth, same trust level as /api/sync/*).
func (h *SyncHandler) handleTransportOffer(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	var req transportOfferRequest
	if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil || req.ProjectID <= 0 || req.SDP.SDP == "" {
		jsonError(w, http.StatusBadRequest, "invalid offer")
		return
	}
	memberOK := false
	if member, err := h.memberFor(req.ProjectID, userID); err == nil && member != nil && member.Access == "rw" {
		memberOK = true
	}
	if !memberOK {
		memberOK = remoteApprovedMemberForCaller(h.Database, req.ProjectID, userID, r)
	}
	// qt5 Task 3b: a revoked DID token is fenced even where the token
	// branch would otherwise grant membership.
	if tokProj := GetTokenProject(r); tokProj > 0 && tokProj == req.ProjectID && tokenMemberRevoked(h.Database, req.ProjectID, GetTokenUser(r)) {
		jsonError(w, http.StatusForbidden, "acceso denegado: la membresía fue revocada")
		return
	}
	if !memberOK && GetTokenProject(r) == req.ProjectID {
		access := strings.TrimSpace(GetTokenAccess(r))
		if access == "" || access == "rw" {
			memberOK = true
		}
	}
	if !memberOK {
		jsonError(w, http.StatusForbidden, "access denied")
		return
	}

	pc, err := newSyncPeerConnection()
	if err != nil {
		slog.Warn("sync/webrtc: peer connection failed", "error", err)
		jsonError(w, http.StatusInternalServerError, "peer connection failed")
		return
	}
	// The handler must return as soon as the answer goes out; keep the peer
	// connection alive afterwards and let the data channel lifecycle (or a
	// safety timer) close it.
	handshakeOK := false
	defer func() {
		if !handshakeOK {
			pc.Close()
		}
	}()
	// Watchdog: drop connections that never open their data channel.
	watchdog := time.AfterFunc(10*time.Minute, func() { pc.Close() })
	defer watchdog.Stop()

	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		h.pumpDataChannel(pc, dc, userID, req.ProjectID, memberOK)
	})

	if err := pc.SetRemoteDescription(req.SDP); err != nil {
		jsonError(w, http.StatusBadRequest, "bad offer sdp")
		return
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "answer failed")
		return
	}
	gatherDone := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		jsonError(w, http.StatusInternalServerError, "local description failed")
		return
	}
	select {
	case <-gatherDone:
	case <-time.After(10 * time.Second):
		slog.Warn("sync/webrtc: ICE gathering timed out, answering anyway")
	}

	handshakeOK = true
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"sdp": pc.LocalDescription(),
	})
}

// pumpDataChannel drives the receive side of the wire protocol above.
func (h *SyncHandler) pumpDataChannel(pc *webrtc.PeerConnection, dc *webrtc.DataChannel, userID, projectID int64, memberOK bool) {
	var sess *uploadSession

	sendJSON := func(v map[string]interface{}) {
		b, _ := json.Marshal(v)
		if err := dc.SendText(string(b)); err != nil {
			slog.Debug("sync/webrtc: send failed", "error", err)
		}
	}
	fail := func(msg string) {
		slog.Warn("sync/webrtc: transfer failed", "user_id", userID, "error", msg)
		sendJSON(map[string]interface{}{"t": "error", "error": msg})
		dc.Close()
	}

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		defer func() {
			if rec := recover(); rec != nil {
				fail("internal error")
			}
		}()

		if !msg.IsString {
			// Binary frame: [8-byte BE offset][payload]
			if sess == nil {
				fail("init expected")
				return
			}
			if len(msg.Data) < 8 {
				fail("short frame")
				return
			}
			offset := int64(binary.BigEndian.Uint64(msg.Data[:8]))
			payload := msg.Data[8:]
			if len(payload) > maxChunkBytes {
				fail("chunk too large")
				return
			}

			uploadMu.Lock()
			expected := sess.Received
			if offset != expected {
				uploadMu.Unlock()
				sendJSON(map[string]interface{}{"t": "nack", "received": expected})
				return
			}
			uploadMu.Unlock()

			project, err := h.projectForUpload(sess.ProjectID)
			if err != nil {
				fail("project not found")
				return
			}
			blobPath := h.uploadBlobPath(projectDirFor(project, h.StorageRoot), sess.ID)
			f, err := os.OpenFile(blobPath, os.O_WRONLY, 0o644)
			if err != nil {
				fail("blob unavailable")
				return
			}
			if _, err := f.WriteAt(payload, offset); err != nil {
				f.Close()
				fail("write failed")
				return
			}
			f.Sync()
			f.Close()

			uploadMu.Lock()
			sess.Received = offset + int64(len(payload))
			touchSession(sess)
			received := sess.Received
			uploadMu.Unlock()

			sendJSON(map[string]interface{}{"t": "ack", "offset": received})
			return
		}

		// Control message (JSON text)
		var ctl struct {
			T            string `json:"t"`
			Path         string `json:"path"`
			Size         int64  `json:"size"`
			SHA256       string `json:"sha256"`
			InstanceID   string `json:"instance_id"`
			InstanceName string `json:"instance_name"`
			UploadID     string `json:"upload_id"`
		}
		if err := json.Unmarshal(msg.Data, &ctl); err != nil {
			fail("bad control message")
			return
		}
		switch ctl.T {
		case "init":
			if sess != nil {
				fail("already initialized")
				return
			}
			newSess, err := h.startUploadSession(userID, projectID, ctl.Path, "", ctl.Size, ctl.SHA256, ctl.InstanceID, ctl.InstanceName, memberOK)
			if err != nil {
				fail(err.Error())
				return
			}
			uploadMu.Lock()
			sess = newSess
			offset := sess.Received
			uploadMu.Unlock()
			slog.Info("sync/webrtc: init", "upload_id", sess.ID, "path", ctl.Path, "size", ctl.Size)
			sendJSON(map[string]interface{}{"t": "ready", "offset": offset, "upload_id": sess.ID})

		case "complete":
			if sess == nil {
				fail("init expected")
				return
			}
			changeID, err := h.commitUploadSession(sess, "webrtc")
			if err != nil {
				fail(err.Error())
				return
			}
			sendJSON(map[string]interface{}{"t": "done", "change_id": changeID})
			dc.Close()

		default:
			fail(fmt.Sprintf("unknown control %q", ctl.T))
		}
	})

	dc.OnClose(func() {
		pc.Close()
	})
}
