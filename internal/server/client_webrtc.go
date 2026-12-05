package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pion/webrtc/v4"

	"espejosync/internal/db"
)

// sendLargeFile pushes one file above sync.LargeFileThreshold using the
// transport configured in the local setting "transport_mode":
//   - "auto" (default): try WebRTC first; on handshake failure fall back to
//     the resumable HTTP chunk protocol. Failures after the first byte do NOT
//     fall back: both transports are resumable, so the next attempt continues.
//   - "http": always use the HTTP chunk protocol.
func (c *SyncClient) sendLargeFile(rp *db.RemoteProject, rel, shaHex string, size int64, instanceID, instanceName string) error {
	mode, err := c.Database.GetSetting("transport_mode")
	if err != nil || mode == "" {
		mode = "auto"
	}
	spec := SendSpec{Path: rel, Size: size, SHA256: shaHex, InstanceID: instanceID, InstanceName: instanceName}
	src := filepath.Join(rp.LocalPath, filepath.FromSlash(rel))
	progress := func(sent, total int64) { c.notifyProgress(rp, "push", "p2p", sent, total) }

	if mode != "http" {
		f, err := os.Open(src)
		if err != nil {
			return err
		}
		err = newWebRTCTransport(c).Send(context.Background(), rp, spec, f, progress)
		f.Close()
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrHandshakeFailed) {
			return err
		}
		slog.Info("sync/client: webrtc unavailable, falling back to http",
			"path", rel, "error", err)
	}

	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	// Uploads have no move origin; sendLargeMove passes the source path.
	return c.chunkUploadFile(rp, rel, "", shaHex, size, instanceID, instanceName)
}

// sendLargeFileWithClient is like sendLargeFile but forces the HTTP chunk
// protocol using the provided client factory (bypasses WebRTC entirely).
// Used for Tailcat tunnel fallback where we want deterministic transport.
func (c *SyncClient) sendLargeFileWithClient(rp *db.RemoteProject, rel, shaHex string, size int64, instanceID, instanceName string, clientFactory func(*db.RemoteProject, bool) *http.Client, baseURL string) error {
	src := filepath.Join(rp.LocalPath, filepath.FromSlash(rel))
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	// Uploads have no move origin; sendLargeMove passes the source path.
	return c.chunkUploadFileWithClient(rp, rel, "", shaHex, size, instanceID, instanceName, clientFactory, baseURL)
}

// FileTransport streams one large file's bytes to the owner. The control
// plane (delta computation, manifests, pending changes) never moves: only
// the byte pump is pluggable.
type FileTransport interface {
	Name() string
	// Send transfers the file. Implementations handle their own resume
	// discovery; a returned error means the transfer did NOT commit, so the
	// caller may retry with another transport.
	Send(ctx context.Context, rp *db.RemoteProject, spec SendSpec, f io.ReadSeeker, progress func(sent, total int64)) error
}

type SendSpec struct {
	Path         string
	Size         int64
	SHA256       string
	InstanceID   string
	InstanceName string
}

// ErrHandshakeFailed marks transport setup failures (signaling, ICE, data
// channel open) that justify falling back to HTTP transparently.
var ErrHandshakeFailed = fmt.Errorf("webrtc handshake failed")

// httpChunkTransport is the default byte pump: the resumable chunk protocol
// from FASE 2 over plain HTTP.
type httpChunkTransport struct{ client *SyncClient }

func (t *httpChunkTransport) Name() string { return "http" }

func (t *httpChunkTransport) Send(ctx context.Context, rp *db.RemoteProject, spec SendSpec, f io.ReadSeeker, progress func(sent, total int64)) error {
	if err := t.client.chunkUploadFile(rp, spec.Path, "", spec.SHA256, spec.Size, spec.InstanceID, spec.InstanceName); err != nil {
		return err
	}
	if progress != nil {
		progress(spec.Size, spec.Size)
	}
	return nil
}

