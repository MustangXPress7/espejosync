package server

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TransferState is the live progress of one remote-project sync operation
// (push or pull), consumed by the dashboard via a polling endpoint.
//
// Extended additively (24.9-03): source/direction/metadata fields are added
// alongside the existing per-rpID push/pull shape, which is preserved as the
// default. Keyed per-transfer by id/source/direction/session_id when
// available; legacy String(rpID) keying remains the default.
type TransferState struct {
	Phase       string    `json:"phase"`
	Transport   string    `json:"transport"` // "p2p" | "http" | ""
	Path        string    `json:"path"`
	Bytes       int64     `json:"bytes"`
	Total       int64     `json:"total"`
	StartedAt   time.Time `json:"started_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Source      string    `json:"source"`    // "remote_projects" | "server_push" | ...
	Direction   string    `json:"direction"` // "push" | "pull" | "upload" | "download" | ""
	ProjectName string    `json:"project_name"`
	Origin      string    `json:"origin"`
	Destination string    `json:"destination"`
	Server      string    `json:"server"`
	ID          string    `json:"id"` // canonical detailed id (defaults strconv.FormatInt(rpID,10))
	Kind        string    `json:"kind"`
	SessionID   string    `json:"session_id"`
	Staged      bool      `json:"staged"`
	Parked      bool      `json:"parked"`
	RealAck     bool      `json:"real_ack"`
}

var (
	transferMu sync.Mutex
	// Keyed by canonical id: legacy String(rpID) by default, or the detailed
	// id/source/direction/session_id key when available.
	transfers = map[string]TransferState{}
)

// defaultTransferKey returns the canonical key used to store/read a transfer:
// the detailed id when available, else strconv.FormatInt(rpID,10).
func defaultTransferKey(rpID int64, id string) string {
	if id == "" {
		return strconv.FormatInt(rpID, 10)
	}
	return id
}

// transferCompositeKey builds the direction-isolated map key
// rpID|source|direction|session_id (24.15-04, G-24.15-3e). Receiver call
// sites that pass an empty id get this key so a pull/download can never
// overwrite a live push (and vice versa) under the single legacy key.
func transferCompositeKey(rpID int64, source, direction, sessionID string) string {
	return fmt.Sprintf("%d|%s|%s|%s", rpID, source, direction, sessionID)
}

// transferReadTTL bounds how long a reported entry stays readable through
// the status endpoints. It governs post-completion reports (pull served,
// download, inbox, bridge, upload commit) that intentionally do not clear
// on handler return (24.15-04): they expire by TTL instead of lingering.
const transferReadTTL = 5 * time.Minute

// ReportTransferDetailed records real byte progress with full transfer
// metadata and stores it keyed by id/source/direction/session_id when
// available. Only real verified byte events at verified in/out points; no
// fabricated bytes/success. real_ack requires canonical-tree ack.
func ReportTransferDetailed(
	rpID int64, phase, transport string, sent, total int64,
	source, direction, projectName, origin, destination, server, id, kind, sessionID string,
	staged, parked, realAck bool,
) {
	transferMu.Lock()
	defer transferMu.Unlock()

	// Key discipline (24.15-04): a non-empty id keeps the legacy keying
	// exactly (ReportTransfer and the emitter callers keep working and
	// clearTransferKeyed removes only that legacy entry). An empty id with
	// a resolved rpID keys by rpID|source|direction|session_id so receiver
	// directions never overwrite each other. rpID == 0 keeps the legacy
	// key ("0"), preserving the old behaviour for unattributed reports.
	key := defaultTransferKey(rpID, id)
	if id == "" && rpID != 0 {
		key = transferCompositeKey(rpID, source, direction, sessionID)
	}
	st := transfers[key]

	if st.Phase != phase || time.Since(st.UpdatedAt) > time.Minute {
		st = TransferState{
			Phase:       phase,
			StartedAt:   time.Now(),
			Source:      source,
			Direction:   direction,
			ProjectName: projectName,
			Origin:      origin,
			Destination: destination,
			Server:      server,
			ID:          id,
			Kind:        kind,
			SessionID:   sessionID,
			Staged:      staged,
			Parked:      parked,
			RealAck:     realAck,
		}
	}
	st.Transport = transport
	st.Bytes, st.Total, st.UpdatedAt = sent, total, time.Now()
	st.Phase = phase
	st.Source = source
	st.Direction = direction
	st.ProjectName = projectName
	st.Origin = origin
	st.Destination = destination
	st.Server = server
	st.ID = id
	st.Kind = kind
	st.SessionID = sessionID
	st.Staged = staged
	st.Parked = parked
	st.RealAck = realAck

	transfers[key] = st
	if testHookReportTransferDetailed != nil {
		testHookReportTransferDetailed(st)
	}
}

// testHookReportTransferDetailed, when non-nil, captures the last
// TransferState reported by ReportTransferDetailed. Used by tests to verify
// the call site without racing the deferred ClearTransfer in handlers. Nil in
// production (no overhead).
var testHookReportTransferDetailed func(TransferState)

// ReportTransfer records byte progress; called from SyncClient.OnProgress.
// Thin wrapper around ReportTransferDetailed preserving the existing
// signature and defaults (source='remote_projects', direction=phase,
// session_id='').
func ReportTransfer(rpID int64, phase, transport string, sent, total int64) {
	ReportTransferDetailed(
		rpID, phase, transport, sent, total,
		"remote_projects", phase, "", "", "", "",
		strconv.FormatInt(rpID, 10), "", "", false, false, false,
	)
}

func ClearTransfer(rpID int64) {
	transferMu.Lock()
	delete(transfers, strconv.FormatInt(rpID, 10))
	transferMu.Unlock()
}

// clearTransferComposite removes exactly the composite entry built from
// its four coordinates — never a prefix sweep by rpID, which would be
// direction-blind and could delete a live entry of the other direction
// (24.15-04, G-24.15-3e). Same exact-key pattern as ClearTransferByKey.
func clearTransferComposite(rpID int64, source, direction, sessionID string) {
	transferMu.Lock()
	delete(transfers, transferCompositeKey(rpID, source, direction, sessionID))
	transferMu.Unlock()
}

// ClearTransferByKey removes a transfer stored under a detailed id/source/
// direction/session_id key.
func ClearTransferByKey(key string) {
	transferMu.Lock()
	delete(transfers, key)
	transferMu.Unlock()
}

// clearTransferKeyed removes a transfer's legacy rpID key and, when a
// detailed/compound key was used at report time, that key too. Wires
// ClearTransferByKey into the cleanup path so compound-keyed transfers are
// actually cleaned up (WR-03). Safe to call with the legacy id only: the
// second delete is a no-op when id equals the legacy key.
func clearTransferKeyed(rpID int64, id string) {
	transferMu.Lock()
	delete(transfers, strconv.FormatInt(rpID, 10))
	if id != "" && id != strconv.FormatInt(rpID, 10) {
		delete(transfers, id)
	}
	transferMu.Unlock()
}

// transferByID returns the transfer for rpID, looking up the legacy key first
// and falling back to a compound-key scan (<rpID>|source|direction|session_id)
// so transfers stored under a detailed key remain visible to status polling
// (WR-04).
func transferByID(rpID int64) (TransferState, bool) {
	transferMu.Lock()
	defer transferMu.Unlock()
	legacy := strconv.FormatInt(rpID, 10)
	if st, ok := transfers[legacy]; ok {
		return st, true
	}
	prefix := legacy + "|"
	for key, st := range transfers {
		if strings.HasPrefix(key, prefix) {
			return st, true
		}
	}
	return TransferState{}, false
}

// transferMatchesDirection reports whether st belongs to the requested
// direction family: "push" accepts direction/phase push|upload, "pull"
// accepts pull|download (case-insensitive). Anything else (e.g. legacy
// "conflict_resolved" or "descargando" phases) matches neither direction.
func transferMatchesDirection(st TransferState, want string) bool {
	var accepted [2]string
	switch strings.ToLower(want) {
	case "push":
		accepted = [2]string{"push", "upload"}
	case "pull":
		accepted = [2]string{"pull", "download"}
	default:
		return false
	}
	for _, v := range []string{st.Direction, st.Phase} {
		lv := strings.ToLower(strings.TrimSpace(v))
		if lv == accepted[0] || lv == accepted[1] {
			return true
		}
	}
	return false
}

// transferByIDDirection returns the most recent live entry for rpID that
// belongs to want ("push" or "pull"): candidates are the legacy entry plus
// every composite entry under the <rpID>| prefix. Entries whose UpdatedAt
// is older than transferReadTTL are ignored (they govern post-completion
// reports with no clear on handler return); a zero UpdatedAt is treated as
// untimestamped fixture data, never as expired, because production reports
// always stamp UpdatedAt in ReportTransferDetailed.
func transferByIDDirection(rpID int64, want string) (TransferState, bool) {
	transferMu.Lock()
	defer transferMu.Unlock()
	legacy := strconv.FormatInt(rpID, 10)
	type candidate struct {
		key string
		st  TransferState
	}
	var cands []candidate
	if st, ok := transfers[legacy]; ok {
		cands = append(cands, candidate{legacy, st})
	}
	prefix := legacy + "|"
	for key, st := range transfers {
		if strings.HasPrefix(key, prefix) {
			cands = append(cands, candidate{key, st})
		}
	}
	// Deterministic most-recent-first order (key breaks UpdatedAt ties).
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].st.UpdatedAt.Equal(cands[j].st.UpdatedAt) {
			return cands[i].key < cands[j].key
		}
		return cands[i].st.UpdatedAt.Before(cands[j].st.UpdatedAt)
	})
	for i := len(cands) - 1; i >= 0; i-- {
		st := cands[i].st
		if !st.UpdatedAt.IsZero() && time.Since(st.UpdatedAt) > transferReadTTL {
			continue
		}
		if transferMatchesDirection(st, want) {
			return st, true
		}
	}
	return TransferState{}, false
}

// transferStatusResponse builds the status payload emitted by both status
// handlers: the legacy fields plus the extended metadata fields where present.
func transferStatusResponse(st TransferState) map[string]interface{} {
	resp := map[string]interface{}{
		"active":    true,
		"phase":     st.Phase,
		"transport": st.Transport,
		"bytes":     st.Bytes,
		"total":     st.Total,
		"started":   st.StartedAt,
		"updated":   st.UpdatedAt,
	}
	if st.Source != "" {
		resp["source"] = st.Source
	}
	if st.Direction != "" {
		resp["direction"] = st.Direction
	}
	if st.ProjectName != "" {
		resp["project_name"] = st.ProjectName
	}
	if st.Origin != "" {
		resp["origin"] = st.Origin
	}
	if st.Destination != "" {
		resp["destination"] = st.Destination
	}
	if st.Server != "" {
		resp["server"] = st.Server
	}
	if st.ID != "" {
		resp["id"] = st.ID
	}
	if st.Kind != "" {
		resp["kind"] = st.Kind
	}
	if st.SessionID != "" {
		resp["session_id"] = st.SessionID
	}
	resp["staged"] = st.Staged
	resp["parked"] = st.Parked
	resp["real_ack"] = st.RealAck
	return resp
}

// handleTransferStatus answers GET /api/remote-projects/push/status?id=N for
// the UI progress bar.
func (s *Server) handleTransferStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	st, ok := transferByIDDirection(id, "push")
	if !ok {
		writeJSON(w, http.StatusOK, map[string]interface{}{"active": false})
		return
	}
	writeJSON(w, http.StatusOK, transferStatusResponse(st))
}

// handlePullStatus answers GET /api/remote-projects/pull/status?id=N for the
// background accept-pull progress (22.12-01, D-01/D-02). Same shape as the
// push status route, gated the same way (T-22.12-02): only a pull-family
// (pull|download) entry reports active — a push entry for the same id reads
// inactive here, so the contact pastilla never paints push bytes as pull
// progress. Direction filtering is symmetric in handleTransferStatus
// (24.15-04): each endpoint reads only its own direction family.
func (s *Server) handlePullStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	st, ok := transferByIDDirection(id, "pull")
	if !ok {
		writeJSON(w, http.StatusOK, map[string]interface{}{"active": false})
		return
	}
	writeJSON(w, http.StatusOK, transferStatusResponse(st))
}
