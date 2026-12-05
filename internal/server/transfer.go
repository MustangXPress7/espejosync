package server

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

// TransferState is the live progress of one remote-project sync operation
// (push or pull), consumed by the dashboard via a polling endpoint.
type TransferState struct {
	Phase     string    `json:"phase"`
	Transport string    `json:"transport"` // "p2p" | "http" | ""
	Path      string    `json:"path"`
	Bytes     int64     `json:"bytes"`
	Total     int64     `json:"total"`
	StartedAt time.Time `json:"started_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var (
	transferMu sync.Mutex
	transfers  = map[int64]TransferState{}
)

// ReportTransfer records byte progress; called from SyncClient.OnProgress.
func ReportTransfer(rpID int64, phase, transport string, sent, total int64) {
	transferMu.Lock()
	defer transferMu.Unlock()
	st := transfers[rpID]
	if st.Phase != phase || time.Since(st.UpdatedAt) > time.Minute {
		st = TransferState{Phase: phase, StartedAt: time.Now()}
	}
	st.Transport = transport
	st.Bytes, st.Total, st.UpdatedAt = sent, total, time.Now()
	transfers[rpID] = st
}

func ClearTransfer(rpID int64) {
	transferMu.Lock()
	delete(transfers, rpID)
	transferMu.Unlock()
}

// handleTransferStatus answers GET /api/remote-projects/push/status?id=N for
// the UI progress bar.
func (s *Server) handleTransferStatus(w http.ResponseWriter, r *http.Request) {	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid id")
		return
	}
	transferMu.Lock()
	st, ok := transfers[id]
	transferMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]interface{}{"active": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"active":    true,
		"phase":     st.Phase,
		"transport": st.Transport,
		"bytes":     st.Bytes,
		"total":     st.Total,
		"started":   st.StartedAt,
		"updated":   st.UpdatedAt,
	})
}

// handlePullStatus answers GET /api/remote-projects/pull/status?id=N for the
// background accept-pull progress (22.12-01, D-01/D-02). Same shape as the
// push status route, gated the same way (T-22.12-02): only an in-flight pull
// phase reports active — a push (or any other phase) for the same id reads
// inactive here, so the contact pastilla never paints push bytes as pull
// progress.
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
	transferMu.Lock()
	st, ok := transfers[id]
	transferMu.Unlock()
	if !ok || st.Phase != "pull" {
		writeJSON(w, http.StatusOK, map[string]interface{}{"active": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"active":    true,
		"phase":     st.Phase,
		"transport": st.Transport,
		"bytes":     st.Bytes,
		"total":     st.Total,
		"started":   st.StartedAt,
		"updated":   st.UpdatedAt,
	})
}