// webRTCTransport pumps bytes through a Pion DataChannel signaled over the
// owner's /api/transport/offer endpoint.
type webRTCTransport struct {
	client     *SyncClient
	dcOpenWait time.Duration // wait for the channel to reach open state
	stallLimit time.Duration // max silence while waiting for acks/done
}

func newWebRTCTransport(client *SyncClient) *webRTCTransport {
	return &webRTCTransport{client: client, dcOpenWait: 20 * time.Second, stallLimit: 60 * time.Second}
}

func (t *webRTCTransport) Name() string { return "p2p" }

const (
	dcChunkSize   = 64 << 10 // 64 KiB per frame (see P2P-TRANSPORT.md)
	dcMaxBuffer   = 4 << 20  // pause when BufferedAmount exceeds 4 MiB
	dcMaxInFlight = 64       // at most 64 unacked chunks (another 4 MiB)
	dcChannelName = "espejosync"
)

func (t *webRTCTransport) Send(ctx context.Context, rp *db.RemoteProject, spec SendSpec, f io.ReadSeeker, progress func(sent, total int64)) error {
	pc, err := newSyncPeerConnection()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
	}
	defer pc.Close()

	openCh := make(chan struct{})
	var dc *webrtc.DataChannel
	dc, err = pc.CreateDataChannel(dcChannelName, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
	}
	dc.OnOpen(func() { close(openCh) })

	msgs := make(chan webrtc.DataChannelMessage, 256)
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		select {
		case msgs <- m:
		default:
			slog.Warn("sync/webrtc: message queue full, dropping")
		}
	})

	// --- signaling: offer -> POST /api/transport/offer -> answer ---
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
	}
	gatherDone := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		return fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
	}
	select {
	case <-gatherDone:
	case <-time.After(10 * time.Second):
		return fmt.Errorf("%w: ICE gathering timeout", ErrHandshakeFailed)
	}

	answerSDP, err := t.postOffer(rp, spec.Path, pc.LocalDescription())
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
	}
	var answer webrtc.SessionDescription
	if err := json.Unmarshal(answerSDP, &answer); err != nil || answer.SDP == "" {
		return fmt.Errorf("%w: bad answer", ErrHandshakeFailed)
	}
	if err := pc.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("%w: %v", ErrHandshakeFailed, err)
	}

	select {
	case <-openCh:
	case <-time.After(t.dcOpenWait):
		return fmt.Errorf("%w: data channel never opened", ErrHandshakeFailed)
	}
	slog.Info("sync/webrtc: data channel open", "path", spec.Path, "size", spec.Size)

	// From here on the handshake succeeded; failures are real transfer errors.

	sendJSON := func(v map[string]interface{}) error {
		b, _ := json.Marshal(v)
		return dc.SendText(string(b))
	}

	waitMsg := func(pred func(webrtc.DataChannelMessage) bool) (webrtc.DataChannelMessage, error) {
		deadline := time.After(t.stallLimit)
		for {
			select {
			case m := <-msgs:
				if pred(m) {
					return m, nil
				}
			case <-deadline:
				return webrtc.DataChannelMessage{}, fmt.Errorf("stalled waiting for peer")
			case <-ctx.Done():
				return webrtc.DataChannelMessage{}, ctx.Err()
			}
		}
	}

	ctlOf := func(m webrtc.DataChannelMessage) map[string]interface{} {
		if !m.IsString {
			return nil
		}
		var v map[string]interface{}
		json.Unmarshal(m.Data, &v)
		return v
	}

	// init -> ready (resume offset)
	if err := sendJSON(map[string]interface{}{
		"t": "init", "project_id": rp.ProjectID,
		"path": spec.Path, "size": spec.Size, "sha256": spec.SHA256,
		"instance_id": spec.InstanceID, "instance_name": spec.InstanceName,
	}); err != nil {
		return err
	}
	m, err := waitMsg(func(m webrtc.DataChannelMessage) bool { v := ctlOf(m); return v != nil && v["t"] == "ready" })
	if err != nil {
		return err
	}
	ready := ctlOf(m)
	offset, _ := ready["offset"].(float64)
	start := int64(offset)
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return err
	}
	if start > 0 {
		slog.Info("sync/webrtc: resuming", "path", spec.Path, "offset", start)
	}

	buf := make([]byte, dcChunkSize)
	frame := make([]byte, 8+dcChunkSize)
	sent := start
	inFlight := 0

	for sent < spec.Size {
		n, rerr := io.ReadFull(f, buf)
		if n == 0 && rerr != nil {
			return rerr
		}
		chunk := buf[:n]

		for inFlight >= dcMaxInFlight {
			if err := awaitAck(msgs, &inFlight, t.stallLimit, ctx.Done()); err != nil {
				return err
			}
		}
		for dc.BufferedAmount() > dcMaxBuffer {
			time.Sleep(10 * time.Millisecond)
		}

		binary.BigEndian.PutUint64(frame[:8], uint64(sent))
		copy(frame[8:], chunk)
		if err := dc.Send(frame[:8+n]); err != nil {
			return fmt.Errorf("data channel send failed: %w", err)
		}
		inFlight++
		sent += int64(n)

		// Drain any acks that arrived early to keep the window accurate.
		for drained := true; drained; {
			select {
			case m := <-msgs:
				if v := ctlOf(m); v != nil && v["t"] == "error" {
					errStr, _ := v["error"].(string)
					return fmt.Errorf("owner rejected transfer: %s", errStr)
				}
				inFlight--
			default:
				drained = false
			}
		}

		if progress != nil {
			progress(sent, spec.Size)
		}
	}
	for inFlight > 0 {
		if err := awaitAck(msgs, &inFlight, t.stallLimit, ctx.Done()); err != nil {
			return err
		}
	}

	if err := sendJSON(map[string]interface{}{"t": "complete"}); err != nil {
		return err
	}
	done, err := waitMsg(func(m webrtc.DataChannelMessage) bool {
		v := ctlOf(m)
		return v != nil && (v["t"] == "done" || v["t"] == "error")
	})
	if err != nil {
		return err
	}
	v := ctlOf(done)
	if v["t"] == "error" {
		errStr, _ := v["error"].(string)
		return fmt.Errorf("owner rejected transfer: %s", errStr)
	}
	changeID, _ := v["change_id"].(float64)
	slog.Info("sync/webrtc: transfer committed", "path", spec.Path, "change_id", changeID)
	return nil
}

