package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	stdSync "sync"

	"espejosync/internal/db"
	"espejosync/internal/sync"

	"golang.org/x/sync/errgroup"
)

// Grupo bridge de SyncClient: puente (BridgePush/ForwardLoop/queues/BridgePullLoop/manifests + backoffs; bridgePullMaxBackoff se queda en raiz: lo usan ambos backoffs), extraido de client.go
// byte-identico (fase 22.9 plan 03, Q25-01). El struct SyncClient
// con clientFor/tailcatClientFor, los guards begin/endPull y los
// helpers multi-grupo quedan intactos en client.go: aqui solo
// viven movidos tal cual:
//   - opCarriesFileContent
//   - BridgePush
//   - BridgeForwardLoop
//   - forwardBridgeQueues
//   - BridgePullLoop
//   - pullBridgeManifests
//   - fetchOwnerManifest
//   - shouldBridgeBackoff
//   - advanceBridgeBackoff
//   - resetBridgeBackoff

// ErrBridgeUnauthorized marks a fetchOwnerManifest failure as an owner-side
// credential rejection (HTTP 401): the stored rp.Username/rp.Password no
// longer authenticate against the owner. It wraps the fetch error so the pull
// loop can take the F-05 fast path (quiet backoff + surfaced auth state)
// instead of the generic ERROR-every-tick path. The wrapped message carries
// only the owner's status body — BasicAuth values never leave the request.
var ErrBridgeUnauthorized = errors.New("bridge: owner rejected stored credentials")

// opCarriesFileContent reports whether an operation type carries file content
// that would be attached to a multipart body. This predicate is shared between
// the size guard and the body builder so they can never describe different
// sets of operations — a type added to one is automatically covered by the other.
func opCarriesFileContent(opType string) bool {
	return opType == "upload" || opType == "move"
}

// bridgeChunkedRouteConnected reports whether the bridge target exposes the
// resumable chunked-upload route that stages bytes under its data_root. It is
// a read-only GET to /api/sync/upload/status with an unknown id. A real
// SyncHandler answers HTTP 404 + JSON {"error": ...} for an unknown session
// (current localized message or legacy "unknown upload"); a target without
// the route answers plain-text 404, and a broken peer must not open the gate.
// Only a positive probe lifts the 64 MiB multipart guard (D-22 / P2P-TRANSPORT
// Pitfall 5), so an old bridge without the route keeps the original rejection.
// The response body is read through sync.BoundedString so it cannot buffer an
// unbounded body.
func (c *SyncClient) bridgeChunkedRouteConnected(rp *db.RemoteProject) bool {
	if rp == nil || rp.ServerURL == "" {
		return false
	}
	target := strings.TrimSuffix(rp.ServerURL, "/") + "/api/sync/upload/status?upload_id=__chunked_probe__"
	req, err := http.NewRequest("GET", target, nil)
	if err != nil {
		return false
	}
	req.SetBasicAuth(rp.Username, rp.Password)
	resp, err := c.clientFor(rp, true).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		return false
	}
	body := sync.BoundedString(resp.Body, 1024)
	if !json.Valid([]byte(body)) {
		return false
	}
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		return false
	}
	return strings.TrimSpace(payload.Error) != ""
}

