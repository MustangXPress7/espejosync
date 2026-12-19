package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// Grupo sync de SyncClient: nucleo sync (push/pull/chunked/download/accept-reject con stamps D-19 inline), extraido de client.go
// byte-identico (fase 22.9 plan 03, Q25-01). El struct SyncClient
// con clientFor/tailcatClientFor, los guards begin/endPull y los
// helpers multi-grupo quedan intactos en client.go: aqui solo
// viven movidos tal cual:
//   - PushChanges
//   - sendLargeMove
//   - chunkUploadFile
//   - localFileMatchesIntact
//   - repairRemoteProjectName
//   - PullChanges
//   - checkAndHandleConflict
//   - copyFile
//   - registerTrashed
//   - AcceptIncomingChanges
//   - RejectIncomingChanges
//   - downloadFile
//   - downloadPartialMeta
//   - marshal
//   - setHiddenFile
//   - progressWriter
//   - Write
//   - progressReader
//   - Read

// setReadAuth attaches the authority-signed invite token when the remote
// project carries one. It is used ONLY by the read calls (manifest, pull,
// file); push, upload and every other write path keep SetBasicAuth unchanged.
// A nil database or a missing row falls back to Basic Auth, so older peers and
// rows without a token keep byte-identical behaviour.
func (c *SyncClient) setReadAuth(req *http.Request, rp *db.RemoteProject) {
	if c.Database != nil {
		if token, err := c.Database.GetRemoteProjectInviteToken(int64(rp.ID)); err == nil {
			if token = strings.TrimSpace(token); token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
				return
			}
		}
	}
	// 24.15-09 (G-24.15-4E): the owner's own-register tracking row carries
	// only the server's display name as username with an empty password
	// (server_remote_own_register.go) — a dead end. When the row has no
	// usable pair, fall back to the hosted pair persisted in THIS node's
	// settings at host/accept time. The token above still wins, and a
	// complete row pair is never overridden.
	if rp.Username == "" || rp.Password == "" {
		if user, pass, ok := c.hostedSettingsPair(rp); ok {
			req.SetBasicAuth(user, pass)
			return
		}
	}
	req.SetBasicAuth(rp.Username, rp.Password)
}

// hostedSettingsPair returns the custodian-issued hosted pair persisted in
// THIS node's settings at host/accept time (24.15-09), when complete. It is
// the same stored fallback setReadAuth replays for incomplete row pairs;
// the 401 recovery below consults it before refusing to drop a dead token.
func (c *SyncClient) hostedSettingsPair(rp *db.RemoteProject) (string, string, bool) {
	if c == nil || c.Database == nil || rp == nil || rp.ProjectID == 0 {
		return "", "", false
	}
	user, uerr := getHostedSyncUserSetting(c.Database, rp)
	pass, perr := getHostedSyncPassSetting(c.Database, rp)
	if uerr == nil && perr == nil && strings.TrimSpace(user) != "" && strings.TrimSpace(pass) != "" {
		return user, pass, true
	}
	return "", "", false
}

// isOwnRegisterShape reports whether rp is the OWNER's own-register
// tracking row ("sent to server") rather than a joined collaborator row:
// a server_url and project id are present, there is NO local workspace
// (LocalPath empty — the backend mirror of the projects-dashboard.js
// discriminator), it was not revoked, and the row itself carries no
// complete sync pair (the own-register writer stores only the server
// name with an empty password; its usable credential is the stored
// invite token or the hosted pair in settings). A joined row with a
// complete pair but no folder does NOT match: it keeps aborting.
func isOwnRegisterShape(rp *db.RemoteProject) bool {
	return rp != nil && rp.ServerURL != "" && rp.ProjectID != 0 &&
		rp.LocalPath == "" && rp.RevokedAt == nil &&
		(rp.Username == "" || rp.Password == "")
}

// localTreeEmpty reports whether a project folder holds no user files. The
// internal .espejosync bookkeeping folder is ignored: a folder that only has
// staging metadata still means the mirror is empty (23.19-fix).
func localTreeEmpty(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false // unreadable: let the normal error path report it
	}
	for _, entry := range entries {
		if entry.Name() != ".espejosync" {
			return false
		}
	}
	// A reviewed-mode mirror keeps its content in .espejosync/inbox. That is a
	// healthy mirror, not a broken one — the ETag fast path must still work.
	if staged, err := os.ReadDir(filepath.Join(dir, ".espejosync", "inbox")); err == nil && len(staged) > 0 {
		return false
	}
	return true
}

// rulesFingerprintKey names the stored snapshot of the custodian's effective
// extension rules for one remote share. It lives in the existing KV settings
// table: no new column, table or endpoint (INV-18).
func rulesFingerprintKey(rp *db.RemoteProject) string {
	if rp == nil {
		return "sync_rules_fingerprint:0"
	}
	// G-24.15-5A: key by the stable global identity so a transferred or
	// recreated local row keeps its rules fingerprint.
	if strings.TrimSpace(rp.GlobalProjectID) != "" {
		return "sync_rules_fingerprint:" + strings.TrimSpace(rp.GlobalProjectID)
	}
	return fmt.Sprintf("sync_rules_fingerprint:%d", rp.ID)
}

// wireGlobalProjectID returns the global identity a sync request to this
// row's server may carry (SC3). AddRemoteProject prefills
// remote_projects.global_project_id from a same-int LOCAL project; on a
// bridge node that local project is the mirror itself, so the prefilled
// value names the mirror, not the owner's project — sending it makes the
// owner refuse a perfectly good legacy request with 404. A bridge mirror
// whose gid differs from its local mirror project's gid carries a signed
// authority binding and sends it normally; every non-mirror row sends its
// stored gid exactly as before.
func (c *SyncClient) wireGlobalProjectID(rp *db.RemoteProject) string {
	if c == nil || rp == nil {
		return ""
	}
	gid := strings.TrimSpace(rp.GlobalProjectID)
	if gid == "" || c.Database == nil || !c.isBridgeMirror(rp) {
		return gid
	}
	state, err := c.Database.GetBridgeStateByRemote(int64(rp.ID))
	if err != nil || state == nil || state.LocalProjectID == 0 {
		return gid
	}
	localGID, err := c.Database.GlobalIDForProject(state.LocalProjectID)
	if err == nil && strings.EqualFold(strings.TrimSpace(localGID), gid) {
		return ""
	}
	return gid
}

// clearRejectedReadToken drops an invite token the custodian just rejected
// with 401. The row keeps its sync credentials — or, for token-only rows,
// this node's hosted settings pair — so the very next read falls back to
// Basic Auth instead of replaying an expired token forever. It is a
// transport-level repair only: no membership, grant or approval is changed
// (INV-01/10).
func (c *SyncClient) clearRejectedReadToken(rp *db.RemoteProject) bool {
	if c.Database == nil || rp == nil {
		return false
	}
	// 23.19-fix (bug report "fuerzo y se desconecta"): never drop the only
	// credential. Rows created by an offline token join can carry a token but
	// no Basic Auth pair; clearing it there leaves the share unable to
	// authenticate at all, so its last_seen_at stops advancing and the UI
	// shows "Sin señal" forever. Keep the token and surface the 401 honestly.
	// 24.15-13 (S5): the hosted settings pair counts as a fallback that can
	// take over — setReadAuth already replays it for incomplete row pairs,
	// so refusing to clear here wedged token-only rows forever after the
	// first token invalidation even though a usable stored pair existed.
	if strings.TrimSpace(rp.Username) == "" || strings.TrimSpace(rp.Password) == "" {
		if _, _, hasSettings := c.hostedSettingsPair(rp); !hasSettings {
			slog.Warn("sync/pull: rejected invite token kept because no sync credentials can take over",
				"rp_id", rp.ID)
			return false
		}
	}
	token, err := c.Database.GetRemoteProjectInviteToken(int64(rp.ID))
	if err != nil || strings.TrimSpace(token) == "" {
		return false
	}
	if err := c.Database.SetRemoteProjectInviteToken(int64(rp.ID), ""); err != nil {
		slog.Warn("sync/pull: failed to clear rejected invite token", "rp_id", rp.ID, "error", err)
		return false
	}
	slog.Warn("sync/pull: stored invite token rejected; falling back to sync credentials", "rp_id", rp.ID)
	return true
}

// adoptHostedSettingsPair replaces a complete row pair the custodian just
// rejected (401) with the hosted pair persisted in this node's settings at
// host/accept time. It fires only after a real 401 and only when the stored
// settings pair differs; the retry is still authenticated by the custodian,
// so a wrong settings pair simply 401s again (INV-12/13: no credential is
// invented here, only the already-stored copy is replayed).
func (c *SyncClient) adoptHostedSettingsPair(rp *db.RemoteProject) bool {
	if c == nil || c.Database == nil || rp == nil {
		return false
	}
	if strings.TrimSpace(rp.Username) == "" || strings.TrimSpace(rp.Password) == "" {
		// Incomplete row pair: setReadAuth already falls back to the
		// settings pair, so a 401 against it cannot be healed by adopting.
		return false
	}
	user, pass, ok := c.hostedSettingsPair(rp)
	if !ok || (user == rp.Username && pass == rp.Password) {
		return false
	}
	if err := c.Database.SetRemoteProjectCredentials(int64(rp.ID), user, pass); err != nil {
		slog.Warn("sync/auth: failed to persist hosted settings credentials after 401", "rp_id", rp.ID, "error", err)
		return false
	}
	rp.Username = user
	rp.Password = pass
	c.ResetBridgeAuth(int64(rp.ID))
	slog.Warn("sync/auth: stored credentials rejected; falling back to hosted settings credentials", "rp_id", rp.ID)
	return true
}

// recoverRejectedAuthAfter401 advances the stored-credential fallback chain
// by one step after a 401 and reports whether a retry is worthwhile: first
// drop a rejected invite token when a fallback pair exists (row pair or
// hosted settings pair), then adopt the settings pair over a rejected row
// pair. Callers bound the attempts; this helper never claims success itself.
func (c *SyncClient) recoverRejectedAuthAfter401(rp *db.RemoteProject) bool {
	if c.clearRejectedReadToken(rp) {
		return true
	}
	return c.adoptHostedSettingsPair(rp)
}

// PushChanges computes the delta between the collaborator's local folder and
// the last state the owner knows, then submits it for review. The delta base
// is the outgoing manifest (the real local folder state as last shared), never
// the owner's tree, so content still pending acceptance is not echoed back.
//
// Files above sync.LargeFileThreshold bypass the multipart body and travel
// through the resumable chunk protocol; each one is recorded in the outgoing
// manifest as soon as it completes so a failed push never re-sends finished
// multi-GB files.
func (c *SyncClient) PushChanges(rp *db.RemoteProject) (int, error) {
	return c.PushChangesWithNote(rp, "")
}

// PushChangesWithNote is like PushChanges but attaches an optional human note
// (24.19-03) that the owner-side push handler stores with each created change.
func (c *SyncClient) PushChangesWithNote(rp *db.RemoteProject, note string) (int, error) {
	return c.pushChanges(rp, c.clientFor, note)
}

// PushChangesWithTunnel is like PushChanges but forces the Tailcat tunnel
// transport (no direct LAN probe). Used as a fallback when direct push fails
// but the remote project has a Tailcat address configured.
func (c *SyncClient) PushChangesWithTunnel(rp *db.RemoteProject) (int, error) {
	return c.PushChangesWithTunnelWithNote(rp, "")
}