// awaitAck consumes messages until one ack arrives, shrinking the window.
func awaitAck(msgs <-chan webrtc.DataChannelMessage, inFlight *int, stall time.Duration, done <-chan struct{}) error {
	timeout := time.After(stall)
	for {
		select {
		case m := <-msgs:
			if m.IsString {
				var v map[string]interface{}
				json.Unmarshal(m.Data, &v)
				switch v["t"] {
				case "ack":
					*inFlight--
					return nil
				case "nack":
					return fmt.Errorf("owner offset mismatch")
				case "error":
					errStr, _ := v["error"].(string)
					return fmt.Errorf("owner rejected transfer: %s", errStr)
				}
			}
		case <-timeout:
			return fmt.Errorf("stalled waiting for ack")
		case <-done:
			return context.Canceled
		}
	}
}

func (t *webRTCTransport) postOffer(rp *db.RemoteProject, path string, offer *webrtc.SessionDescription) ([]byte, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"project_id": rp.ProjectID,
		"path":       path,
		"sdp":        offer,
	})
	url := strings.TrimSuffix(rp.ServerURL, "/") + "/api/transport/offer"
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(rp.Username, rp.Password)
	client := t.client.clientFor(rp, false)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("signaling rejected (%d)", resp.StatusCode)
	}
	var out struct {
		SDP json.RawMessage `json:"sdp"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, err
	}
	return out.SDP, nil
}