// BridgePush pushes changes to a bridge node instead of the owner directly.
// Used when the remote project is configured as a bridge (rp.IsBridge == true).
// Creates a local server_pending entry to track the push, receives bridge_queue_id
// from the bridge response, and updates the local entry with it.
func (c *SyncClient) BridgePush(rp *db.RemoteProject) (int, error) {
	if rp.LocalPath == "" {
		return 0, fmt.Errorf("no local folder configured for this project")
	}
	if rp.RevokedAt != nil {
		return 0, fmt.Errorf("this share was revoked")
	}
	if rp.Access != "rw" {
		return 0, fmt.Errorf("read-only project cannot push changes")
	}

	base, _ := sync.LoadManifest(rp.OutgoingManifest)
	localManifest, err := sync.ComputeManifestCached(rp.LocalPath, base)
	if err != nil {
		return 0, err
	}
	ops := sync.ComputeDelta(localManifest, base)
	if len(ops) == 0 {
		return 0, nil
	}

	instanceID, _ := c.Database.GetOrCreateInstanceID()
	instanceName := c.Database.GetInstanceName()

	// Collect paths for server_pending payload
	paths := make([]string, 0, len(ops))
	for _, op := range ops {
		if op.Type == "upload" || op.Type == "move" || op.Type == "delete" {
			paths = append(paths, op.Path)
		}
	}

	// Create local server_pending entry BEFORE pushing to bridge
	serverPendingPayload, _ := json.Marshal(map[string]interface{}{
		"paths": paths,
	})
	if err := c.Database.EnqueueCollabServerPending(rp.ProjectID, int64(rp.ID), string(serverPendingPayload)); err != nil {
		slog.Warn("bridge push: failed to create local server_pending", "project", rp.ProjectID, "error", err)
	}

	sentCount := 0
	knownOutgoing := make(sync.Manifest, len(base))
	for k, v := range base {
		knownOutgoing[k] = v
	}

	// D-22: the 64 MiB guard protects the legacy multipart bridge body, which
	// assembles every file part in memory. It is lifted only for operations
	// that are routed to the resumable chunked-upload endpoints under
	// data_root. Probe the bridge target once (read-only) so an unconnected
	// route keeps rejecting with the exact previous message.
	var rest []sync.Op
	var largeOps []sync.Op
	chunkedRoute := false
	for _, op := range ops {
		if opCarriesFileContent(op.Type) && op.Size > sync.LargeFileThreshold {
			if !chunkedRoute {
				chunkedRoute = c.bridgeChunkedRouteConnected(rp)
			}
			if !chunkedRoute {
				return sentCount, fmt.Errorf("%s of %s (%d bytes) exceeds bridge limit of %d bytes; large files via bridge are not supported — use the chunked protocol via the owner", op.Type, op.Path, op.Size, sync.LargeFileThreshold)
			}
			largeOps = append(largeOps, op)
			continue
		}
		rest = append(rest, op)
	}

	// Stream large files through the connected chunked route. Each file travels
	// as 8 MiB chunks with a SHA-256 per chunk and at complete, resumes from the
	// last confirmed offset on a 409, and is staged under data_root by the
	// bridge. Nothing is buffered in full: no whole-file reads and no in-memory
	// multipart part, so memory use does not grow with file size.
	for _, op := range largeOps {
		meta := localManifest[op.Path]
		sourcePath := ""
		if op.Type == "move" {
			// For moves Op.Path is the destination and Op.TargetPath is the
			// original path the owner must remove at review (D-21).
			sourcePath = op.TargetPath
		}
		if err := c.chunkUploadFileWithClient(rp, op.Path, sourcePath, meta.Hash, op.Size, instanceID, instanceName, c.clientFor, strings.TrimSuffix(rp.ServerURL, "/"), ""); err != nil {
			return sentCount, fmt.Errorf("chunked upload of %s via bridge failed: %w", op.Path, err)
		}
		knownOutgoing[op.Path] = meta
		c.Database.SetRemoteProjectOutgoingManifest(int64(rp.ID), knownOutgoing.Marshal())
		c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
		sentCount++
	}

	if len(rest) > 0 {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		mw.WriteField("project_id", strconv.FormatInt(rp.ProjectID, 10))
		if gid := c.wireGlobalProjectID(rp); gid != "" {
			mw.WriteField("global_project_id", gid)
		}
		mw.WriteField("manifest", localManifest.Marshal())
		opsJSON, _ := json.Marshal(rest)
		mw.WriteField("ops", string(opsJSON))
		mw.WriteField("instance_id", instanceID)
		mw.WriteField("instance_name", instanceName)

		for _, op := range rest {
			if !opCarriesFileContent(op.Type) {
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
			pr := &progressReader{r: f, total: op.Size, rp: rp, c: c}
			if _, err := io.Copy(part, pr); err != nil {
				f.Close()
				mw.Close()
				return sentCount, err
			}
			f.Close()
		}
		mw.Close()

		url := strings.TrimSuffix(rp.ServerURL, "/") + "/api/bridge/push"
		reqBody := body.Bytes()
		contentType := mw.FormDataContentType()
		reqFactory := func() (*http.Request, error) {
			req, err := http.NewRequest("POST", url, bytes.NewReader(reqBody))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Content-Type", contentType)
			req.SetBasicAuth(rp.Username, rp.Password)
			return req, nil
		}

		client := c.clientFor(rp, true)
		resp, err := DoWithRetry(context.Background(), client, reqFactory, DefaultRetryConfig())
		if err != nil {
			return sentCount, err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			return sentCount, fmt.Errorf("bridge push failed (%d): %s", resp.StatusCode, string(body))
		}

		// Parse response to get bridge_queue_id
		var pushResp struct {
			BridgeQueueID int64 `json:"bridge_queue_id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&pushResp); err == nil && pushResp.BridgeQueueID > 0 {
			// Update local server_pending with bridge_queue_id
			// Find the server_pending entry we just created
			var localID int64
			err := c.Database.QueryRow(
				`SELECT id FROM parking WHERE source = 'server_pending' AND project_id = ? AND legacy_id = ? ORDER BY id DESC LIMIT 1`,
				rp.ProjectID, rp.ID,
			).Scan(&localID)
			if err == nil && localID > 0 {
				if uerr := c.Database.UpdateCollabServerPendingBridgeQueueID(localID, pushResp.BridgeQueueID); uerr != nil {
					slog.Warn("bridge push: failed to update server_pending with bridge_queue_id", "local_id", localID, "bridge_queue_id", pushResp.BridgeQueueID, "error", uerr)
				}
			}
		}
	}

	// Update outgoing manifest with all sent changes
	for k, v := range localManifest {
		knownOutgoing[k] = v
	}
	c.Database.SetRemoteProjectOutgoingManifest(int64(rp.ID), knownOutgoing.Marshal())
	// Presence (D-19): the bridge push round trip completed successfully.
	c.Database.TouchRemoteProjectLastSeen(int64(rp.ID))
	sentCount += len(rest)

	return sentCount, nil
}

// BridgeForwardLoop runs on a bridge node and periodically forwards queued items to the owner.
// It runs every interval (default 60s) and processes queued items with exponential backoff.
func (c *SyncClient) BridgeForwardLoop(ctx context.Context, interval time.Duration, maxAttempts int) {
	if c.Database == nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Run once immediately
	c.forwardBridgeQueues(maxAttempts)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.forwardBridgeQueues(maxAttempts)
		}
	}
}

// forwardBridgeQueues processes queued bridge items and pushes them to the
// owner. Only items whose project maps to an is_bridge remote project are
// forwarded; the multipart is rebuilt from the files staged under
// <local_path>/.pending/<pending_user>/.
//
// Optimization: items are grouped by owner project (rp.ProjectID) so the
// pendingRoot is opened/closed ONCE per project, not per item. Different
// projects are processed concurrently with a max of 3 workers.
// resolveBridgeRemote picks the single remote row a queued bridge item may
// be forwarded to (SC3), in order: payload gid matched against
// rp.GlobalProjectID; payload owner DID corroborated against the row's
// bound owner DID (global-keyed when the row carries a gid); then the
// unique candidate. A gid/owner DID matching several rows, or several
// candidates with no corroborating identity, returns nil so the caller
// refuses instead of misrouting. The collaborator author DID deliberately
// never discriminates: remote_project_members is int-keyed, so it cannot
// corroborate one same-int row over another.
func resolveBridgeRemote(database *db.Database, candidates []*db.RemoteProject, gid, ownerDID string) *db.RemoteProject {
	if len(candidates) == 0 {
		return nil
	}
	if gid = strings.TrimSpace(gid); gid != "" {
		var matched []*db.RemoteProject
		for _, rp := range candidates {
			if strings.EqualFold(strings.TrimSpace(rp.GlobalProjectID), gid) {
				matched = append(matched, rp)
			}
		}
		if len(matched) == 1 {
			return matched[0]
		}
		if len(matched) > 1 {
			return nil
		}
		// No gid match among the candidates: fall through to the
		// unique-candidate rule below, which refuses when several
		// candidates remain.
	}
	if ownerDID = strings.TrimSpace(ownerDID); ownerDID != "" {
		var matched []*db.RemoteProject
		for _, rp := range candidates {
			bound := boundOwnerDIDForRemote(database, rp)
			if bound != "" && strings.EqualFold(normalizeInviteDID(bound), normalizeInviteDID(ownerDID)) {
				matched = append(matched, rp)
			}
		}
		if len(matched) == 1 {
			return matched[0]
		}
		if len(matched) > 1 {
			return nil
		}
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	return nil
}

func (c *SyncClient) forwardBridgeQueues(maxAttempts int) {
	// forwardBridgeQueues may now be kicked from a reconnecting owner's pull
	// in addition to the single BridgeForwardLoop goroutine; serialize so two
	// drains never select the same pending row concurrently (no double forward).
	c.bridgeForwardMu.Lock()
	defer c.bridgeForwardMu.Unlock()
	startTotal := time.Now()
	slog.Info("push pipeline", "stage", "bridge_forward_start", "max_attempts", maxAttempts)
	items := c.Database.GetDueBridge()
	if len(items) == 0 {
		slog.Info("push pipeline", "stage", "bridge_forward_end", "duration_ms", time.Since(startTotal).Milliseconds(), "items", 0)
		return
	}

	slog.Info("push pipeline", "stage", "bridge_forward_items_fetched", "count", len(items), "duration_ms", time.Since(startTotal).Milliseconds())

	// SC3: route by remote row identity, never by an int-keyed map that a
	// same-int row would silently overwrite (last insert wins). Rows are
	// keyed by rp.ID; bridge mirrors group by their local mirror project
	// id and server-mode custodian rows by owner project id, and each
	// queued item then resolves to exactly one row (gid, corroborated
	// owner DID, or the unique candidate) or is refused as ambiguous.
	bridgesByID := map[int64]*db.RemoteProject{}
	mirrorByLocalProject := map[int64][]*db.RemoteProject{}
	custodianByProject := map[int64][]*db.RemoteProject{}
	rps, err := c.Database.ListRemoteProjects()
	if err != nil {
		slog.Error("bridge: list remote projects failed", "error", err)
		return
	}
	serverMode := IsServerMode(c.Database)
	for i := range rps {
		rp := &rps[i]
		if rp.RevokedAt != nil || rp.ServerURL == "" || rp.ProjectID == 0 {
			continue
		}
		bridgesByID[int64(rp.ID)] = rp
		if rp.IsBridge {
			state, err := c.Database.GetBridgeStateByRemote(int64(rp.ID))
			if err != nil || state.LocalProjectID == 0 {
				slog.Warn("bridge: mirror rp without bridge_state/local_project_id", "rp", rp.ID)
				continue
			}
			// The bridge_state row scope is the remote row id: key the
			// mirror under it; the local mirror id only groups candidates.
			if state.RemoteProjectID > 0 {
				bridgesByID[state.RemoteProjectID] = rp
			}
			mirrorByLocalProject[state.LocalProjectID] = append(mirrorByLocalProject[state.LocalProjectID], rp)
			continue
		}
		// A server-mode custodio stores the hosted tree in rp.LocalPath and
		// has no bridge_state/local mirror. Route to_authority rows by the
		// owner's project id so parked collaborator changes reach the owner.
		if serverMode {
			custodianByProject[rp.ProjectID] = append(custodianByProject[rp.ProjectID], rp)
		}
	}

	// Group items by resolved remote row id (SC3) for batched processing.
	// Identity audit (SC3): a BridgeQueueEntry carries only the origin
	// instance id and the recipient (pending user id); the payload carries
	// the collaborator author_did and instance ids. No gid/owner DID column
	// exists on the row and no producer sets owner_did today, so the author
	// DID cannot corroborate one same-int row over another
	// (remote_project_members is int-keyed UNIQUE(project_id, did)).
	// Resolution therefore uses, in order: payload global_project_id
	// matched against rp.GlobalProjectID, a payload owner_did corroborated
	// against the row's bound owner DID, then the unique candidate row.
	type queuedItem struct {
		item    *db.BridgeQueueEntry
		payload struct {
			Manifest        string
			Ops             string
			InstanceID      string
			InstanceName    string
			PendingUser     string
			PersistentMarks string
			AuthorDID       string
		}
		ops []sync.Op
	}
	itemsByRemote := map[int64][]*queuedItem{}
	for _, item := range items {
		if item.Direction != "to_authority" {
			continue
		}
		candidates := mirrorByLocalProject[item.ProjectID]
		if len(candidates) == 0 {
			candidates = custodianByProject[item.ProjectID]
		}
		if len(candidates) == 0 {
			slog.Warn("bridge: no owner rp for queued item", "id", item.ID, "project", item.ProjectID)
			slog.Info("push pipeline", "stage", "bridge_forward_item_end", "item_id", item.ID, "duration_ms", 0, "skipped", true, "reason", "no_owner_rp")
			continue
		}
		var payload struct {
			Manifest        string `json:"manifest"`
			Ops             string `json:"ops"`
			InstanceID      string `json:"instance_id"`
			InstanceName    string `json:"instance_name"`
			PendingUser     string `json:"pending_user"`
			PersistentMarks string `json:"persistent_marks"`
			AuthorDID       string `json:"author_did"`
			GlobalProjectID string `json:"global_project_id"`
			OwnerDID        string `json:"owner_did"`
		}
		if err := json.Unmarshal([]byte(item.Payload), &payload); err != nil {
			slog.Error("bridge: invalid queue payload", "id", item.ID, "error", err)
			c.Database.MarkBridgeItemFailed(item.ID)
			continue
		}
		var ops []sync.Op
		if err := json.Unmarshal([]byte(payload.Ops), &ops); err != nil {
			slog.Error("bridge: invalid ops in queue payload", "id", item.ID, "error", err)
			c.Database.MarkBridgeItemFailed(item.ID)
			continue
		}
		rp := resolveBridgeRemote(c.Database, candidates, payload.GlobalProjectID, payload.OwnerDID)
		if rp == nil {
			// SC3: ambiguous same-int routing refuses — the item is never
			// sent to whichever row happened to be inserted last. It stays
			// queued through the existing failure/backoff handling.
			slog.Warn("bridge: ambiguous same-int bridge routing, refusing", "id", item.ID, "project", item.ProjectID)
			backoff := parkingBackoff(item.Attempts)
			next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
			_ = c.Database.IncrementParkingAttempt(item.ID, "bridge_queues", next)
			slog.Info("push pipeline", "stage", "bridge_forward_item_end", "item_id", item.ID, "duration_ms", 0, "skipped", true, "reason", "ambiguous_same_int")
			continue
		}
		itemCopy := item
		qi := &queuedItem{
			item: &itemCopy,
			payload: struct {
				Manifest        string
				Ops             string
				InstanceID      string
				InstanceName    string
				PendingUser     string
				PersistentMarks string
				AuthorDID       string
			}{
				Manifest:        payload.Manifest,
				Ops:             payload.Ops,
				InstanceID:      payload.InstanceID,
				InstanceName:    payload.InstanceName,
				PendingUser:     payload.PendingUser,
				PersistentMarks: payload.PersistentMarks,
				AuthorDID:       payload.AuthorDID,
			},
			ops: ops,
		}
		itemsByRemote[int64(rp.ID)] = append(itemsByRemote[int64(rp.ID)], qi)
	}

	if len(itemsByRemote) == 0 {
		slog.Info("push pipeline", "stage", "bridge_forward_end", "duration_ms", time.Since(startTotal).Milliseconds(), "items_processed", 0)
		return
	}

	// Process different projects concurrently (max 3 workers).
	g, ctx := errgroup.WithContext(context.Background())
	g.SetLimit(3)

	processedCount := 0
	var processedMu stdSync.Mutex

	for remoteID, projectItems := range itemsByRemote {
		rp := bridgesByID[remoteID]
		if rp == nil {
			continue
		}

		g.Go(func() error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			url := strings.TrimSuffix(rp.ServerURL, "/") + "/api/sync/push"
			client := c.clientFor(rp, false)

			for _, qi := range projectItems {
				item := qi.item
				payload := qi.payload
				ops := qi.ops

				itemStart := time.Now()
				slog.Info("push pipeline", "stage", "bridge_forward_item_start", "item_id", item.ID, "project_id", item.ProjectID)

				instanceID := payload.InstanceID
				if instanceID == "" {
					instanceID = "bridge-" + strconv.FormatInt(int64(rp.ID), 10)
				}
				instanceName := payload.InstanceName

				// Validate all ops and check for missing staged files using the shared pendingRoot.
				missing := false
				for _, op := range ops {
					if op.Type != "upload" && op.Type != "move" {
						continue
					}
					rel := strings.TrimPrefix(filepath.ToSlash(op.Path), "/")
					if !safeRelPath(rel) {
						slog.Error("bridge: unsafe path in queued ops", "id", item.ID, "path", rel)
						missing = true
						break
					}
					pendingUserID, _ := strconv.ParseInt(payload.PendingUser, 10, 64)
					stagedPath, err := stagedFile(item.ProjectID, rp.LocalPath, c.StorageRoot, c.TempDir, pendingUserID, rel, "")
					if err != nil {
						slog.Error("bridge: staged file missing for forward", "id", item.ID, "path", rel, "error", err)
						missing = true
						break
					}
					if _, err := os.Stat(stagedPath); err != nil {
						slog.Error("bridge: staged file missing for forward", "id", item.ID, "path", rel, "error", err)
						missing = true
						break
					}
				}
				if missing {
					backoff := parkingBackoff(item.Attempts)
					next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
					_ = c.Database.IncrementParkingAttempt(item.ID, "bridge_queues", next)
					slog.Info("push pipeline", "stage", "bridge_forward_item_end", "item_id", item.ID, "project_id", item.ProjectID, "duration_ms", time.Since(itemStart).Milliseconds(), "skipped", true, "reason", "missing_file")
					continue
				}

				// Push to the owner's regular sync endpoint with the bridge account.
				// Request factory rebuilds multipart from disk on each retry attempt.
				reqFactory := func() (*http.Request, error) {
					var body bytes.Buffer
					mw := multipart.NewWriter(&body)
					mw.WriteField("project_id", strconv.FormatInt(rp.ProjectID, 10))
					if gid := c.wireGlobalProjectID(rp); gid != "" {
						mw.WriteField("global_project_id", gid)
					}
					mw.WriteField("manifest", payload.Manifest)
					mw.WriteField("ops", payload.Ops)
					mw.WriteField("persistent_marks", payload.PersistentMarks)
					mw.WriteField("instance_id", instanceID)
					mw.WriteField("instance_name", instanceName)
					// 24.6-01 additive: real author DID separate from transport
					// (`pending_user`, `instance_id`, `instance_name` unchanged).
					mw.WriteField("author_did", payload.AuthorDID)

					// Use the SAME pendingRoot (already validated above) — no re-open needed.
					// The defer pendingRoot.Close() at the top level handles cleanup.
					for _, op := range ops {
						if op.Type != "upload" && op.Type != "move" {
							continue
						}
						rel := strings.TrimPrefix(filepath.ToSlash(op.Path), "/")
						if !safeRelPath(rel) {
							mw.Close()
							return nil, fmt.Errorf("unsafe path in queued ops: %s", rel)
						}
						pendingUserID, _ := strconv.ParseInt(payload.PendingUser, 10, 64)
						stagedPath, err := stagedFile(item.ProjectID, rp.LocalPath, c.StorageRoot, c.TempDir, pendingUserID, rel, "")
						if err != nil {
							mw.Close()
							return nil, fmt.Errorf("staged file missing for forward: %s: %w", rel, err)
						}
						data, err := os.ReadFile(stagedPath)
						if err != nil {
							mw.Close()
							return nil, fmt.Errorf("staged file missing for forward: %s: %w", rel, err)
						}
						part, perr := mw.CreateFormFile(op.Path, filepath.Base(op.Path))
						if perr != nil {
							mw.Close()
							return nil, fmt.Errorf("could not create form part: %w", perr)
						}
						if _, cerr := part.Write(data); cerr != nil {
							mw.Close()
							return nil, fmt.Errorf("could not copy staged file: %w", cerr)
						}
					}
					mw.Close()

					req, err := http.NewRequest("POST", url, bytes.NewReader(body.Bytes()))
					if err != nil {
						return nil, err
					}
					req.Header.Set("Content-Type", mw.FormDataContentType())
					// B+C: token is a write grant; bridge forwards use the same
					// token-first auth as bridge reads.
					c.setReadAuth(req, rp)
					return req, nil
				}

				resp, err := DoWithRetry(ctx, client, reqFactory, DefaultRetryConfig())
				if err != nil {
					slog.Error("bridge: forward to owner failed", "id", item.ID, "error", err)
					backoff := parkingBackoff(item.Attempts)
					next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
					_ = c.Database.IncrementParkingAttempt(item.ID, "bridge_queues", next)
					slog.Info("push pipeline", "stage", "bridge_forward_item_end", "item_id", item.ID, "project_id", item.ProjectID, "duration_ms", time.Since(itemStart).Milliseconds(), "error", err)
					continue
				}
				respBody, readErr := io.ReadAll(resp.Body)
				resp.Body.Close()

				if resp.StatusCode == http.StatusOK {
					c.Database.MarkBridgeItemForwarded(item.ID)
					slog.Info("bridge: item forwarded to owner", "id", item.ID, "project", item.ProjectID, "owner_project", rp.ProjectID)
				} else {
					slog.Warn("bridge: forward to owner rejected", "id", item.ID, "status", resp.StatusCode, "body", string(respBody))
					backoff := parkingBackoff(item.Attempts)
					next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
					_ = c.Database.IncrementParkingAttempt(item.ID, "bridge_queues", next)
					if readErr != nil {
						slog.Warn("bridge: could not read rejection body", "id", item.ID, "error", readErr)
					}
				}
				slog.Info("push pipeline", "stage", "bridge_forward_item_end", "item_id", item.ID, "project_id", item.ProjectID, "duration_ms", time.Since(itemStart).Milliseconds(), "status", resp.StatusCode)

				processedMu.Lock()
				processedCount++
				processedMu.Unlock()
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		slog.Error("bridge: forward group error", "error", err)
	}
	slog.Info("push pipeline", "stage", "bridge_forward_end", "duration_ms", time.Since(startTotal).Milliseconds(), "items_processed", processedCount)
}

// BridgePullLoop runs on a bridge node and periodically pulls manifest from the owner
// to keep the bridge's cached state fresh.
func (c *SyncClient) BridgePullLoop(ctx context.Context, interval time.Duration) {
	if c.Database == nil {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Run once immediately
	c.pullBridgeManifests()
	c.pullBridgeMirrors()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.pullBridgeManifests()
			c.pullBridgeMirrors()
		}
	}
}

// pullBridgeManifests pulls the latest manifest from the owner for every remote
// project, updates bridge_state if the manifest changed, and invalidates the
// local project_manifest_cache so downstream consumers see fresh data.
func (c *SyncClient) pullBridgeManifests() {
	rps, err := c.Database.ListRemoteProjects()
	if err != nil {
		slog.Error("bridge-pull: list remote projects failed", "error", err)
		return
	}

	for i := range rps {
		rp := &rps[i]
		if rp.RevokedAt != nil || rp.ServerURL == "" || rp.ProjectID == 0 {
			continue
		}
		// F-04 row scope: the backoff of one remote row must never suppress
		// or share state with another row for the same owner project.
		if c.shouldBridgeBackoff(int64(rp.ID)) {
			continue
		}

		manifest, etag, err := c.fetchOwnerManifest(rp)
		if err != nil {
			// F-04 row scope: the backoff of one remote row must never suppress
			// or share state with another row for the same owner project. The
			// ceiling and doubling shape live in advanceBridgeBackoff.
			rowID := int64(rp.ID)
			c.advanceBridgeBackoff(rowID)
			if errors.Is(err, ErrBridgeUnauthorized) {
				// F-05 fast path: stale credentials. The row backs off like
				// any other failure, but instead of logging ERROR every tick
				// it surfaces an auth-needs-attention state (BridgeNeedsAuth)
				// the UI reads as Sin señal. Only the transition warns; while
				// the flag stands the loop stays at Debug. No credential
				// material is logged — BasicAuth values never leave the
				// request, and the error carries only the owner's body.
				if c.markBridgeAuthFailed(rowID) {
					slog.Warn("bridge-pull: owner rejected stored credentials, backing off — re-invite to heal",
						"project", rp.ProjectID, "retry_in", c.bridgePullBackoff[rowID].delay.String())
				} else {
					slog.Debug("bridge-pull: still unauthorized, waiting for backoff", "project", rp.ProjectID)
				}
				continue
			}
			slog.Error("bridge-pull: fetch failed", "project", rp.ProjectID, "error", err)
			continue
		}
		c.resetBridgeBackoff(int64(rp.ID))
		// A successful pull proves the stored credentials work: any earlier
		// auth-attention state for this row is definitionally stale.
		c.clearBridgeAuthFailed(int64(rp.ID))

		// Compare with cached state — skip if unchanged. Remote-scoped: two
		// rows for one owner project converge independently.
		state, _ := c.Database.GetBridgeStateByRemote(int64(rp.ID))
		if state != nil && state.LastOwnerManifest != "" {
			cachedETag := `"` + sync.ShortHash(state.LastOwnerManifest) + `"`
			if etag != "" && etag == cachedETag {
				continue
			}
		}

		// Save previous manifest for delta computation (correlation)
		prevManifest := ""
		if state != nil {
			prevManifest = state.LastOwnerManifest
		}

		now := time.Now()
		if state == nil {
			state = &db.BridgeState{ProjectID: rp.ProjectID, RemoteProjectID: int64(rp.ID)}
		}
		state.LastOwnerManifest = manifest
		state.LastSyncAt = &now
		if err := c.Database.SetBridgeStateRemote(state); err != nil {
			slog.Error("bridge-pull: state update failed", "project", rp.ProjectID, "error", err)
			continue
		}

		// Correlate manifest delta with bridge_queues/to_authority items
		// to set forwarded_change_id for review_status tracking.
		if prevManifest != "" && prevManifest != manifest {
			c.correlateBridgeQueuesWithManifestDelta(rp.ProjectID, prevManifest, manifest)
		}

		// Invalidate the manifest cache of the project the bridge serves to
		// collaborators: the local mirror id when this row registered one.
		// A direct share (no mirror) serves no local cache: invalidating by
		// the owner's project number would wipe whatever local project
		// happens to share the number, so nothing is invalidated then.
		if state.LocalProjectID != 0 {
			c.Database.DeleteProjectManifestCache(state.LocalProjectID)
		}
		slog.Info("bridge-pull: manifest refreshed", "project", rp.ProjectID, "etag", etag)
	}
}

// correlateBridgeQueuesWithManifestDelta correlates the manifest delta with
// bridge_queues/to_authority items to set forwarded_change_id.
// This enables the review_status in bridge pull responses.
// Only correlates exact path matches (moves/deletes excluded per plan).
func (c *SyncClient) correlateBridgeQueuesWithManifestDelta(projectID int64, prevManifest, newManifest string) {
	prev, err := sync.LoadManifest(prevManifest)
	if err != nil {
		slog.Warn("bridge: failed to parse prev manifest for correlation", "project", projectID, "error", err)
		return
	}
	new, err := sync.LoadManifest(newManifest)
	if err != nil {
		slog.Warn("bridge: failed to parse new manifest for correlation", "project", projectID, "error", err)
		return
	}

	delta := sync.ComputeDelta(new, prev)
	for _, op := range delta {
		// Only correlate exact path matches for upload/move ops
		// Moves/deletes require additional logic (deferred to future plan)
		if op.Type != "upload" && op.Type != "move" {
			continue
		}
		path := op.Path

		// Find bridge queue items for this exact path
		items, err := c.Database.GetBridgeQueuesByPaths(projectID, path)
		if err != nil {
			slog.Warn("bridge: GetBridgeQueuesByPaths failed", "project", projectID, "path", path, "error", err)
			continue
		}

		for _, item := range items {
			// Only correlate items that don't already have forwarded_change_id
			if item.ForwardedChangeID == 0 {
				changeID, err := c.Database.GetPendingChangeIDByPath(projectID, path)
				if err != nil {
					slog.Warn("bridge: GetPendingChangeIDByPath failed", "project", projectID, "path", path, "error", err)
					continue
				}
				if changeID > 0 {
					if err := c.Database.SetBridgeQueueForwardedChangeID(item.ID, changeID); err != nil {
						slog.Warn("bridge: SetBridgeQueueForwardedChangeID failed", "queue_id", item.ID, "change_id", changeID, "error", err)
					} else {
						slog.Info("bridge: correlated queue with pending change", "queue_id", item.ID, "change_id", changeID, "path", path)
					}
				}
			}
		}
	}
}

// fetchOwnerManifest GETs the owner's manifest for a single remote project.
// It sends If-None-Match so the owner can short-circuit with 304 when nothing
// changed. Returns the raw manifest JSON, the response ETag, or an error.
func (c *SyncClient) fetchOwnerManifest(rp *db.RemoteProject) (manifest, etag string, err error) {
	u := strings.TrimSuffix(rp.ServerURL, "/") + "/api/sync/manifest?project_id=" +
		strconv.FormatInt(rp.ProjectID, 10)
	if gid := c.wireGlobalProjectID(rp); gid != "" {
		u += "&global_project_id=" + url.QueryEscape(gid)
	}
	lastManifest := rp.LastManifest
	reqFactory := func() (*http.Request, error) {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil, err
		}
		// Use the same read credential as PullChanges: a hosted join stores an
		// authority-signed invite token on the row, and /api/sync/manifest is
		// mounted behind ReadTokenAuth. Sending stale Basic Auth here was the
		// "owner rejected stored credentials — re-invite to heal" 401 loop;
		// rows without a token keep the Basic Auth fallback unchanged.
		c.setReadAuth(req, rp)
		if lastManifest != "" {
			req.Header.Set("If-None-Match", `"`+sync.ShortHash(lastManifest)+`"`)
		}
		return req, nil
	}

	resp, err := DoWithRetry(context.Background(), c.clientFor(rp, false), reqFactory, DefaultRetryConfig())
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		if lastManifest != "" {
			return lastManifest, `"` + sync.ShortHash(lastManifest) + `"`, nil
		}
		return "", "", fmt.Errorf("304 but no local manifest")
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == http.StatusUnauthorized {
			return "", "", fmt.Errorf("%w: manifest fetch 401: %s", ErrBridgeUnauthorized, strings.TrimSpace(string(body)))
		}
		return "", "", fmt.Errorf("manifest fetch %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out struct {
		Manifest string `json:"manifest"`
		ETag     string `json:"etag"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", err
	}
	return out.Manifest, out.ETag, nil
}

func (c *SyncClient) shouldBridgeBackoff(projectID int64) bool {
	if c.bridgePullBackoff == nil {
		return false
	}
	st, ok := c.bridgePullBackoff[projectID]
	if !ok || st.delay == 0 {
		return false
	}
	return time.Since(st.lastTry) < st.delay
}

func (c *SyncClient) advanceBridgeBackoff(projectID int64) {
	if c.bridgePullBackoff == nil {
		c.bridgePullBackoff = make(map[int64]pullBackoffState)
	}
	st := c.bridgePullBackoff[projectID]
	if st.delay == 0 {
		st.delay = time.Minute
	} else {
		st.delay *= 2
		if st.delay > bridgePullMaxBackoff {
			st.delay = bridgePullMaxBackoff
		}
	}
	st.lastTry = time.Now()
	c.bridgePullBackoff[projectID] = st
}

func (c *SyncClient) resetBridgeBackoff(projectID int64) {
	if c.bridgePullBackoff == nil {
		return
	}
	delete(c.bridgePullBackoff, projectID)
}

// BridgeNeedsAuth reports whether the owner's last answer for this remote row
// was a credential rejection (401). This is the surfaced F-05 state: the row
// backs off quietly and the UI keeps showing Sin señal (presence never stamps
// on a failed pull), with no raw 401 string reaching any rendering. Only the
// BridgePullLoop goroutine writes it; readers are nil-safe.
func (c *SyncClient) BridgeNeedsAuth(remoteID int64) bool {
	if c == nil || c.bridgeAuthFailed == nil {
		return false
	}
	_, bad := c.bridgeAuthFailed[remoteID]
	return bad
}

// ResetBridgeAuth clears the auth-attention state and the backoff for one
// remote row. Callers are the credential-refresh funnels — mirror
// (re-)register and the re-invite accept paths that store fresh
// username/password — so a re-invite heals the row on the next tick instead
// of waiting out up to 30m of backoff. Nil-safe.
func (c *SyncClient) ResetBridgeAuth(remoteID int64) {
	if c == nil {
		return
	}
	c.resetBridgeBackoff(remoteID)
	c.clearBridgeAuthFailed(remoteID)
}

// markBridgeAuthFailed records the first 401 for a row. It reports true only
// on the transition (absent → present) so the loop warns once and stays quiet
// afterwards. Only called from the single BridgePullLoop goroutine.
func (c *SyncClient) markBridgeAuthFailed(remoteID int64) bool {
	if c.bridgeAuthFailed == nil {
		c.bridgeAuthFailed = make(map[int64]time.Time)
	}
	if _, dup := c.bridgeAuthFailed[remoteID]; dup {
		return false
	}
	c.bridgeAuthFailed[remoteID] = time.Now()
	return true
}

// clearBridgeAuthFailed drops the auth-attention state for a row without
// touching its backoff. Only called from the single BridgePullLoop goroutine
// (success path) and ResetBridgeAuth.
func (c *SyncClient) clearBridgeAuthFailed(remoteID int64) {
	if c.bridgeAuthFailed == nil {
		return
	}
	delete(c.bridgeAuthFailed, remoteID)
}

// cancelBridgePush cancels a bridge push by POSTing to /api/bridge/push/cancel.
// Best-effort: ignores network errors.
func (c *SyncClient) cancelBridgePush(bridgeQueueID int64, rp *db.RemoteProject) error {
	if bridgeQueueID <= 0 || rp == nil {
		return nil
	}
	url := strings.TrimSuffix(rp.ServerURL, "/") + "/api/bridge/push/cancel"
	payload, _ := json.Marshal(map[string]interface{}{"bridge_queue_id": bridgeQueueID})
	req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(rp.Username, rp.Password)
	client := c.clientFor(rp, true)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