// PushChangesWithTunnelWithNote is like PushChangesWithTunnel but attaches an
// optional human note (24.19-03).
func (c *SyncClient) PushChangesWithTunnelWithNote(rp *db.RemoteProject, note string) (int, error) {
	// When using the tunnel, the HTTP request URL must point to the owner's
	// localhost through the tunnel (not the LAN ServerURL).
	dialPort := tailcatDialPort(rp)
	tunnelBaseURL := fmt.Sprintf("http://localhost:%d", dialPort)
	return c.pushChangesWithBaseURL(rp, c.tunnelClientFor, tunnelBaseURL, note)
}

// pushChanges is the internal implementation shared by PushChanges and
// PushChangesWithTunnel. clientFactory provides the HTTP client to use for
// all transport (multipart push, chunked uploads, moves).
func (c *SyncClient) pushChanges(rp *db.RemoteProject, clientFactory func(*db.RemoteProject, bool) *http.Client, note string) (int, error) {
	return c.pushChangesWithBaseURL(rp, clientFactory, strings.TrimSuffix(rp.ServerURL, "/"), note)
}

// pushChangesWithBaseURL is like pushChanges but allows specifying a custom
// base URL for the HTTP requests. This is needed for Tailcat tunnel fallback
// where the dial goes through the tunnel to the owner's localhost, but the
// ServerURL still points to the LAN address.
func (c *SyncClient) pushChangesWithBaseURL(rp *db.RemoteProject, clientFactory func(*db.RemoteProject, bool) *http.Client, baseURL string, note string) (int, error) {
	startTotal := time.Now()
	slog.Info("push pipeline", "stage", "push_start", "rp_id", rp.ID, "project_id", rp.ProjectID, "is_bridge", rp.IsBridge)

	if rp.LocalPath == "" {
		return 0, fmt.Errorf("no local folder configured for this project")
	}
	if rp.RevokedAt != nil {
		return 0, fmt.Errorf("this share was revoked")
	}
	if rp.Access != "rw" {
		return 0, fmt.Errorf("read-only project cannot push changes")
	}
	if rp.IsBridge {
		// The collaborator is offline from the owner; push to the bridge
		// node instead (store-and-forward).
		slog.Info("push pipeline", "stage", "push_bridge_mode", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds())
		return c.BridgePush(rp)
	}

	slog.Info("push pipeline", "stage", "push_delta_compute_start", "rp_id", rp.ID, "project_id", rp.ProjectID)

	base, _ := sync.LoadManifest(rp.OutgoingManifest)
	localManifest, err := sync.ComputeManifestCached(rp.LocalPath, base)
	if err != nil {
		slog.Info("push pipeline", "stage", "push_delta_compute_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "error", err)
		return 0, err
	}
	ops := sync.ComputeDelta(localManifest, base)
	if len(ops) == 0 {
		slog.Info("push pipeline", "stage", "push_delta_compute_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "ops", 0)
		return 0, nil
	}

	slog.Info("push pipeline", "stage", "push_delta_compute_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "ops", len(ops))

	instanceID, _ := c.Database.GetOrCreateInstanceID()
	instanceName := c.Database.GetInstanceName()

	sentCount := 0
	knownOutgoing := make(sync.Manifest, len(base))
	for k, v := range base {
		knownOutgoing[k] = v
	}
	var rest []sync.Op
	for _, op := range ops {
		if op.Type == "move" {
			// All moves (regardless of size) go through the chunked-resumable
			// protocol. This avoids the multipart 1000-part limit and provides
			// resumability. The session carries the move's source path so
			// completion stages a move pending change at the destination.
			meta := localManifest[op.Path]
			if err := c.sendLargeMoveWithClient(rp, op.Path, op.TargetPath, meta.Hash, op.Size, instanceID, instanceName, clientFactory, baseURL, note); err != nil {
				return sentCount, fmt.Errorf("move of %s failed: %w", op.Path, err)
			}
			// The source path no longer exists locally; drop it from
			// the outgoing manifest so the next delta does not emit a
			// delete for a path the owner already removes at review.
			delete(knownOutgoing, op.TargetPath)
			knownOutgoing[op.Path] = meta
			c.Database.SetRemoteProjectOutgoingManifest(int64(rp.ID), knownOutgoing.Marshal())
			// Presence (D-19): the chunk protocol round trip just completed —
			// a real exchange, so presence moves.
			c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
			sentCount++
			continue
		}
		if op.Type == "upload" && op.Size > sync.LargeFileThreshold {
			meta := localManifest[op.Path]
			if err := c.sendLargeFileWithClient(rp, op.Path, meta.Hash, op.Size, instanceID, instanceName, clientFactory, baseURL, note); err != nil {
				return sentCount, fmt.Errorf("upload of %s failed: %w", op.Path, err)
			}
			knownOutgoing[op.Path] = meta
			c.Database.SetRemoteProjectOutgoingManifest(int64(rp.ID), knownOutgoing.Marshal())
			// Presence (D-19): the chunk protocol round trip just completed —
			// a real exchange, so presence moves.
			c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
			sentCount++
			continue
		}
		rest = append(rest, op)
	}

	if len(rest) > 0 {
		slog.Info("push pipeline", "stage", "push_multipart_start", "rp_id", rp.ID, "project_id", rp.ProjectID, "ops", len(rest), "duration_ms", time.Since(startTotal).Milliseconds())
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", strconv.FormatInt(rp.ProjectID, 10))
		if gid := c.wireGlobalProjectID(rp); gid != "" {
			mw.WriteField("global_project_id", gid)
		}
		mw.WriteField("manifest", localManifest.Marshal())
		opsJSON, _ := json.Marshal(rest)
		mw.WriteField("ops", string(opsJSON))
		// 23.19-11: transport the resolved persistent classification so the
		// custodio can serve auto-sync files with the authority offline.
		if marks, merr := c.Database.ListPersistent(rp.ProjectID); merr == nil {
			transported := make([]map[string]string, 0, len(marks))
			for _, mark := range marks {
				if !mark.AutoSync || !db.ValidPersistentKind(mark.Kind) {
					continue
				}
				transported = append(transported, map[string]string{"path": mark.ResourcePath, "kind": mark.Kind})
			}
			if encoded, jerr := json.Marshal(transported); jerr == nil {
				mw.WriteField("persistent_marks", string(encoded))
			}
		}
		mw.WriteField("instance_id", instanceID)
		mw.WriteField("instance_name", instanceName)
		if strings.TrimSpace(note) != "" {
			mw.WriteField("note", strings.TrimSpace(note))
		}

		for _, op := range rest {
			if op.Type != "upload" && op.Type != "move" {
				continue
			}
			src := filepath.Join(rp.LocalPath, filepath.FromSlash(op.Path))
			f, err := os.Open(src)
			if err != nil {
				mw.Close()
				return sentCount, fmt.Errorf("failed to read %s: %w", op.Path, err)
			}
			part, err := mw.CreateFormFile(op.Path, filepath.Base(op.Path))
			if err != nil {
				f.Close()
				mw.Close()
				return sentCount, err
			}
			// 24.15-11 (S1/Z4): no progress reporting here — this copy only
			// fills the in-memory multipart buffer, so reporting it froze
			// the panel at bytes==total before any network byte moved.
			// Progress is reported against the real HTTP request body in
			// reqFactory below.
			if _, err := io.Copy(part, f); err != nil {
				f.Close()
				mw.Close()
				return sentCount, err
			}
			f.Close()
		}
		mw.Close()

		// Build replayable request body for retry
		reqBody := body.Bytes()
		contentType := mw.FormDataContentType()
		url := baseURL + "/api/sync/push"
		reqFactory := func() (*http.Request, error) {
			// 24.15-11 (S1/Z4): track the actual wire transmission — the
			// transport reads this wrapper as it sends the multipart body,
			// and each retry factory call starts a fresh reader/counter.
			pr := &progressReader{r: bytes.NewReader(reqBody), total: int64(len(reqBody)), rp: rp, c: c}
			req, err := http.NewRequest("POST", url, pr)
			if err != nil {
				return nil, err
			}
			req.ContentLength = int64(len(reqBody))
			req.Header.Set("Content-Type", contentType)
			// B+C: the signed token is now a write grant too, so the push path
			// uses the same token-first auth as reads. Rows without a token
			// keep Basic Auth unchanged.
			c.setReadAuth(req, rp)
			return req, nil
		}

		slog.Info("push pipeline", "stage", "push_http_request_start", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds())
		resp, err := DoWithRetry(context.Background(), clientFactory(rp, true), reqFactory, DefaultRetryConfig())
		if err != nil {
			slog.Info("push pipeline", "stage", "push_http_request_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "error", err)
			return sentCount, err
		}
		// 24.15-13 (S5): push shares pull's token-first auth (setReadAuth in
		// reqFactory), so it shares the bounded 401 recovery too — drop a
		// rejected token or adopt the hosted settings pair and retry —
		// instead of wedging on the first invalidation forever.
		for attempt := 0; resp.StatusCode == http.StatusUnauthorized && attempt < 2; attempt++ {
			if !c.recoverRejectedAuthAfter401(rp) {
				break
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			resp, err = DoWithRetry(context.Background(), clientFactory(rp, true), reqFactory, DefaultRetryConfig())
			if err != nil {
				slog.Info("push pipeline", "stage", "push_http_request_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "error", err)
				return sentCount, err
			}
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			respBody, _ := io.ReadAll(resp.Body)
			slog.Info("push pipeline", "stage", "push_http_request_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "status", resp.StatusCode, "error", strings.TrimSpace(string(respBody)))
			return sentCount, fmt.Errorf("push rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
		}

		slog.Info("push pipeline", "stage", "push_http_request_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "status", resp.StatusCode)

		// The owner now knows our folder state as of this push.
		c.Database.SetRemoteProjectOutgoingManifest(int64(rp.ID), localManifest.Marshal())
		// Presence (D-19): the push round trip completed successfully.
		c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
		sentCount += len(rest)
	}
	slog.Info("push pipeline", "stage", "push_end", "rp_id", rp.ID, "project_id", rp.ProjectID, "duration_ms", time.Since(startTotal).Milliseconds(), "sent", sentCount)
	return sentCount, nil
}

// sendLargeMove pushes one renamed file above sync.LargeFileThreshold through
// the same resumable chunk session the upload leg uses (D-21): identical
// init/chunk/status/complete contract, one extra field at init — the move's
// source path — so completion records a move pending change at the
// destination. It deliberately never tries the WebRTC transport: the WebRTC
// control channel has no source-path field, and a move that completed as a
// plain upload would leave the owner's old path behind forever.
func (c *SyncClient) sendLargeMove(rp *db.RemoteProject, rel, sourcePath, shaHex string, size int64, instanceID, instanceName string) error {
	return c.sendLargeMoveWithClient(rp, rel, sourcePath, shaHex, size, instanceID, instanceName, c.clientFor, "", "")
}

// sendLargeMoveWithClient is like sendLargeMove but uses the provided client
// factory for all HTTP transport.
func (c *SyncClient) sendLargeMoveWithClient(rp *db.RemoteProject, rel, sourcePath, shaHex string, size int64, instanceID, instanceName string, clientFactory func(*db.RemoteProject, bool) *http.Client, baseURL string, note string) error {
	return c.chunkUploadFileWithClient(rp, rel, sourcePath, shaHex, size, instanceID, instanceName, clientFactory, baseURL, note)
}

// chunkUploadFile sends one large file through /api/sync/upload/{init,chunk,
// status,complete}. Chunks are verified by the server via X-Chunk-Sha256 and
// appended sequentially; a 409 response resyncs the offset for resume.
// sourcePath is empty for uploads and carries the move's old path for
// moves.
func (c *SyncClient) chunkUploadFile(rp *db.RemoteProject, rel, sourcePath, shaHex string, size int64, instanceID, instanceName string) error {
	return c.chunkUploadFileWithClient(rp, rel, sourcePath, shaHex, size, instanceID, instanceName, c.clientFor, "", "")
}

// chunkUploadFileWithClient is like chunkUploadFile but uses the provided
// client factory for all HTTP transport. If baseURL is empty, falls back to
// rp.ServerURL.
func (c *SyncClient) chunkUploadFileWithClient(rp *db.RemoteProject, rel, sourcePath, shaHex string, size int64, instanceID, instanceName string, clientFactory func(*db.RemoteProject, bool) *http.Client, baseURL string, note string) error {
	if baseURL == "" {
		baseURL = strings.TrimSuffix(rp.ServerURL, "/")
	}
	client := clientFactory(rp, true)

	// Helper to execute a request with 429 retry
	doWithRetry := func(reqFactory func() (*http.Request, error)) (*http.Response, error) {
		return DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
	}

	// Init request. source_path is only sent for moves so the upload leg's
	// request body stays byte-identical to what it has always sent.
	initPayload := map[string]interface{}{
		"project_id":    rp.ProjectID,
		"path":          rel,
		"size":          size,
		"sha256":        shaHex,
		"instance_id":   instanceID,
		"instance_name": instanceName,
	}
	if gid := c.wireGlobalProjectID(rp); gid != "" {
		initPayload["global_project_id"] = gid
	}
	if sourcePath != "" {
		initPayload["source_path"] = sourcePath
	}
	if strings.TrimSpace(note) != "" {
		initPayload["note"] = strings.TrimSpace(note)
	}
	initBody, _ := json.Marshal(initPayload)
	initReqBody := initBody
	initReqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("POST", baseURL+"/api/sync/upload/init", bytes.NewReader(initReqBody))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth(rp.Username, rp.Password)
		return req, nil
	}

	resp, err := doWithRetry(initReqFactory)
	if err != nil {
		return err
	}
	initBodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upload init rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(initBodyBytes)))
	}
	var init struct {
		UploadID  string `json:"upload_id"`
		ChunkSize int    `json:"chunk_size"`
	}
	if err := json.Unmarshal(initBodyBytes, &init); err != nil {
		return err
	}
	chunkSize := init.ChunkSize
	if chunkSize <= 0 || chunkSize > maxChunkBytes-(1<<20) {
		chunkSize = sync.ChunkSize
	}

	full := filepath.Join(rp.LocalPath, filepath.FromSlash(rel))
	f, err := os.Open(full)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, chunkSize)
	offset := int64(0)
uploadChunk:
	for offset < size {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		n, rerr := io.ReadFull(f, buf)
		if n == 0 && rerr != nil {
			return rerr
		}
		chunk := buf[:n]
		sum := sha256.Sum256(chunk)
		putURL := fmt.Sprintf("%s/api/sync/upload/chunk?upload_id=%s&offset=%d",
			baseURL, url.QueryEscape(init.UploadID), offset)

		chunkBytes := chunk
		putReqFactory := func() (*http.Request, error) {
			put, err := http.NewRequest("PUT", putURL, bytes.NewReader(chunkBytes))
			if err != nil {
				return nil, err
			}
			put.Header.Set("X-Chunk-Sha256", hex.EncodeToString(sum[:]))
			put.ContentLength = int64(n)
			put.SetBasicAuth(rp.Username, rp.Password)
			return put, nil
		}

		cresp, err := doWithRetry(putReqFactory)
		if err != nil {
			return err
		}
		cbody, _ := io.ReadAll(cresp.Body)
		cresp.Body.Close()
		switch cresp.StatusCode {
		case http.StatusOK:
			offset += int64(n)
			c.notifyProgress(rp, "push", "http", offset, size)
		case http.StatusConflict:
			var m map[string]interface{}
			json.Unmarshal(cbody, &m)
			if rec, ok := m["received"].(float64); ok && rec >= 0 && int64(rec) <= size {
				offset = int64(rec)
				continue uploadChunk
			}
			return fmt.Errorf("offset conflict at %d", offset)
		default:
			return fmt.Errorf("chunk rejected (%d): %s", cresp.StatusCode, strings.TrimSpace(string(cbody)))
		}
	}

	doneBody, _ := json.Marshal(map[string]string{"upload_id": init.UploadID})
	doneBodyBytes := doneBody
	dreqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("POST", baseURL+"/api/sync/upload/complete", bytes.NewReader(doneBodyBytes))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth(rp.Username, rp.Password)
		return req, nil
	}

	dresp, err := doWithRetry(dreqFactory)
	if err != nil {
		return err
	}
	dbody, _ := io.ReadAll(dresp.Body)
	dresp.Body.Close()
	if dresp.StatusCode != http.StatusOK {
		return fmt.Errorf("upload complete rejected (%d): %s", dresp.StatusCode, strings.TrimSpace(string(dbody)))
	}
	return nil
}

// localFileMatchesIntact reports whether the local file at abs already carries
// the exact content hash the owner vouches for — i.e. it is already in sync
// and a corresponding upload op would be a no-op.
func localFileMatchesIntact(abs, hash string) bool {
	if hash == "" {
		return false
	}
	got, err := sync.HashFile(abs)
	return err == nil && got == hash
}

// PullChanges downloads the owner's tree state.
//
// The split is per resource, decided by the owner, not per project (22.6):
// owner deletes go straight to this project's trash; paths the owner marked
// auto-sync are applied into the tree; everything else (project files, and any
// file the owner never classified) is staged under .espejosync/inbox/ and
// recorded as an incoming change awaiting the receiver's acceptance.
// Bridge mirrors are the one exception: they apply everything unconditionally,
// because a mirror has no user to decide.
// actingPrincipal is the user ID on whose behalf this pull runs. It is written
// into the auto_sync_applied activity record so an unattended write is
// attributable; the strict zero guard stays (a true zero principal still
// skips that row — no invented actors). Every finished pull additionally
// records explicit event rows (changes_published when owner content arrived,
// always sync_completed) via eventPrincipal, so a background pull is never
// silent and the collaborator's badge has rows to count.
// repairRemoteProjectName fills a blank project name from the owner's own
// answer (22.6-B3).
//
// How the "mystery" card happens: the row is created from whatever the join
// handshake happened to carry, and every hop of that handshake can lose the
// name — an accept response from an older instance, a proxy join that only
// relayed ids, a share record saved before the project was named. The row then
// renders as a bare server URL with an empty title, and the user cannot tell
// what it is or whether it is even theirs.
//
// The owner is the only authority on the name, so we take it from the sync
// responses instead of inventing one. Repair is one-way and only fills a blank,
// so a rename on the owner side still travels through the normal reconnect
// path. Nothing here can fail a pull: a missing name is cosmetic and must
// never turn a successful transfer into an error.
func (c *SyncClient) repairRemoteProjectName(rp *db.RemoteProject, ownerName string) {
	if rp == nil || strings.TrimSpace(rp.ProjectName) != "" {
		return
	}
	ownerName = strings.TrimSpace(ownerName)
	if ownerName == "" {
		return
	}
	updated, err := c.Database.SetRemoteProjectName(int64(rp.ID), ownerName)
	if err != nil {
		slog.Warn("sync/pull: could not repair remote project name", "rp_id", rp.ID, "error", err)
		return
	}
	if !updated {
		return // another writer named it first, or it already had a name
	}
	rp.ProjectName = ownerName
	slog.Info("sync/pull: named an unnamed remote project from the owner",
		"rp_id", rp.ID, "project", ownerName, "server", rp.ServerURL)
}

// eventPrincipal returns the user id explicit background-pull event rows are
// attributed to. It never invents an actor: the acting principal wins when it
// still names a real local user; otherwise the share's own credential owner
// takes over (the same fallback registerTrashed uses — a real users row in
// the local DB, never a remote payload, never another user's guess). Only
// when neither resolves does the row carry 0: still recorded in activity_log
// as an explicit occurrence, but kept out of the list by the
// anti-unattributed JOIN — instead of the old silent skip.
func (c *SyncClient) eventPrincipal(rp *db.RemoteProject, actingPrincipal int64) int64 {
	if actingPrincipal != 0 {
		if _, err := c.Database.GetUserByID(actingPrincipal); err == nil {
			return actingPrincipal
		}
	}
	if rp != nil && rp.Username != "" {
		if u, err := c.Database.GetUser(rp.Username); err == nil {
			return u.ID
		}
	}
	return 0
}

// logPullSyncEvents writes the explicit collaborator-visible rows for one
// finished pull (22.10-05 F-18/D-16): changes_published announces new owner
// content, sync_completed records the finished round trip — including the
// genuine zero-principal occurrence the old code skipped in silence. Copy
// stays in the existing Spanish llano tone ("Aplicado automaticamente
// (auto-sync del propietario): ..."). Callers invoke it only on the success
// path, past every error return, so a row always means the pull landed.
func (c *SyncClient) logPullSyncEvents(rp *db.RemoteProject, actingPrincipal int64, contentPaths []string, deleted int) {
	who := c.eventPrincipal(rp, actingPrincipal)
	projectName := ""
	if rp != nil {
		projectName = rp.ProjectName
	}
	repPath := projectName
	if len(contentPaths) > 0 {
		repPath = contentPaths[0]
	}
	if len(contentPaths) > 0 {
		var details string
		if len(contentPaths) == 1 {
			details = fmt.Sprintf("Publicado por el propietario (sync automatico): %s", contentPaths[0])
		} else {
			details = fmt.Sprintf("Publicado por el propietario (sync automatico): %d cambios — %s", len(contentPaths), strings.Join(contentPaths, ", "))
		}
		if err := c.Database.LogActivity(who, "changes_published", repPath, details); err != nil {
			slog.Warn("sync/pull: failed to log changes_published", "paths", contentPaths, "error", err)
		}
	}
	var completed string
	switch {
	case len(contentPaths) > 0 && deleted > 0:
		completed = fmt.Sprintf("Sincronizacion completada (auto-sync): %d cambios aplicados, %d eliminados en papelera", len(contentPaths), deleted)
	case len(contentPaths) > 0:
		completed = fmt.Sprintf("Sincronizacion completada (auto-sync): %d cambios aplicados", len(contentPaths))
	case deleted > 0:
		completed = fmt.Sprintf("Sincronizacion completada (auto-sync): %d eliminados en papelera, sin cambios nuevos", deleted)
	default:
		completed = "Sincronizacion completada (auto-sync): sin cambios nuevos"
	}
	// 24.15-05 (G-24.15-3b): sync_completed carries the PROJECT name as path
	// (like sync_push_received/sync_pull_received on the sync handlers) so
	// the panel's per-project activity filter keeps this row in the rpId
	// cache; changes_published above keeps the first-file path for the feed.
	if err := c.Database.LogActivity(who, "sync_completed", projectName, completed); err != nil {
		slog.Warn("sync/pull: failed to log sync_completed", "project", projectName, "error", err)
	}
}

func (c *SyncClient) PullChanges(rp *db.RemoteProject, actingPrincipal int64) (int, error) {
	// 24.15-09 (G-24.15-4E): the owner's own-register tracking row has no
	// local workspace by design. It pulls DEFERRED-ONLY (deferred_inbox
	// import + the custodian-side ack of member_added): no ETag fast path
	// (a 304 would short-circuit before the pull body that carries the
	// deferred rows) and no tree/manifest apply (there is no folder).
	// Joined rows without a folder keep aborting exactly as before.
	deferredOnly := isOwnRegisterShape(rp)
	if rp.LocalPath == "" && !deferredOnly {
		return 0, fmt.Errorf("no local folder configured for this project")
	}
	if rp.RevokedAt != nil {
		return 0, fmt.Errorf("this share was revoked")
	}

	// 22.6-B1: one pull at a time per project. The auto-sync loop and a manual
	// "Actualizar" can otherwise both apply the same delta over one folder.
	if !c.beginPull(int64(rp.ID)) {
		slog.Info("sync/pull: already in flight, skipping this request", "rp_id", rp.ID, "project", rp.ProjectName)
		// A manual force that lands while the auto-sync loop owns the pull is
		// still a successful exchange: keep presence fresh so the card does
		// not flip to "Sin señal" (bug report "fuerzo y se desconecta").
		if c.Database != nil {
			c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
		}
		return 0, nil
	}
	defer c.endPull(int64(rp.ID))

	// Lock check (22.5-I1): if owner locked this project until synced,
	// force a full pull by clearing LastManifest so we bypass the ETag check.
	if rp.LockedUntilSynced {
		slog.Info("sync/pull: project locked until synced, forcing full pull", "rp_id", rp.ID)
		rp.LastManifest = ""
	}

	client := c.clientFor(rp, false)

	// Fast path (RP-01): if we already know the owner's manifest, ask for an
	// ETag comparison first. A 304 skips the delta computation entirely.
	// Owners without the manifest endpoint simply answer non-304 and we
	// proceed with the full pull. Deferred-only own-register pulls skip
	// this fast path entirely: a 304 would return before the pull body
	// that serves deferred_inbox (and acks member_added custodian-side).
	if !deferredOnly && rp.LastManifest != "" {
		mURL := strings.TrimSuffix(rp.ServerURL, "/") + "/api/sync/manifest?project_id=" +
			strconv.FormatInt(rp.ProjectID, 10)
		if gid := c.wireGlobalProjectID(rp); gid != "" {
			mURL += "&global_project_id=" + url.QueryEscape(gid)
		}
		mreqFactory := func() (*http.Request, error) {
			req, err := http.NewRequest("GET", mURL, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("If-None-Match", `"`+sync.ShortHash(rp.LastManifest)+`"`)
			c.setReadAuth(req, rp)
			return req, nil
		}
		mresp, err := DoWithRetry(context.Background(), client, mreqFactory, DefaultRetryConfig())
		if err != nil && rp.TailcatAddr != "" {
			// Dial/connect failure with Tailcat fallback available: retry
			// through the tunnel instead of the dead LAN address.
			tunnelClient := c.tunnelClientFor(rp, false)
			mresp, err = DoWithRetry(context.Background(), tunnelClient, mreqFactory, DefaultRetryConfig())
		}
		if err != nil {
			return 0, err
		}
		if mresp.StatusCode == http.StatusNotModified {
			freshRules := mresp.Header.Get("X-EspejoSync-Rules")
			io.Copy(io.Discard, mresp.Body)
			mresp.Body.Close()
			storedRules := ""
			if c.Database != nil {
				storedRules, _ = c.Database.GetSetting(rulesFingerprintKey(rp))
			}
			// The ETag covers only the tree. A rule change without a file
			// change would otherwise be skipped forever by this 304 fast path
			// (owner bug 3). The custodian publishes the effective rules in a
			// header on BOTH manifest and pull; compare and force a full pull
			// when the classification changed.
			if freshRules == "" || freshRules == storedRules {
				slog.Debug("sync/pull: owner unchanged since last pull")
				// A 304 is a successful exchange with the custodian: refresh
				// presence so a manual force does not look like a disconnect.
				if c.Database != nil {
					c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
				}
				return 0, nil
			}
			slog.Info("sync/pull: classification changed without a tree change; forcing full pull", "rp_id", rp.ID)
		}
		// 22.6-B3: the owner also states its project name here, and this is the
		// only response a project that is already up to date ever sees. Decoded
		// rather than discarded so a row that lost its name at creation can
		// recover without waiting for the next real change. The owner puts
		// project_name first in the body, so the decoder stops before the
		// manifest string instead of pulling a multi-megabyte payload in.
		var ownerInfo struct {
			ProjectName string `json:"project_name"`
		}
		_ = json.NewDecoder(mresp.Body).Decode(&ownerInfo)
		mresp.Body.Close()
		c.repairRemoteProjectName(rp, ownerInfo.ProjectName)
	}

	base := strings.TrimSuffix(rp.ServerURL, "/")
	pullPayload := map[string]interface{}{
		"project_id": rp.ProjectID,
		"since":      rp.LastManifest,
	}
	if gid := c.wireGlobalProjectID(rp); gid != "" {
		pullPayload["global_project_id"] = gid
	}
	reqBodyBytes, _ := json.Marshal(pullPayload)

	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("POST", base+"/api/sync/pull", bytes.NewReader(reqBodyBytes))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		c.setReadAuth(req, rp)
		return req, nil
	}

	doPull := func() (*http.Response, error) {
		r, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
		if err != nil && rp.TailcatAddr != "" {
			// Dial/connect failure with Tailcat fallback available: retry
			// through the tunnel instead of the dead LAN address.
			tunnelClient := c.tunnelClientFor(rp, false)
			r, err = DoWithRetry(context.Background(), tunnelClient, reqFactory, DefaultRetryConfig())
		}
		return r, err
	}
	resp, err := doPull()
	if err != nil {
		return 0, err
	}
	// A stored invite token can expire or be superseded by a fresh join while
	// the authority is asleep. Retrying it forever produced the 401 loop the
	// owner saw ("token de invitación inválido o caducado"). Recovery, at most
	// two steps and never claiming success itself (INV-12/13): drop the stale
	// token when a fallback pair exists (row pair or hosted settings pair) so
	// setReadAuth falls back to Basic Auth, then adopt the hosted settings
	// pair over a complete-but-stale row pair the custodian just rejected
	// ("invalid credentials" forever, 24.15-13 S5).
	for attempt := 0; resp.StatusCode == http.StatusUnauthorized && attempt < 2; attempt++ {
		if !c.recoverRejectedAuthAfter401(rp) {
			break
		}
		resp.Body.Close()
		resp, err = doPull()
		if err != nil {
			return 0, err
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("pull rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var out struct {
		ProjectName              string                   `json:"project_name"`
		Manifest                 string                   `json:"manifest"`
		Ops                      []sync.Op                `json:"ops"`
		AutoSyncPaths            []string                 `json:"auto_sync_paths"`
		ForcePushPaths           []string                 `json:"force_push_paths"`
		ProjectFilePaths         []string                 `json:"project_file_paths"`
		ExtensionRules           map[string]string        `json:"extension_rules"`
		WriteUsername            string                   `json:"write_username"`
		WritePassword            string                   `json:"write_password"`
		DeferredInbox            []db.InboxEntry          `json:"deferred_inbox"`
		CollaboratorChanges      []map[string]interface{} `json:"collaborator_changes"`
		CollaboratorRestrictions []db.CollaboratorRule    `json:"collaborator_restrictions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, err
	}
	c.lastCollaboratorChanges = out.CollaboratorChanges
	// Remember the custodian's effective rules so a later ETag 304 can tell
	// whether only the classification changed (see the fast path above).
	if c.Database != nil {
		if snapshot := resp.Header.Get("X-EspejoSync-Rules"); snapshot != "" {
			_ = c.Database.SetSetting(rulesFingerprintKey(rp), snapshot)
		}
		// 24.19-08: cachear restricciones propias del colaborador para mostrarlas
		// en el watcher/UI local (sin endpoint nuevo).
		if b, err := json.Marshal(out.CollaboratorRestrictions); err == nil {
			_ = c.Database.SetSetting(fmt.Sprintf("collaborator_restrictions:%d", rp.ID), string(b))
		}
	}

	// 22.6-B3: the owner just told us what this project is called. Adopt it if
	// the row never got a name.
	c.repairRemoteProjectName(rp, out.ProjectName)

	// 23.19-fix: an offline token join has no Basic Auth pair, so writes 401.
	// The custodio returns the hosted credentials it already issued at host
	// time over this token-authenticated read. Refresh them whenever they
	// differ from the stored pair — not only when the row is empty — otherwise
	// a stale pair keeps 401ing every push and the authority never receives
	// the change ("owner rejected stored credentials — re-invite to heal").
	// No new credential is minted here (INV-01/10) and the auth choice is
	// transport-independent: these credentials ride in the request factory on
	// both the direct LAN dial and the Tailcat fallback.
	if out.WriteUsername != "" && out.WritePassword != "" &&
		(rp.Username != out.WriteUsername || rp.Password != out.WritePassword) {
		if err := c.Database.SetRemoteProjectCredentials(int64(rp.ID), out.WriteUsername, out.WritePassword); err != nil {
			slog.Warn("sync/pull: failed to persist hosted write credentials", "rp_id", rp.ID, "error", err)
		} else {
			rp.Username = out.WriteUsername
			rp.Password = out.WritePassword
			c.ResetBridgeAuth(int64(rp.ID))
			slog.Info("sync/pull: hosted write credentials refreshed", "rp_id", rp.ID, "username", out.WriteUsername)
		}
	}

	// 24.15-09 (G-24.15-4C): reconciliation for accepts that completed
	// hosting without a live callback (authority offline at accept, or
	// manual accept before the emission-gate fix). The pull response
	// already carries the pair the custodian issued at host time —
	// persist it into THIS node's hosted settings keys so
	// hosted_confirmed lights on the next remote-projects read, with no
	// new credential minted (INV-01/10) and no callback required.
	// Independent of the row-credential refresh above: a row can already
	// carry the pair while the settings keys were never written.
	if out.WriteUsername != "" && out.WritePassword != "" && c.Database != nil && rp.ProjectID != 0 {
		curUser, _ := getHostedSyncUserSetting(c.Database, rp)
		curPass, _ := getHostedSyncPassSetting(c.Database, rp)
		if curUser != out.WriteUsername || curPass != out.WritePassword {
			userKey, passKey := hostedSyncUserKey(rp.ProjectID), hostedSyncPassKey(rp.ProjectID)
			if strings.TrimSpace(rp.GlobalProjectID) != "" {
				userKey, passKey = hostedSyncUserKeyGlobal(rp.GlobalProjectID), hostedSyncPassKeyGlobal(rp.GlobalProjectID)
			}
			if err := c.Database.SetSetting(userKey, out.WriteUsername); err != nil {
				slog.Warn("sync/pull: failed to persist hosted settings user", "rp_id", rp.ID, "error", err)
			} else if err := c.Database.SetSetting(passKey, out.WritePassword); err != nil {
				slog.Warn("sync/pull: failed to persist hosted settings pass", "rp_id", rp.ID, "error", err)
			} else {
				slog.Info("sync/pull: hosted_confirmed reconciled into settings", "rp_id", rp.ID, "project_id", rp.ProjectID)
			}
		}
	}

	// 23.18 (D-07): the custodian serves parked authority-signed rows in this
	// same pull. Import them into our pending panel with the single parking
	// writer; idempotent by signed token, best-effort like the rest of the
	// pull tail. No second endpoint or pull loop (INV-05/06/18).
	if imported := c.ImportDeferredInboxEntries(out.DeferredInbox); imported > 0 {
		slog.Info("sync/pull: imported deferred inbox rows", "count", imported, "rp_id", rp.ID)
	}

	// D-07 (WR-01): a successful pull is the recipient's confirmation of the
	// hub's hand-off. Acknowledge any delivered parking rows for this project —
	// stamp ack_at and remove them — so they do not linger as `delivered` until
	// TTL. Best-effort: a DB error must not fail an otherwise successful pull.
	if acked, ackErr := c.Database.AcknowledgeDeliveredParkingForProject(rp.ProjectID); ackErr != nil {
		slog.Warn("sync/pull: failed to acknowledge delivered parking rows", "project_id", rp.ProjectID, "error", ackErr)
	} else if acked > 0 {
		slog.Info("sync/pull: acknowledged delivered parking rows", "project_id", rp.ProjectID, "count", acked)
	}

	// Deferred-only own-register pull ends here: the deferred import and
	// the local parking ack above are the whole job. No tree/manifest
	// apply, no folder writes (there is no local folder on this row).
	if deferredOnly {
		slog.Info("sync/pull: own-register deferred-only pull complete", "rp_id", rp.ID, "project_id", rp.ProjectID)
		return 0, nil
	}

	// Mirror the owner's project_file marks for the collaborator's workspace.
	// "Guardar copia" is now gated by file category in GetDecisionMatrix, not by
	// these marks; best-effort as before, a failure never blocks the pull.
	// 23.19-fix: mirror under the local remote id AND the owner's project id.
	// The latter is what push transports and a custodian serving an offline
	// pull consult; without it the collaboration lost the classification.
	if err := c.Database.SyncProjectFilePaths(out.ProjectFilePaths, int64(rp.ID), rp.ProjectID); err != nil {
		slog.Warn("sync/pull: failed to sync project_file marks", "remote_project_id", rp.ID, "error", err)
	}
	// 23.19-fix: mirror the authority's extension rules themselves into this
	// instance. Without this the custodian/collaborator only saw the resulting
	// marks, so "Reglas efectivas" was empty and a new push could not be
	// classified while the authority was offline.
	if len(out.ExtensionRules) > 0 {
		stored := make(map[string]string, len(out.ExtensionRules))
		for ext, rule := range out.ExtensionRules {
			if rule == extensionRuleProject {
				rule = db.ExtensionRuleInclude
			}
			stored[ext] = rule
		}
		if err := c.Database.ReplaceProjectExtensionRules(rp.ProjectID, stored); err != nil {
			slog.Warn("sync/pull: failed to mirror extension rules", "project_id", rp.ProjectID, "error", err)
		} else if int64(rp.ID) != rp.ProjectID {
			// Best effort in the local remote-id space used by the decision
			// matrix; never clear it here (a local project may share the id).
			for ext, rule := range stored {
				if err := c.Database.SetProjectExtensionRule(int64(rp.ID), ext, rule); err != nil {
					slog.Warn("sync/pull: failed to mirror rule under remote id", "rp_id", rp.ID, "error", err)
					break
				}
			}
		}
	}
	ownerManifest, err := sync.LoadManifest(out.Manifest)
	if err != nil {
		return 0, err
	}

	// No-op suppression: an upload op whose target already carries the owner's
	// content locally is already in sync, so re-staging it would flood the
	// incoming panel with no-op changes (and trip the conflict path for files
	// that are actually identical). This is common right after a manifest
	// desync — e.g. the owner's tree changed while this folder kept the old
	// state — and turns what would be a full re-download into a real delta.
	ops := out.Ops
	if len(ops) > 0 {
		filtered := make([]sync.Op, 0, len(ops))
		for _, op := range ops {
			if op.Type == "upload" {
				if meta, ok := ownerManifest[op.Path]; ok && localFileMatchesIntact(filepath.Join(rp.LocalPath, filepath.FromSlash(op.Path)), meta.Hash) {
					continue
				}
			}
			filtered = append(filtered, op)
		}
		ops = filtered
	}

	// Force-push deflection (22-13): the owner's forced paths arrive twice —
	// appended into ops as ordinary upload ops (so reviewed-mode clients
	// stage them like any other change) and in the dedicated
	// force_push_paths field (so auto-apply clients can tell them apart).
	// They must never be auto-applied: force-push only accelerates DELIVERY
	// of the delta, it never skips the collaborator's review (same
	// transparency rule as a normal push, R22-04). So they leave the op
	// stream here, before the mode split, and are staged into the inbox as
	// pending incoming changes in BOTH modes. Deletes can never be forced
	// paths (the server only appends uploads for live manifest paths), and
	// the no-op suppression above already dropped paths whose local content
	// matches the owner's — nothing to review there.
	forcePushSet := make(map[string]bool)
	for _, p := range out.ForcePushPaths {
		forcePushSet[strings.TrimPrefix(p, "/")] = true
	}
	var forcedOps []sync.Op
	if len(forcePushSet) > 0 {
		filtered := make([]sync.Op, 0, len(ops))
		for _, op := range ops {
			if (op.Type == "upload" || op.Type == "move") && forcePushSet[op.Path] {
				forcedOps = append(forcedOps, op)
				continue
			}
			filtered = append(filtered, op)
		}
		ops = filtered
	}

	// Compute auto-sync op set BEFORE the branch split so both branches
	// can write the same one-per-pull record. The server already filtered
	// AutoSyncPaths by the caller's entitlements.
	// Normalize paths to lowercase for case-insensitive matching (Windows).
	autoSyncSet := make(map[string]bool)
	for _, p := range out.AutoSyncPaths {
		norm := strings.ToLower(strings.TrimPrefix(p, "/"))
		autoSyncSet[norm] = true
	}
	var deleteOps, autoOps, stagedOps []sync.Op
	for _, op := range ops {
		switch op.Type {
		case "delete":
			deleteOps = append(deleteOps, op)
		case "upload", "move":
			// Server mode (24/7 hub): the server mirrors the owner's project so
			// collaborators can pull from it. There is no human reviewer, so
			// every delivered change (including project files) must be applied
			// unattended instead of being staged in the inbox, where it would
			// never be reviewed and collaborators would see no data.
			// Post-decision mirror (D-05, Open Q6): this branch only reflects a
			// change the authority already approved. It is NOT an approval by
			// the hub: without an authority decision the row stays parked and
			// the canonical tree is untouched (INV-01/02/04). TestHubNeverApproves
			// and TestServerModeAutoApplyPostDecision pin that contract.
			// R1-rev (2026-10-30): persisted setting read per request — a stale
			// server_mode='1' means the role was explicitly toggled by the
			// user and changes auto-apply as designed; 'S' reset clears it.
			if IsServerMode(c.Database) {
				autoOps = append(autoOps, op)
				continue
			}
			normOpPath := strings.ToLower(op.Path)
			// Defence in depth. handlePull already drops every 'project_file'
			// path from auto_sync_paths, so this should never divert anything
			// on a correct server. It is here so that a known project
			// extension can never be overwritten unattended even if that
			// filter regresses or an older owner answers without it.
			//
			// CategorizeExtension is called with a fixed "recurso" default, NOT
			// the instance setting: an instance configured to treat unknown
			// extensions as project_file must still auto-sync its unmarked
			// resources, otherwise this guard would silently disable unattended
			// delivery for those users. Only explicitly known project
			// extensions (.drp, .prproj, .xml, .aep, ...) divert here.
			looksLikeProject := sync.CategorizeExtension(op.Path, string(sync.CategoryRecurso)) == sync.CategoryProyecto
			if autoSyncSet[normOpPath] && !looksLikeProject {
				autoOps = append(autoOps, op)
			} else {
				stagedOps = append(stagedOps, op)
			}
		}
	}

	// Helper to write the one-per-pull auto_sync_applied record.
	// Returns the number of auto-sync paths applied (for the return value).
	writeAutoSyncRecord := func(paths []string) error {
		if actingPrincipal == 0 {
			slog.Warn("sync/pull: skipping auto_sync_applied record - zero acting principal")
			return nil
		}
		if len(paths) == 0 {
			return nil
		}
		var details string
		if len(paths) == 1 {
			details = fmt.Sprintf("Aplicado automaticamente (auto-sync del propietario): %s", paths[0])
		} else {
			details = fmt.Sprintf("Aplicado automaticamente (auto-sync del propietario): %d archivos — %s", len(paths), strings.Join(paths, ", "))
		}
		// Use the first path as the representative path for the activity row.
		repPath := paths[0]
		if err := c.Database.LogActivity(actingPrincipal, "auto_sync_applied", repPath, details); err != nil {
			slog.Warn("sync/pull: failed to log auto-sync apply", "paths", paths, "error", err)
		}
		return nil
	}

	// An owner delete parks the file in this project's trash instead of
	// destroying it, and every parked file gets a row so the Papelera can give
	// it back inside the retention window.
	recordTrashed := func(trashed []sync.TrashedFile) {
		c.registerTrashed(rp, actingPrincipal, trashed)
	}

	inbox := filepath.Join(rp.LocalPath, ".espejosync", "inbox")

	// stageForced delivers force-pushed content into the inbox as pending
	// incoming changes (22-13). Called from BOTH branches so a bridge mirror
	// still reviews forced content instead of applying it blindly; the closure
	// keeps the inbox shape identical to the reviewed-mode staging loop below
	// — each forced path gets a row in the
	// incoming_changes table (status pending) plus its staged copy, which is
	// exactly how the 'Entrantes' panel renders any other incoming change.
	// Staged force paths accumulate in forcedPaths so the explicit sync event
	// rows (22.10-05) can name them. Returns the number staged.
	var forcedPaths []string
	stageForced := func() (int, error) {
		// A custodio mirrors the authority. A force-push from the owner IS the
		// authority's decision: staging it as an incoming change would leave it
		// awaiting a review nobody can perform and collaborators would see no
		// data (E2E paso 12). Apply it to the canonical tree instead (INV-01/02).
		if IsServerMode(c.Database) {
			staging := filepath.Join(rp.LocalPath, ".espejosync", "download")
			os.RemoveAll(staging)
			if err := os.MkdirAll(staging, 0o755); err != nil {
				return 0, err
			}
			appliedForce := 0
			for _, op := range forcedOps {
				if op.Type != "upload" && op.Type != "move" {
					continue
				}
				dst := filepath.Join(staging, filepath.FromSlash(op.Path))
				if err := c.downloadFile(base, rp, op.Path, dst, ownerManifest[op.Path].Hash, op.Size); err != nil {
					return appliedForce, fmt.Errorf("force-push download of %s failed: %w", op.Path, err)
				}
				appliedForce++
				forcedPaths = append(forcedPaths, op.Path)
			}
			trashed, err := sync.ApplyDeltaWithTrash(rp.LocalPath, staging, forcedOps)
			if err != nil {
				return appliedForce, err
			}
			recordTrashed(trashed)
			os.RemoveAll(staging)
			return appliedForce, nil
		}
		stagedForce := 0
		for _, op := range forcedOps {
			dst := filepath.Join(inbox, filepath.FromSlash(op.Path))
			if err := c.downloadFile(base, rp, op.Path, dst, ownerManifest[op.Path].Hash, op.Size); err != nil {
				return stagedForce, fmt.Errorf("force-push download of %s failed: %w", op.Path, err)
			}
			meta := ownerManifest[op.Path]
			if _, err := c.Database.CreateIncomingChange(int64(rp.ID), op.Type, op.Path, op.TargetPath, op.Size, meta.MTime, meta.Hash); err != nil {
				slog.Warn("sync/pull: failed to record force-push incoming change", "path", op.Path, "error", err)
				continue
			}
			stagedForce++
			forcedPaths = append(forcedPaths, op.Path)
		}
		return stagedForce, nil
	}

	// Bridge mirrors (22.6): a bridge node is not a person deciding, it is an
	// unconditional mirror of the owner's tree, so every delivered op lands.
	// This is the ONLY unconditional path left; it is no longer reachable via a
	// user-facing toggle.
	//
	// The discriminator is bridge_state.LocalProjectID, not rp.IsBridge. Both
	// the bridge's own mirror row AND a collaborator's row pointing at the
	// bridge carry IsBridge=true ("my upstream is a bridge node"), so
	// IsBridge alone would hand the collaborator the mirror's unconditional
	// rule and skip their review entirely. bridge_state with a non-zero
	// LocalProjectID is written only by RegisterBridgeMirror, on the bridge
	// node, so it identifies the mirror itself.
	if c.isBridgeMirror(rp) {
		staging := filepath.Join(rp.LocalPath, ".espejosync", "download")
		os.RemoveAll(staging)
		os.MkdirAll(staging, 0o755)
		applied := 0
		for _, op := range ops {
			if op.Type != "upload" && op.Type != "move" {
				continue
			}
			if _, err := c.checkAndHandleConflict(rp, op, ownerManifest); err != nil {
				return applied, fmt.Errorf("bridge conflict check for %s: %w", op.Path, err)
			}
			dst := filepath.Join(staging, filepath.FromSlash(op.Path))
			if err := c.downloadFile(base, rp, op.Path, dst, ownerManifest[op.Path].Hash, op.Size); err != nil {
				return applied, fmt.Errorf("bridge download of %s failed: %w", op.Path, err)
			}
			applied++
		}
		trashed, err := sync.ApplyDeltaWithTrash(rp.LocalPath, staging, ops)
		if err != nil {
			return applied, err
		}
		recordTrashed(trashed)
		os.RemoveAll(staging)

		forcedStaged, err := stageForced()
		if err != nil {
			return applied, err
		}

		autoSyncPaths := make([]string, 0, len(autoOps))
		for _, op := range autoOps {
			autoSyncPaths = append(autoSyncPaths, op.Path)
		}
		_ = writeAutoSyncRecord(autoSyncPaths)

		c.Database.SetRemoteProjectManifests(int64(rp.ID), ownerManifest.Marshal(), ownerManifest.Marshal())
		c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
		// Explicit collaborator events (22.10-05 F-18/D-16): the mirror
		// applied owner content unattended, so it announces it.
		mirrorPaths := make([]string, 0, len(ops)+len(forcedPaths))
		for _, op := range ops {
			if op.Type == "upload" || op.Type == "move" {
				mirrorPaths = append(mirrorPaths, op.Path)
			}
		}
		mirrorPaths = append(mirrorPaths, forcedPaths...)
		c.logPullSyncEvents(rp, actingPrincipal, mirrorPaths, 0)
		return len(ops) + forcedStaged, nil
	}

	// One path only (22.6): the per-project "Auto-aplicar" toggle is gone.
	//
	// The review decision belongs to the owner and is made per resource, not
	// per project: handlePull sends back auto_sync_paths built from
	// persistent_resources.auto_sync, and it deliberately EXCLUDES every path
	// whose kind is 'project_file' (sync.go). So under this single branch:
	//
	//   - persistent resource marked auto-sync  -> applied unattended
	//   - project_file                          -> inbox, awaits the user's decision
	//   - anything unregistered ("sin categoria")-> inbox, awaits the user's decision
	//
	// That third case is the one that mattered: the old auto-apply branch
	// applied project_file blindly, and copyStaged opens the destination
	// O_TRUNC, so a locally-edited .drp was silently truncated with no backup
	// anywhere. checkAndHandleConflict used to return early for project_file
	// ("let the modal handle it") but no modal exists on a pull. Now that
	// project_file always lands in the inbox, AcceptIncomingChanges moves the
	// local file to .espejosync/backup/<timestamp>/ before applying it and
	// rolls that move back if the apply fails.

	// Owner deletes are recoverable by construction (they go to this project's
	// trash, not to the bin), so they do not wait for a decision.

	if len(deleteOps) > 0 {
		trashed, err := sync.ApplyDeltaWithTrash(rp.LocalPath, "", deleteOps)
		if err != nil {
			slog.Warn("sync/pull: failed to apply owner deletes", "error", err)
		} else {
			recordTrashed(trashed)
		}
	}

	staged := 0
	for _, op := range stagedOps {
		dst := filepath.Join(inbox, filepath.FromSlash(op.Path))
		if err := c.downloadFile(base, rp, op.Path, dst, ownerManifest[op.Path].Hash, op.Size); err != nil {
			return staged, fmt.Errorf("download of %s failed: %w", op.Path, err)
		}
		meta := ownerManifest[op.Path]
		if _, err := c.Database.CreateIncomingChange(int64(rp.ID), op.Type, op.Path, op.TargetPath, op.Size, meta.MTime, meta.Hash); err != nil {
			slog.Warn("sync/pull: failed to record incoming change", "path", op.Path, "error", err)
			continue
		}
		staged++
	}

	// Auto-sync ops arrive without a per-file decision: download to staging
	// and apply straight into the tree. Bounded to exactly the paths the owner
	// marked, never expanded. Each applied change writes an
	// auto_sync_applied activity row so an unattended write is still
	// attributable after the fact. A failure returns before the manifest
	// refresh below, so the next pull re-delivers the op and retries.
	if len(autoOps) > 0 {
		staging := filepath.Join(rp.LocalPath, ".espejosync", "download")
		os.RemoveAll(staging)
		if err := os.MkdirAll(staging, 0o755); err != nil {
			return staged, err
		}
		for _, op := range autoOps {
			// J1, carried over from the deleted auto-apply branch: if the local
			// copy differs from the owner's, park it in
			// .espejosync/conflicts before the owner's version replaces it.
			// Without this the unattended path was the one route that
			// overwrote local edits with no backup anywhere.
			if _, err := c.checkAndHandleConflict(rp, op, ownerManifest); err != nil {
				return staged, fmt.Errorf("auto-sync conflict check for %s: %w", op.Path, err)
			}
			dst := filepath.Join(staging, filepath.FromSlash(op.Path))
			if err := c.downloadFile(base, rp, op.Path, dst, ownerManifest[op.Path].Hash, op.Size); err != nil {
				return staged, fmt.Errorf("auto-sync download of %s failed: %w", op.Path, err)
			}
		}
		if err := sync.ApplyDelta(rp.LocalPath, staging, autoOps); err != nil {
			return staged, fmt.Errorf("auto-sync apply failed: %w", err)
		}
		os.RemoveAll(staging)
		staged += len(autoOps)

		// The owner can mark a path for unattended delivery AFTER it was
		// already staged for review. The content is now on disk, so the
		// pending row is stale: leaving it would offer the user an accept
		// for a change that already happened. The staged inbox copy goes with
		// it, otherwise accepting that row would resurrect an old version.
		for _, op := range autoOps {
			if n, err := c.Database.SettleIncomingChangeForPath(int64(rp.ID), op.Path); err != nil {
				slog.Warn("sync/pull: failed to settle superseded incoming change", "path", op.Path, "error", err)
			} else if n > 0 {
				slog.Info("sync/pull: incoming change superseded by owner auto-sync marking", "path", op.Path, "rows", n)
				os.Remove(filepath.Join(inbox, filepath.FromSlash(op.Path)))
			}
		}

		autoSyncPaths := make([]string, 0, len(autoOps))
		for _, op := range autoOps {
			autoSyncPaths = append(autoSyncPaths, op.Path)
		}
		_ = writeAutoSyncRecord(autoSyncPaths)
	}

	// Force-pushed content is staged for review in reviewed mode too (same
	// path as any incoming change — the UI shows it under 'Entrantes').
	if n, err := stageForced(); err != nil {
		return staged, err
	} else {
		staged += n
	}

	// Refresh the real local folder state (deletes may have changed it).
	baseOutgoing, _ := sync.LoadManifest(rp.OutgoingManifest)
	localManifest, err := sync.ComputeManifestCached(rp.LocalPath, baseOutgoing)
	if err != nil {
		return staged, err
	}
	c.Database.SetRemoteProjectManifests(int64(rp.ID), ownerManifest.Marshal(), localManifest.Marshal())
	// Presence (D-19): the pull round trip completed successfully.
	c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
	// Lock clear (22.5-I1): if this pull was forced by a lock, clear it now.
	if rp.LockedUntilSynced {
		slog.Info("sync/pull: lock cleared after successful pull", "rp_id", rp.ID)
		c.Database.SetRemoteProjectLock(int64(rp.ID), false)
	}
	// Explicit collaborator events (22.10-05 F-18/D-16): staged, applied and
	// forced content all count as published owner changes. Past every error
	// return, so the rows always mean the pull landed.
	contentPaths := make([]string, 0, len(stagedOps)+len(autoOps)+len(forcedPaths))
	for _, op := range stagedOps {
		contentPaths = append(contentPaths, op.Path)
	}
	for _, op := range autoOps {
		contentPaths = append(contentPaths, op.Path)
	}
	contentPaths = append(contentPaths, forcedPaths...)
	c.logPullSyncEvents(rp, actingPrincipal, contentPaths, len(deleteOps))
	return staged, nil
}

// checkAndHandleConflict checks if a local file conflicts with the owner's version.
// For "recurso" files (non-project_file): backs up local file as .conflict.<ts>, applies owner's version, returns true.
// For "proyecto" files: returns false (caller should create conflict record for modal).
// Returns (conflictHandled, error).
func (c *SyncClient) checkAndHandleConflict(rp *db.RemoteProject, op sync.Op, ownerManifest sync.Manifest) (bool, error) {
	localPath := filepath.Join(rp.LocalPath, filepath.FromSlash(op.Path))
	info, err := os.Stat(localPath)
	if err != nil {
		return false, nil // no local file = no conflict
	}

	// Check if local file differs from owner's version
	category := sync.CategorizeExtension(op.Path, c.Database.GetDefaultFingerprintCategory())
	ownerMeta := ownerManifest[op.Path]

	localHash := ""
	if category == sync.CategoryProyecto {
		localHash, _ = sync.HashFile(localPath)
	}

	// A file that still matches the last state we had on disk is simply BEHIND
	// the owner's newly published version — a normal update, not a two-sided
	// conflict. Without this baseline the custodian (a post-decision mirror of
	// the authority: INV-01/02/04) reports `conflict detected` on every owner
	// edit of any file whose extension falls into the conservative `proyecto`
	// default (e.g. .txt), making the operator believe the change was rejected.
	// Only a local copy that diverged from the baseline can be a real conflict.
	base, _ := sync.LoadManifest(rp.OutgoingManifest)
	if prev, ok := base[op.Path]; ok {
		if category == sync.CategoryProyecto {
			if prev.Hash == localHash {
				return false, nil
			}
		} else if prev.Size == info.Size() && prev.MTime == info.ModTime().Unix() {
			return false, nil
		}
	}

	hasConflict := false
	switch category {
	case sync.CategoryProyecto:
		hasConflict = localHash != ownerMeta.Hash
	default: // recurso
		hasConflict = info.Size() != ownerMeta.Size || info.ModTime().Unix() != ownerMeta.MTime
	}

	if !hasConflict {
		return false, nil
	}

	// Conflict detected
	slog.Info("sync/pull: conflict detected", "path", op.Path, "category", category)

	// For "proyecto" (project_file), don't auto-resolve - let the modal handle it
	if category == sync.CategoryProyecto {
		return false, nil
	}

	// For "recurso" (non-project_file): backup local file and apply owner's version
	backupDir := filepath.Join(rp.LocalPath, ".espejosync", "conflicts")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return false, fmt.Errorf("create conflict backup dir: %w", err)
	}

	ts := time.Now().UTC().Format("20060102-150405")
	conflictName := fmt.Sprintf("%s.conflict.%s%s",
		strings.TrimSuffix(filepath.Base(op.Path), filepath.Ext(op.Path)),
		ts,
		filepath.Ext(op.Path))
	conflictPath := filepath.Join(backupDir, conflictName)

	// Backup local file
	if err := copyFile(localPath, conflictPath); err != nil {
		return false, fmt.Errorf("backup conflict file: %w", err)
	}

	slog.Info("sync/pull: owner-wins conflict resolved", "path", op.Path, "backup", conflictPath)

	// Notify via progress callback (for toast)
	if c.OnProgress != nil {
		c.OnProgress(int64(rp.ID), "conflict_resolved", "http", 0, 0)
	}

	return true, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

// registerTrashed records the files an owner delete moved into the project
// trash, so the Papelera can list them and give them back for 7 days.
//
// The acting principal owns the attribution: it is the user whose local folder
// lost the file, which is not the owner that issued the delete. A bridge or
// background pull arrives with principal 0, so the remote project's own
// username is the fallback rather than a row nobody can see.
func (c *SyncClient) registerTrashed(rp *db.RemoteProject, actingPrincipal int64, trashed []sync.TrashedFile) {
	if len(trashed) == 0 {
		return
	}
	userID := actingPrincipal
	if userID == 0 && rp.Username != "" {
		if u, err := c.Database.GetUser(rp.Username); err == nil {
			userID = u.ID
		}
	}
	if userID == 0 {
		slog.Warn("sync/pull: trashed files have no attributable user", "count", len(trashed), "project", rp.ProjectName)
		return
	}

	// The hash comes from the last manifest we knew, not from a fresh read:
	// the file may be tens of GB and the bytes are already in the trash.
	known, _ := sync.LoadManifest(rp.OutgoingManifest)
	for _, tf := range trashed {
		hash := ""
		if meta, ok := known[tf.OriginalPath]; ok {
			hash = meta.Hash
		}
		item := db.TrashItem{
			ProjectID:       rp.ProjectID,
			UserID:          userID,
			RemoteProjectID: int64(rp.ID),
			OriginalPath:    tf.OriginalPath,
			TrashPath:       filepath.Join(rp.LocalPath, filepath.FromSlash(tf.TrashPath)),
			OriginalHash:    hash,
			Size:            tf.Size,
		}
		if _, err := c.Database.AddTrashItem(item); err != nil {
			slog.Warn("sync/pull: failed to record trashed file", "path", tf.OriginalPath, "error", err)
		}
	}
}

// AcceptIncomingChanges applies accepted owner changes from the inbox into the
// real folder and refreshes the outgoing manifest.
// If conflictResolution is "keep_both", the local file is backed up before accepting.
func (c *SyncClient) AcceptIncomingChanges(rp *db.RemoteProject, ids []int64, conflictResolution string) (int, error) {
	if rp.LocalPath == "" {
		return 0, fmt.Errorf("no local folder configured for this project")
	}
	inbox := filepath.Join(rp.LocalPath, ".espejosync", "inbox")
	backupDir := filepath.Join(rp.LocalPath, ".espejosync", "backup")
	applied := 0
	// Solo estas rutas avanzan en el outgoing manifest: el contenido aceptado
	// del owner y las copias keep_both (INV-08 prohíbe reenviarlas). Cualquier
	// otra edición local NO enviada debe seguir apareciendo en el próximo delta.
	knownOutgoing := make(map[string]string)
	for _, id := range ids {
		change, err := c.Database.GetIncomingChange(id)
		if err != nil || change.RemoteProjectID != int64(rp.ID) || change.Status != "pending" {
			continue
		}

		localPath := filepath.Join(rp.LocalPath, filepath.FromSlash(change.Path))
		fullLocalPath, _ := filepath.Abs(localPath)

		// Check for conflict
		hasLocal := false
		if _, err := os.Stat(fullLocalPath); err == nil {
			hasLocal = true
		}

		needBackup := hasLocal && (conflictResolution == "keep_both" || conflictResolution == "overwrite")
		var backupTs string
		var backupPath string
		var backupRel string
		var backupRecordID int64
		backupRecorded := false
		// 23.14: si ya existe un backup para este archivo, borrarlo primero
		// para que solo se mantenga la copia más reciente.
		if needBackup && conflictResolution == "keep_both" {
			c.Database.DeleteLocalBackupsByPath(int64(rp.ID), change.Path, rp.LocalPath)
		}
		if needBackup {
			category := sync.CategorizeExtension(change.Path, c.Database.GetDefaultFingerprintCategory())
			backupTs = time.Now().UTC().Format("20060102-150405")
			backupSubDir := filepath.Join(backupDir, backupTs)
			backupRelPath := filepath.FromSlash(change.Path)
			backupPath = filepath.Join(backupSubDir, backupRelPath)
			if rel, err := filepath.Rel(rp.LocalPath, backupPath); err == nil {
				backupRel = filepath.ToSlash(rel)
			} else {
				backupRel = filepath.ToSlash(backupPath)
			}

			if err := os.MkdirAll(filepath.Dir(backupPath), 0o755); err != nil {
				slog.Warn("incoming: failed to create backup dir", "path", change.Path, "error", err)
			} else if err := os.Rename(fullLocalPath, backupPath); err != nil {
				slog.Warn("incoming: failed to backup local file", "path", change.Path, "error", err)
				needBackup = false
			} else {
				if recID, err := c.Database.CreateLocalBackup(int64(rp.ID), change.Path, backupRel, string(category), conflictResolution, change.Size, &id); err != nil {
					// Never leave the file stranded: restore it when the record fails.
					if rerr := os.Rename(backupPath, fullLocalPath); rerr != nil {
						slog.Error("incoming: restore after backup record failure", "path", change.Path, "error", rerr)
					}
					slog.Warn("incoming: failed to record backup", "path", change.Path, "error", err)
					needBackup = false
				} else {
					backupRecordID = recID
					backupRecorded = true
				}
			}
		}

		op := sync.Op{Type: change.Action, Path: change.Path, TargetPath: change.TargetPath, Size: change.Size}
		if err := sync.ApplyDelta(rp.LocalPath, inbox, []sync.Op{op}); err != nil {
			// D-08 rollback: restore the local file from backup and drop the record.
			if backupRecorded {
				if rerr := os.Rename(backupPath, fullLocalPath); rerr != nil {
					slog.Error("incoming: rollback restore failed", "path", change.Path, "error", rerr)
				}
				if derr := c.Database.DeleteLocalBackup(backupRecordID); derr != nil {
					slog.Warn("incoming: rollback delete record failed", "path", change.Path, "error", derr)
				}
			}
			slog.Warn("incoming: failed to accept change", "path", change.Path, "error", err)
			continue
		}
		os.Remove(filepath.Join(inbox, filepath.FromSlash(change.Path)))
		// El owner ya tiene este contenido: marcarlo como conocido evita que
		// el siguiente push lo devuelva como eco.
		knownOutgoing[change.Path] = change.Hash

		if needBackup && conflictResolution == "keep_both" && backupTs != "" {
			ext := filepath.Ext(change.Path)
			base := strings.TrimSuffix(filepath.Base(change.Path), ext)
			dir := filepath.Dir(filepath.Join(rp.LocalPath, filepath.FromSlash(change.Path)))
			newName := fmt.Sprintf("%s_local_%s%s", base, backupTs, ext)
			newPath := filepath.Join(dir, newName)

			for {
				if _, err := os.Stat(newPath); os.IsNotExist(err) {
					break
				}
				newName = fmt.Sprintf("%s_local_%s%s", base, backupTs, ext)
				newPath = filepath.Join(dir, newName)
			}

			oldBackupPath := filepath.Join(backupDir, backupTs, filepath.FromSlash(change.Path))
			if err := os.Rename(oldBackupPath, newPath); err != nil {
				slog.Warn("incoming: failed to rename backup for keep_both", "path", change.Path, "error", err)
			}

			newPathRel := filepath.ToSlash(newPath)
			if rel, err := filepath.Rel(rp.LocalPath, newPath); err == nil {
				newPathRel = filepath.ToSlash(rel)
			}
			category := sync.CategorizeExtension(change.Path, c.Database.GetDefaultFingerprintCategory())
			if _, err := c.Database.CreateLocalBackup(int64(rp.ID), change.Path, newPathRel, string(category), "keep_both", change.Size, &id); err != nil {
				slog.Warn("incoming: failed to record keep_both backup", "path", change.Path, "error", err)
			}
			// INV-08: la copia de la versión local nunca se reenvía como
			// cambio nuevo. Marcarla conocida la deja fuera del próximo delta.
			if rel, err := sync.CleanRel(rp.LocalPath, newPath); err == nil && rel != "" {
				knownOutgoing[rel] = ""
			}
			if backupRecorded {
				// The original record now points to a moved path: drop it.
				if derr := c.Database.DeleteLocalBackup(backupRecordID); derr != nil {
					slog.Warn("incoming: failed to drop stale backup record", "path", change.Path, "error", derr)
				}
			}
		}

		if err := c.Database.SetIncomingChangeStatus(id, "accepted"); err != nil {
			slog.Warn("incoming: failed to mark accepted", "path", change.Path, "error", err)
		}
		applied++
	}
	if applied > 0 {
		if err := c.markOutgoingKnown(rp, knownOutgoing); err != nil {
			return applied, err
		}
	}
	return applied, nil
}

// markOutgoingKnown advances ONLY the listed paths in the outgoing manifest.
// knownHash is the owner's hash for accepted content; an empty value means the
// local bytes are authoritative (a keep_both copy). Every other path keeps its
// previous entry, so a local edit that has not been pushed yet remains visible
// to the next ComputeDelta instead of being silently folded into the baseline.
func (c *SyncClient) markOutgoingKnown(rp *db.RemoteProject, known map[string]string) error {
	// The caller's rp may predate a concurrent pull that already refreshed the
	// outgoing manifest. Always start from the persisted value so only the
	// accepted paths move and no owner-applied change is lost from the baseline.
	current, err := c.Database.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		return err
	}
	outgoing, _ := sync.LoadManifest(current.OutgoingManifest)
	for rel, hash := range known {
		full := filepath.Join(rp.LocalPath, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil {
			delete(outgoing, rel)
			continue
		}
		if hash == "" {
			hash, err = sync.HashFile(full)
			if err != nil {
				return err
			}
		}
		outgoing[rel] = sync.FileMeta{Hash: hash, Size: info.Size(), MTime: info.ModTime().Unix()}
	}
	return c.Database.SetRemoteProjectOutgoingManifest(int64(rp.ID), outgoing.Marshal())
}

// RejectIncomingChanges discards staged owner changes from the inbox.
func (c *SyncClient) RejectIncomingChanges(rp *db.RemoteProject, ids []int64) (int, error) {
	if rp.LocalPath == "" {
		return 0, fmt.Errorf("no local folder configured for this project")
	}
	inbox := filepath.Join(rp.LocalPath, ".espejosync", "inbox")
	rejected := 0
	for _, id := range ids {
		change, err := c.Database.GetIncomingChange(id)
		if err != nil || change.RemoteProjectID != int64(rp.ID) || change.Status != "pending" {
			continue
		}
		os.Remove(filepath.Join(inbox, filepath.FromSlash(change.Path)))
		if err := c.Database.SetIncomingChangeStatus(id, "rejected"); err != nil {
			slog.Warn("incoming: failed to mark rejected", "path", change.Path, "error", err)
			continue
		}
		rejected++
	}
	return rejected, nil
}

// downloadFile streams one file from the owner into dst. Resumable (RP-02):
// a leftover dst+".part" continues with a Range request instead of starting
// over; when expectedHash is known the assembled file is verified before the
// rename, so truncated or corrupted transfers are never staged.
// The .part filename is sanitized to handle Windows-invalid characters.
func (c *SyncClient) downloadFile(base string, rp *db.RemoteProject, rel, dst, expectedHash string, total int64) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	// Sanitize only the filename component for the .part file to avoid
	// Windows filesystem errors with characters like < > : " / \ | ? *
	dstDir := filepath.Dir(dst)
	dstBase := filepath.Base(dst)
	safeBase := sync.SanitizeFilename(dstBase)
	partial := filepath.Join(dstDir, safeBase+".part")
	// The sidecar that says WHICH file this .part belongs to (22.6-A3).
	// Named with a leading dot so it stays hidden in file browsers.
	// On Windows we also set the hidden attribute.
	partialMeta := filepath.Join(dstDir, "."+safeBase+".part.meta")

	fileURL := base + "/api/sync/file?project_id=" + strconv.FormatInt(rp.ProjectID, 10) +
		"&path=" + url.QueryEscape(rel)
	if gid := c.wireGlobalProjectID(rp); gid != "" {
		fileURL += "&global_project_id=" + url.QueryEscape(gid)
	}

	downloadClient := c.clientFor(rp, true)

	const maxDownloadRetries = 3
	var lastErr error

	// 22.6-A3: a .part may only be resumed when it provably belongs to this
	// exact file. Without this a leftover .part from an older version of the
	// file is concatenated onto fresh bytes and the result is neither version:
	// right length, wrong content, and the hash never matches. With it, an
	// orphan from any earlier build simply restarts the download.
	resumeFrom := func() int64 {
		var meta downloadPartialMeta
		raw, err := os.ReadFile(partialMeta)
		if err != nil {
			return 0
		}
		if json.Unmarshal(raw, &meta) != nil {
			return 0
		}
		if meta.Hash != expectedHash || (total > 0 && meta.Size != total) {
			slog.Info("download: discarding a .part from a different version",
				"rel", rel, "part_hash", meta.Hash, "want_hash", expectedHash,
				"part_size", meta.Size, "want_size", total)
			return 0
		}
		size := int64(0)
		if info, err := os.Stat(partial); err == nil {
			size = info.Size()
		}
		if size > meta.Size {
			// The partial is longer than the file it claims to be a prefix of.
			return 0
		}
		return size
	}

	for attempt := 1; attempt <= maxDownloadRetries; attempt++ {
		start := resumeFrom()
		if start == 0 {
			// Fresh download. Record what this .part is BEFORE any bytes land,
			// so a crash can never leave an unlabelled partial behind.
			if err := os.Remove(partialMeta); err != nil && !os.IsNotExist(err) {
				slog.Warn("download: could not clear stale partial metadata", "rel", rel, "error", err)
			}
			if err := os.WriteFile(partialMeta, downloadPartialMeta{
				Hash: expectedHash, Size: total,
			}.marshal(), 0o644); err != nil {
				slog.Warn("download: could not write partial metadata", "rel", rel, "error", err)
			}
			// Keep the sidecar hidden (Windows hidden attr + dot prefix).
			_ = setHiddenFile(partialMeta)
		}

		reqFactory := func() (*http.Request, error) {
			req, err := http.NewRequest("GET", fileURL, nil)
			if err != nil {
				return nil, err
			}
			c.setReadAuth(req, rp)
			if start > 0 {
				req.Header.Set("Range", "bytes="+strconv.FormatInt(start, 10)+"-")
			}
			return req, nil
		}

		resp, err := DoWithRetry(context.Background(), downloadClient, reqFactory, DefaultRetryConfig())
		if err != nil {
			lastErr = err
			slog.Warn("download attempt failed", "rel", rel, "attempt", attempt, "error", err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		appendMode := false
		switch {
		case resp.StatusCode == http.StatusPartialContent && start > 0:
			appendMode = true
		case resp.StatusCode == http.StatusOK:
			start = 0 // server ignored the Range header; it is sending the whole file
		default:
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("download failed (%d)", resp.StatusCode)
			slog.Warn("download attempt failed", "rel", rel, "attempt", attempt, "status", resp.StatusCode)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		var out *os.File
		if appendMode {
			out, err = os.OpenFile(partial, os.O_WRONLY|os.O_APPEND, 0o644)
		} else {
			out, err = os.Create(partial)
		}
		if err != nil {
			resp.Body.Close()
			lastErr = err
			slog.Warn("download attempt failed to open file", "rel", rel, "attempt", attempt, "error", err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		pw := &progressWriter{w: out, sent: start, total: total, rp: rp, phase: "pull", transport: "http", c: c}
		written, copyErr := sync.CopyLarge(pw, resp.Body)
		closeErr := out.Close()
		resp.Body.Close()

		// onDisk is what the file will be on disk once this attempt lands. It
		// is NOT `written`: on a resumed attempt the copy only carries the
		// remainder, and comparing that increment against the whole file size
		// made every successful resume look like a short read (22.6-A3).
		onDisk := written
		if appendMode {
			onDisk = start + written
		}

		if copyErr != nil || closeErr != nil {
			// The connection died mid-body. This is the case the .part exists
			// for, so the partial is KEPT and the next attempt resumes from
			// it. Deleting it here is what made a large file unable to
			// converge: every attempt started from zero and could never get
			// past the point where the link consistently dies.
			failed := copyErr
			if failed == nil {
				failed = closeErr
			}
			lastErr = failed
			grown := onDisk > start
			slog.Warn("download attempt interrupted, resuming",
				"rel", rel, "attempt", attempt, "have", onDisk, "want", total, "grew", grown, "error", failed)

			// An attempt that added nothing to the partial means the link is
			// not improving; spinning the remaining budget just burns minutes.
			if !grown && attempt < maxDownloadRetries {
				break
			}
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		// From here the bytes are complete but may be wrong, which is a
		// different failure: the partial is untrustworthy and must go.
		if total > 0 && onDisk != total {
			os.Remove(partial)
			os.Remove(partialMeta)
			lastErr = fmt.Errorf("size mismatch for %s: expected %d bytes, got %d", rel, total, onDisk)
			slog.Warn("download attempt size mismatch", "rel", rel, "attempt", attempt, "expected", total, "got", onDisk)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		if expectedHash != "" {
			got, herr := sync.HashFile(partial)
			if herr != nil {
				os.Remove(partial)
				os.Remove(partialMeta)
				lastErr = herr
				slog.Warn("download attempt hash error", "rel", rel, "attempt", attempt, "error", herr)
				time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
				continue
			}
			if got != expectedHash {
				os.Remove(partial)
				os.Remove(partialMeta)
				lastErr = fmt.Errorf("hash mismatch for %s: expected %s, got %s", rel, expectedHash, got)
				slog.Warn("download attempt hash mismatch", "rel", rel, "attempt", attempt, "expected", expectedHash, "got", got)
				time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
				continue
			}
		}

		// Success: atomic rename. The sidecar has served its purpose.
		os.Remove(partialMeta)
		if err := os.Rename(partial, dst); err != nil {
			lastErr = err
			slog.Warn("download attempt rename failed", "rel", rel, "attempt", attempt, "error", err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		slog.Info("download completed", "rel", rel, "attempt", attempt, "bytes", onDisk, "hash", expectedHash)
		return nil
	}

	os.Remove(partial)
	os.Remove(partialMeta)
	return fmt.Errorf("download failed after %d attempts for %s: %w", maxDownloadRetries, rel, lastErr)
}

// downloadPartialMeta labels a .part file with the identity of the download that
// created it (22.6-A3). Resuming onto a .part that belongs to a different file
// produces a Frankenstein: same length, mixed content, hash never matches.
type downloadPartialMeta struct {
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

func (m downloadPartialMeta) marshal() []byte {
	raw, err := json.Marshal(m)
	if err != nil {
		// downloadPartialMeta is two plain fields; it cannot fail to encode.
		return []byte("{}")
	}
	return raw
}

// setHiddenFile marks a file as hidden. On Windows it sets the hidden
// attribute; on Unix the dot prefix in the name is sufficient.
func setHiddenFile(path string) error {
	if runtime.GOOS == "windows" {
		// Use cmd /c attrib +H to set hidden attribute.
		cmd := exec.Command("cmd", "/c", "attrib", "+H", path)
		hideCmdWindow(cmd)
		return cmd.Run()
	}
	return nil
}

type progressWriter struct {
	w         io.Writer
	sent      int64
	total     int64
	rp        *db.RemoteProject
	phase     string
	transport string
	c         *SyncClient
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.sent += int64(n)
	p.c.notifyProgress(p.rp, p.phase, p.transport, p.sent, p.total)
	return n, err
}

type progressReader struct {
	r     io.Reader
	sent  int64
	total int64
	rp    *db.RemoteProject
	c     *SyncClient
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.sent += int64(n)
	if n > 0 && p.c.OnProgress != nil {
		total := p.total
		if total <= 0 {
			total = -1
		}
		p.c.OnProgress(int64(p.rp.ID), "push", "http", p.sent, total)
	}
	return n, err
}
