package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
)

// ParkingEntry is the single normalized shape of a change waiting for a
// decision or a delivery. It lets the UI show one parking timeline instead of
// four separate queues (pending, inbox, bridge, incoming).
type ParkingEntry struct {
	ID              string `json:"id"`
	RawID           int64  `json:"raw_id"`
	Source          string `json:"source"`
	Direction       string `json:"direction"`
	Kind            string `json:"kind"`
	State           string `json:"state"`
	RawStatus       string `json:"raw_status,omitempty"`
	ProjectID       int64  `json:"project_id"`
	RemoteProjectID int64  `json:"remote_project_id,omitempty"`
	ProjectName     string `json:"project_name,omitempty"`
	DestDID         string `json:"dest_did,omitempty"`
	OriginDID       string `json:"origin_did,omitempty"`
	Actor           string `json:"actor,omitempty"`
	Path            string `json:"path,omitempty"`
	Origin          string `json:"origin,omitempty"`
	Attempts        int    `json:"attempts,omitempty"`
	CreatedAt       string `json:"created_at"`
	ExpiresAt       string `json:"expires_at,omitempty"`
	NextRetryAt     string `json:"next_retry_at,omitempty"`
}

// handleParking returns the authority-side parking view: one object and one
// state vocabulary over the unified parking queue, addressed by project + DID.
func (s *Server) handleParking(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)
	var projects []db.Project
	if raw := r.URL.Query().Get("project_id"); raw != "" {
		pid, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || pid <= 0 {
			http.Error(w, `{"error":"invalid project_id"}`, http.StatusBadRequest)
			return
		}
		project, err := s.database.GetProjectByID(pid)
		if err != nil {
			http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
			return
		}
		if project.OwnerID != userID {
			http.Error(w, `{"error":"only the owner can see this parking"}`, http.StatusForbidden)
			return
		}
		projects = append(projects, *project)
	} else {
		all, err := s.database.ListProjects(userID)
		if err != nil {
			http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
			return
		}
		for _, p := range all {
			if p.OwnerID == userID {
				projects = append(projects, p)
			}
		}
	}

	entries := make([]ParkingEntry, 0)
	for i := range projects {
		entries = append(entries, parkingForProject(s.database, &projects[i])...)
	}
	// Collaborator side: incoming changes from every active remote project.
	// The owner-side query stays project-scoped; the global parking panel can
	// show both directions with the same state vocabulary.
	if r.URL.Query().Get("project_id") == "" {
		userID := GetUserID(r)
		if remotes, err := s.database.ListRemoteProjects(); err == nil {
			for i := range remotes {
				if remotes[i].RevokedAt != nil {
					continue
				}
				entries = append(entries, parkingForRemoteProject(s.database, &remotes[i])...)
				// Also include collaborator's push pipeline (server_pending + bridge_queues/to_authority)
				entries = append(entries, parkingForCollaboratorPushPipeline(s.database, &remotes[i], userID)...)
				// A custodian hosts projects as remote_projects rows, with no
				// local projects row. Pushes received for those projects land in
				// pending_changes / bridge_queues keyed by rp.ProjectID and were
				// invisible: the owner-only projection above needs a local
				// projects row, and the collaborator projection reads only
				// incoming_changes and pending_inbox. Reuse the SAME read-only
				// parking projection here so every row addressed to a hosted
				// project is visible. No decision field or endpoint is added.
				if remotes[i].ProjectID > 0 {
					hosted := &db.Project{ID: remotes[i].ProjectID, Name: remotes[i].ProjectName}
					entries = append(entries, parkingForProject(s.database, hosted)...)
				}
			}
		}
	}

	// A project can be seen from both the local and the remote side (for
	// example the owner's own tracking row, or a hosted row above). Keep one
	// entry per source+id so the union shown in Pendientes never duplicates a
	// change. Stable IDs are namespaced by source in every projection.
	entries = dedupeParkingEntries(entries)

	// Split parking (in-transit) from alerts (needs attention) via the ?view
	// query param. Default (no param or view=parking) = in-transit buffer only.
	// view=pending = every in-transit row, including pending-delivery; the
	// Pendientes window uses it. view=alerts = needs-attention only.
	view := r.URL.Query().Get("view")
	filter := parkingViewFilter(view)
	filtered := make([]ParkingEntry, 0, len(entries))
	for _, e := range entries {
		if filter(e) {
			filtered = append(filtered, e)
		}
	}
	entries = filtered

	sort.SliceStable(entries, func(i, j int) bool {
		ti, tj := parseParkingTime(entries[i].CreatedAt), parseParkingTime(entries[j].CreatedAt)
		if ti.IsZero() || tj.IsZero() {
			return entries[i].CreatedAt > entries[j].CreatedAt
		}
		return ti.After(tj)
	})

	counts := map[string]int{}
	for _, e := range entries {
		counts[e.State]++
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"entries": entries,
		"counts":  counts,
	})
}

// parkingViewFilter returns a predicate that selects ParkingEntry states based
// on the requested view. view="parking" (default) admits only in-transit
// states (parked, delivered), excluding pending-delivery rows so the views stay
// disjoint. view="alerts" admits only needs-attention states (applied,
// rejected, expired, and anything else not in-transit). A TTL-passed mailbox
// row becomes `expired` in parkingStateFromInbox and therefore lands here —
// the existing alerts panel, with no new endpoint or view parameter (D-05).
// view="pending-delivery"
// admits only bridge-queue rows pushed to a collaborator that are still parked
// (queued, not yet forwarded/acked) — items waiting for the owner to connect.
// view="pending" is the union used by the Pendientes window: rows still waiting
// for delivery (`parked`, including pending-delivery). A `delivered` row has
// already been handed to its recipient — it is fulfilled for that sender and
// must stop accumulating in the panel (23.19-10 Task 5). The row itself stays in
// the queue with ack_at pending, so the recipient ack path is unchanged.
func parkingViewFilter(view string) func(ParkingEntry) bool {
	inTransit := map[string]bool{"parked": true, "delivered": true}
	// pendingDelivery selects bridge_queues rows pushed to a collaborator that
	// are still parked: "pending until the owner connects."
	pendingDelivery := func(e ParkingEntry) bool {
		// The projection is one queue per recipient (project + DID): when the
		// address is present it is the discriminator, not `source`. Legacy
		// rows without an address fall back to their source/direction marker.
		if e.DestDID != "" {
			return e.ProjectID > 0 && e.Direction == "to_collaborator" && e.State == "parked"
		}
		return e.Source == "bridge_queues" && e.Direction == "to_collaborator" && e.State == "parked"
	}
	return func(e ParkingEntry) bool {
		switch view {
		case "alerts":
			return !inTransit[e.State]
		case "pending-delivery":
			return pendingDelivery(e)
		case "pending":
			// G-24.15-3f: a delivered member_added notice is fulfilled the
			// moment the owner's pull serves it (unlike a delivered change,
			// it awaits no authority decision), so it leaves this view.
			// Parked notices and delivered rows of every other Kind keep
			// the admission below unchanged.
			if e.Source == "pending_inbox" && e.Kind == "member_added" && e.State == "delivered" {
				return false
			}
			// Rows already pushed to a collaborator are fulfilled for this
			// node (`to_collaborator`); rows delivered TO the authority still
			// await a decision and must stay visible (23.18 custodian contract).
			return e.State == "parked" || (e.State == "delivered" && e.Direction == "to_authority")
		default:
			return inTransit[e.State] && !pendingDelivery(e)
		}
	}
}

// dedupeParkingEntries collapses rows that two projections can produce for the
// same change (e.g. pending_inbox keyed by a local project and by its hosted
// remote_projects row). The first occurrence wins; every projection fills the
// same ParkingEntry shape, so no information is lost.
func dedupeParkingEntries(entries []ParkingEntry) []ParkingEntry {
	seen := make(map[string]bool, len(entries))
	out := make([]ParkingEntry, 0, len(entries))
	for _, e := range entries {
		if e.ID != "" {
			if seen[e.ID] {
				continue
			}
			seen[e.ID] = true
		}
		out = append(out, e)
	}
	return out
}

func parkingForProject(database *db.Database, project *db.Project) []ParkingEntry {
	entries := make([]ParkingEntry, 0)

	if pending, err := database.GetPendingChanges(project.ID); err == nil {
		for _, pc := range pending {
			path := pc.TargetPath
			if path == "" {
				path = pc.SourcePath
			}
			origin := pc.Username
			if origin == "" {
				origin = pc.SourceInstance
			}
			entries = append(entries, ParkingEntry{
				ID:          fmt.Sprintf("pending:%d", pc.ID),
				RawID:       pc.ID,
				Source:      "pending_changes",
				Direction:   "to_authority",
				Kind:        pc.Action,
				State:       parkingStateFromPending(pc.Status),
				RawStatus:   pc.Status,
				ProjectID:   project.ID,
				ProjectName: project.Name,
				Path:        path,
				Origin:      origin,
				CreatedAt:   pc.CreatedAt.UTC().Format(time.RFC3339),
			})
		}
	} else {
		slog.Warn("parking: GetPendingChanges failed", "project_id", project.ID, "error", err)
	}

	if inbox, err := database.GetInboxForProject(project.ID); err == nil {
		for _, e := range inbox {
			entries = append(entries, ParkingEntry{
				ID:          fmt.Sprintf("inbox:%d", e.ID),
				RawID:       e.ID,
				Source:      "pending_inbox",
				Direction:   "to_authority",
				Kind:        e.Kind,
				State:       parkingStateFromInbox(e.Status),
				RawStatus:   e.Status,
				ProjectID:   project.ID,
				ProjectName: project.Name,
				DestDID:     e.DestDID,
				OriginDID:   e.OriginDID,
				Actor:       e.Actor,
				Origin:      e.MemberDID,
				Attempts:    e.Attempts,
				CreatedAt:   e.CreatedAt,
			})
		}
	} else {
		slog.Warn("parking: GetInboxForProject failed", "project_id", project.ID, "error", err)
	}

	if bridge, err := database.ListBridgeQueueForProject(project.ID); err == nil {
		for _, q := range bridge {
			direction := "to_authority"
			if q.Direction == "down" {
				direction = "to_collaborator"
			}
			expiresAt := q.ExpiresAt
			if t := parseParkingTime(q.ExpiresAt); !t.IsZero() {
				expiresAt = t.UTC().Format(time.RFC3339)
			}
			nextRetryAt := q.NextRetryAt
			if t := parseParkingTime(q.NextRetryAt); !t.IsZero() {
				nextRetryAt = t.UTC().Format(time.RFC3339)
			}
			entries = append(entries, ParkingEntry{
				ID:          fmt.Sprintf("bridge:%d", q.ID),
				RawID:       q.ID,
				Source:      "bridge_queues",
				Direction:   direction,
				Kind:        "change",
				State:       parkingStateFromBridge(q.Status),
				RawStatus:   q.Status,
				ProjectID:   project.ID,
				ProjectName: project.Name,
				Origin:      q.SourceInstanceID,
				Attempts:    q.Attempts,
				CreatedAt:   q.CreatedAt.UTC().Format(time.RFC3339),
				ExpiresAt:   expiresAt,
				NextRetryAt: nextRetryAt,
			})
		}
	} else {
		slog.Warn("parking: ListBridgeQueueForProject failed", "project_id", project.ID, "error", err)
	}

	// Project bridge_queues/to_collaborator (owner -> collaborator force-push)
	if bridgeToCollab, err := database.ListBridgeToCollaborator(project.ID); err == nil {
		for _, b := range bridgeToCollab {
			origin := fmt.Sprintf("user:%d", b.MemberUserID)
			if u, uerr := database.GetUserByID(b.MemberUserID); uerr == nil && u != nil {
				if u.VisibleName != "" {
					origin = u.VisibleName
				} else if u.Username != "" {
					origin = u.Username
				}
			}
			created := b.CreatedAt
			if t := parseParkingTime(b.CreatedAt); !t.IsZero() {
				created = t.UTC().Format(time.RFC3339)
			}
			entries = append(entries, ParkingEntry{
				ID:          fmt.Sprintf("bridge_collab:%d", b.ID),
				RawID:       b.ID,
				Source:      "bridge_queues",
				Direction:   "to_collaborator",
				Kind:        "change",
				State:       b.State,
				RawStatus:   b.RawStatus,
				ProjectID:   project.ID,
				ProjectName: project.Name,
				Origin:      origin,
				Attempts:    b.Attempts,
				CreatedAt:   created,
				ExpiresAt:   b.ExpiresAt,
				NextRetryAt: b.NextRetryAt,
			})
		}
	} else {
		slog.Warn("parking: ListBridgeToCollaborator failed", "project_id", project.ID, "error", err)
	}

	// server_pending (owner -> collaborator via bridge)
	if serverPending, err := database.ListServerPending(project.ID); err == nil {
		for _, s := range serverPending {
			origin := fmt.Sprintf("user:%d", s.MemberID)
			if u, uerr := database.GetUserByID(s.MemberID); uerr == nil && u != nil {
				if u.VisibleName != "" {
					origin = u.VisibleName
				} else if u.Username != "" {
					origin = u.Username
				}
			}
			created := s.CreatedAt
			if t := parseParkingTime(s.CreatedAt); !t.IsZero() {
				created = t.UTC().Format(time.RFC3339)
			}
			expiresAt := s.ExpiresAt
			if t := parseParkingTime(s.ExpiresAt); !t.IsZero() {
				expiresAt = t.UTC().Format(time.RFC3339)
			}
			nextRetryAt := s.NextRetryAt
			if t := parseParkingTime(s.NextRetryAt); !t.IsZero() {
				nextRetryAt = t.UTC().Format(time.RFC3339)
			}
			entries = append(entries, ParkingEntry{
				ID:          fmt.Sprintf("server_pending:%d", s.ID),
				RawID:       s.ID,
				Source:      "server_pending",
				Direction:   "to_collaborator",
				Kind:        "change",
				State:       s.State,
				RawStatus:   s.RawStatus,
				ProjectID:   project.ID,
				ProjectName: project.Name,
				Origin:      origin,
				Attempts:    s.Attempts,
				CreatedAt:   created,
				ExpiresAt:   expiresAt,
				NextRetryAt: nextRetryAt,
			})
		}
	} else {
		slog.Warn("parking: ListServerPending failed", "project_id", project.ID, "error", err)
	}

	if pushes, err := database.ListOwnerPushEntries(project.ID); err == nil {
		for _, p := range pushes {
			// The marker names the recipient collaborator, not a remote project
			// row (the owner has none). Fall back to the numeric id if the user
			// disappeared, so the row is still intelligible.
			origin := fmt.Sprintf("user:%d", p.MemberID)
			if u, uerr := database.GetUserByID(p.MemberID); uerr == nil && u != nil {
				if u.VisibleName != "" {
					origin = u.VisibleName
				} else if u.Username != "" {
					origin = u.Username
				}
			}
			created := p.CreatedAt
			if t := parseParkingTime(p.CreatedAt); !t.IsZero() {
				created = t.UTC().Format(time.RFC3339)
			}
			entries = append(entries, ParkingEntry{
				ID:          fmt.Sprintf("owner_push:%d", p.ID),
				RawID:       p.ID,
				Source:      "owner_push",
				Direction:   "to_collaborator",
				Kind:        "change",
				State:       p.State,
				RawStatus:   p.RawStatus,
				ProjectID:   project.ID,
				ProjectName: project.Name,
				Origin:      origin,
				Attempts:    p.Attempts,
				CreatedAt:   created,
			})
		}
	} else {
		slog.Warn("parking: ListOwnerPushEntries failed", "project_id", project.ID, "error", err)
	}

	return entries
}

// parkingForRemoteProject is the collaborator-side projection: the same
// ParkingEntry shape, one direction to_collaborator, read from the same
// parking table via GetIncomingChanges.
func parkingForRemoteProject(database *db.Database, rp *db.RemoteProject) []ParkingEntry {
	incoming, err := database.ListIncomingChanges(int64(rp.ID))
	if err != nil {
		slog.Warn("parking: ListIncomingChanges failed", "remote_project_id", rp.ID, "error", err)
	}
	entries := make([]ParkingEntry, 0, len(incoming))
	for _, c := range incoming {
		entries = append(entries, ParkingEntry{
			ID:              fmt.Sprintf("incoming:%d", c.ID),
			RawID:           c.ID,
			Source:          "incoming_changes",
			Direction:       "to_collaborator",
			Kind:            c.Action,
			State:           parkingStateFromIncoming(c.Status),
			RawStatus:       c.Status,
			RemoteProjectID: int64(rp.ID),
			ProjectName:     rp.ProjectName,
			Path:            c.Path,
			Origin:          "owner",
			CreatedAt:       c.ReceivedAt.UTC().Format(time.RFC3339),
		})
	}
	// 23.14: include pending_inbox entries (collaborator's pushed changes that
	// are queued for retry when the owner is offline). These are stored with
	// project_id = rp.ProjectID on the collaborator's local DB.
	if inbox, err := database.GetInboxForProject(rp.ProjectID); err == nil {
		for _, e := range inbox {
			entries = append(entries, ParkingEntry{
				ID:              fmt.Sprintf("inbox:%d", e.ID),
				RawID:           e.ID,
				Source:          "pending_inbox",
				Direction:       "to_authority",
				Kind:            e.Kind,
				State:           parkingStateFromInbox(e.Status),
				RawStatus:       e.Status,
				ProjectID:       rp.ProjectID,
				RemoteProjectID: int64(rp.ID),
				ProjectName:     rp.ProjectName,
				Origin:          e.MemberDID,
				Attempts:        e.Attempts,
				CreatedAt:       e.CreatedAt,
			})
		}
	} else {
		slog.Warn("parking: GetInboxForProject failed", "remote_project_id", rp.ID, "error", err)
	}
	return entries
}

// parkingForCollaboratorPushPipeline returns the collaborator's push pipeline
// entries for a remote project: server_pending (local) and bridge_queues/to_authority
// (on bridge). These are matched by the remote project's ProjectID (for server_pending
// legacy_id) and the collaborator's user ID (for bridge_queues legacy_id).
func parkingForCollaboratorPushPipeline(database *db.Database, rp *db.RemoteProject, collaboratorUserID int64) []ParkingEntry {
	entries := make([]ParkingEntry, 0)

	// server_pending entries created by this collaborator for this remote project
	if serverPending, err := database.ListServerPending(rp.ProjectID); err == nil {
		for _, s := range serverPending {
			// Match by legacy_id = remote project ID
			if s.MemberID == int64(rp.ID) {
				created := s.CreatedAt
				if t := parseParkingTime(s.CreatedAt); !t.IsZero() {
					created = t.UTC().Format(time.RFC3339)
				}
				expiresAt := s.ExpiresAt
				if t := parseParkingTime(s.ExpiresAt); !t.IsZero() {
					expiresAt = t.UTC().Format(time.RFC3339)
				}
				nextRetryAt := s.NextRetryAt
				if t := parseParkingTime(s.NextRetryAt); !t.IsZero() {
					nextRetryAt = t.UTC().Format(time.RFC3339)
				}
				entries = append(entries, ParkingEntry{
					ID:              fmt.Sprintf("server_pending:%d", s.ID),
					RawID:           s.ID,
					Source:          "server_pending",
					Direction:       "to_authority",
					Kind:            "change",
					State:           s.State,
					RawStatus:       s.RawStatus,
					ProjectID:       rp.ProjectID,
					RemoteProjectID: int64(rp.ID),
					ProjectName:     rp.ProjectName,
					Origin:          "self",
					Attempts:        s.Attempts,
					CreatedAt:       created,
					ExpiresAt:       expiresAt,
					NextRetryAt:     nextRetryAt,
				})
			}
		}
	} else {
		slog.Warn("parking: ListServerPending failed", "project_id", rp.ProjectID, "error", err)
	}

	// bridge_queues/to_authority entries for this collaborator
	if bridge, err := database.ListBridgeQueueForProject(rp.ProjectID); err == nil {
		for _, q := range bridge {
			// EnqueueBridgePush stores the collaborator's user id in `recipient`
			// (TargetInstanceID) and the instance id in `origin` (SourceInstanceID).
			// Legacy rows stored it in `origin`; accept both shapes so hosted
			// pushes and older bridge rows both show in Pendientes.
			userKey := fmt.Sprintf("%d", collaboratorUserID)
			if q.Direction == "up" && (q.TargetInstanceID == userKey || q.SourceInstanceID == userKey) {
				expiresAt := q.ExpiresAt
				if t := parseParkingTime(q.ExpiresAt); !t.IsZero() {
					expiresAt = t.UTC().Format(time.RFC3339)
				}
				nextRetryAt := q.NextRetryAt
				if t := parseParkingTime(q.NextRetryAt); !t.IsZero() {
					nextRetryAt = t.UTC().Format(time.RFC3339)
				}
				entries = append(entries, ParkingEntry{
					ID:              fmt.Sprintf("bridge:%d", q.ID),
					RawID:           q.ID,
					Source:          "bridge_queues",
					Direction:       "to_authority",
					Kind:            "change",
					State:           parkingStateFromBridge(q.Status),
					RawStatus:       q.Status,
					ProjectID:       rp.ProjectID,
					RemoteProjectID: int64(rp.ID),
					ProjectName:     rp.ProjectName,
					Origin:          "self",
					Attempts:        q.Attempts,
					CreatedAt:       q.CreatedAt.UTC().Format(time.RFC3339),
					ExpiresAt:       expiresAt,
					NextRetryAt:     nextRetryAt,
				})
			}
		}
	} else {
		slog.Warn("parking: ListBridgeQueueForProject failed", "project_id", rp.ProjectID, "error", err)
	}

	return entries
}

// parkingStateFromIncoming maps collaborator-side incoming_changes raw statuses
// to the canonical parking projection. It mirrors db.incomingParkingState
// (kept in sync manually: db and server do not import each other).
// Source-specific mappers below are intentionally separate because each queue has
// different raw states/semantics; do not collapse them without a product decision.
func parkingStateFromIncoming(status string) string {
	switch status {
	case "pending", "downloading":
		return "delivered"
	case "accepted", "superseded":
		return "applied"
	case "rejected":
		return "rejected"
	default:
		return status
	}
}

func parkingStateFromPending(status string) string {
	switch status {
	case "pending":
		return "parked"
	case "applied", "accepted":
		return "applied"
	case "rejected":
		return "rejected"
	case "reverted":
		return "expired"
	default:
		return status
	}
}

func parkingStateFromInbox(status string) string {
	switch status {
	case "queued":
		return "parked"
	case "delivered":
		return "delivered"
	case "dead":
		return "rejected"
	case "expired":
		return "expired"
	default:
		return status
	}
}

func parkingStateFromBridge(status string) string {
	switch status {
	case "queued":
		return "parked"
	case "forwarded":
		return "delivered"
	case "acked":
		return "applied"
	case "failed":
		return "rejected"
	default:
		return status
	}
}

func parseParkingTime(value string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t
		}
	}
	return time.Time{}
}

// removeStagedBridgeShipment deletes the staged bytes of a cancelled
// bridge_queues row. The payload lists the paths exactly as staged by the
// force-push; safeRelPath keeps the cleanup inside the per-user staging tree.
// Cleanup is best effort: the cancel itself has already been authorized.
func (s *Server) removeStagedBridgeShipment(id, projectID, memberUserID int64, projectDir string) {
	var payload string
	if err := s.database.QueryRow(
		`SELECT COALESCE(payload,'') FROM parking WHERE id = ? AND source = 'bridge_queues'`, id,
	).Scan(&payload); err != nil {
		return
	}
	var queued struct {
		Paths []string `json:"paths"`
	}
	if err := json.Unmarshal([]byte(payload), &queued); err != nil {
		return
	}
	for _, rel := range queued.Paths {
		if !safeRelPath(rel) {
			continue
		}
		// stagedFile searches the data-root staging tree. Also cover the
		// project-local .espejosync/staging layout used when the storage root
		// itself is the data root, so a cancel never strands those bytes.
		candidates := []string{}
		if stagedPath, err := stagedFile(projectID, projectDir, s.config.Storage.RootPath, s.config.TempDir, memberUserID, rel, ""); err == nil {
			candidates = append(candidates, stagedPath)
		}
		candidates = append(candidates, filepath.Join(projectDir, ".espejosync", "staging",
			strconv.FormatInt(memberUserID, 10), filepath.FromSlash(rel)))
		for _, stagedPath := range candidates {
			if err := os.Remove(stagedPath); err != nil && !os.IsNotExist(err) {
				slog.Warn("parking cancel: failed to remove staged file", "path", rel, "error", err)
			}
		}
	}
}

// handleParkingCancel cancela una fila de parking (envío en tránsito): borra
// scoped por id+source (idempotente, 0 filas = 200) y, si era un envío
// owner_push, suelta los locks del proyecto para que la sincronización no se
// quede bloqueada (Pitfall 7).
//
// Autorización: el dueño del proyecto local puede cancelar sus filas; las filas
// globales (project_id = 0) exigen operador. Si varios proyectos vivos
// comparten el id local (SC3), solo el operador puede cancelar.
func (s *Server) handleParkingCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	userID := GetUserID(r)

	var req struct {
		ID     int64  `json:"id"`
		Source string `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}
	if req.ID <= 0 {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	// Allow-list de fuentes cancelables: solo reintentos de entrega. Las colas
	// de revisión (pending_changes, incoming_changes) no se cancelan por aquí.
	switch req.Source {
	case "pending_inbox", "bridge_queues", "owner_push", "server_pending":
	default:
		http.Error(w, `{"error":"source not cancellable"}`, http.StatusBadRequest)
		return
	}

	// Never cancel incoming/received packages (to_collaborator). Only the
	// sender-side queued shipments may be cancelled.
	if dir, ok, dirErr := s.database.GetParkingRowDirection(req.ID, req.Source); dirErr == nil && ok && dir == "to_collaborator" {
		http.Error(w, `{"error":"no se puede cancelar un envío entrante"}`, http.StatusBadRequest)
		return
	}

	projectID, legacyID, ok, err := s.database.GetParkingRowMeta(req.ID, req.Source)
	if err != nil {
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}
	if !ok {
		// Idempotente: la fila ya no existe, se considera cancelada.
		projectID = 0
		legacyID = 0
	}

	if projectID > 0 {
		// SC3: authorize against the row's own candidate set for this
		// integer. The parking row carries no gid (GetParkingRowMeta
		// projects only this DB's parking.project_id + legacy_id), so
		// every live project sharing the int is a candidate. Exactly one
		// candidate keeps today's authorization; several candidates
		// sharing the int cannot authorize a non-operator (fail-closed)
		// and delete/release nothing; the operator may still cancel.
		var localProject *db.Project
		if p, err := s.database.GetProjectByID(projectID); err == nil && p != nil {
			localProject = p
		}
		var remoteCandidates []*db.RemoteProject
		if all, err := s.database.ListRemoteProjects(); err == nil {
			for i := range all {
				if all[i].ProjectID == projectID && all[i].RevokedAt == nil {
					remoteCandidates = append(remoteCandidates, &all[i])
				}
			}
		}
		candidateCount := len(remoteCandidates)
		if localProject != nil {
			candidateCount++
		}
		if candidateCount == 0 {
			http.Error(w, `{"error":"project not found"}`, http.StatusNotFound)
			return
		}
		opID, opErr := s.database.GetOperatorUserID()
		isOperator := opErr == nil && opID != 0 && opID == userID
		if candidateCount > 1 {
			if !isOperator {
				http.Error(w, `{"error":"no se puede cancelar: hay varios proyectos con el mismo id local"}`, http.StatusForbidden)
				return
			}
		} else if localProject != nil {
			if localProject.OwnerID != userID {
				http.Error(w, `{"error":"only the owner can cancel this entry"}`, http.StatusForbidden)
				return
			}
		} else {
			// 23.14: the entry belongs to a collaborator's remote project
			// (when the collaborator cancels their own queued push). There
			// is no local project row in that case.
			rp := remoteCandidates[0]
			// WR-02/INV-16: a global project_id match is an IDOR. The remote
			// project's sync credential must belong to the authenticated caller;
			// otherwise any user able to name a hosted project id could cancel
			// another user's parked shipment.
			u, uErr := s.database.GetUserByID(userID)
			if uErr != nil || u == nil || strings.TrimSpace(rp.Username) == "" ||
				!strings.EqualFold(strings.TrimSpace(rp.Username), strings.TrimSpace(u.Username)) {
				http.Error(w, `{"error":"not your project"}`, http.StatusForbidden)
				return
			}
		}
	} else {
		// Fila global (project_id = 0): solo el operador puede cancelarla.
		opID, err := s.database.GetOperatorUserID()
		if err != nil || opID == 0 || opID != userID {
			http.Error(w, `{"error":"only the operator can cancel this entry"}`, http.StatusForbidden)
			return
		}
	}

	// A cancelled bridge shipment must not strand its staged bytes: these are
	// video files of tens of GB. Remove only the paths owned by this row.
	if req.Source == "bridge_queues" && projectID > 0 && legacyID > 0 {
		if project, err := s.database.GetProjectByID(projectID); err == nil && project != nil {
			s.removeStagedBridgeShipment(req.ID, projectID, legacyID, projectDirFor(project, s.config.Storage.RootPath))
		}
	}

	if err := s.database.DeleteParkingRow(req.ID, req.Source); err != nil {
		http.Error(w, `{"error":"failed to cancel"}`, http.StatusInternalServerError)
		return
	}

	// Al cancelar un envío owner_push se sueltan los locks que puso
	// handleRemoteProjectForceSync (Pitfall 7). Mejor esfuerzo: el cancel ya se
	// confirmó; solo se registra para diagnóstico.
	if req.Source == "owner_push" && projectID > 0 {
		// Cancelar el marcador debe cancelar también el envío real: sin esto
		// el force_push_intent seguiría drenándose en el próximo pull aunque
		// la UI ya no muestre nada.
		if legacyID > 0 {
			if dErr := s.database.DeleteForcePushIntent(projectID, legacyID); dErr != nil {
				slog.Warn("parking cancel: failed to delete force-push intent", "project_id", projectID, "user_id", legacyID, "error", dErr)
			}
		}
		// Al cancelar un envío owner_push se sueltan los locks que puso
		// handleRemoteProjectForceSync (Pitfall 7). Mejor esfuerzo: el cancel ya se
		// confirmó; solo se registra para diagnóstico.
		if lErr := s.database.SetRemoteProjectLock(projectID, false); lErr != nil {
			slog.Warn("parking cancel: failed to clear remote project lock", "project_id", projectID, "error", lErr)
		}
		if lErr := s.database.SetProjectLock(projectID, false); lErr != nil {
			slog.Warn("parking cancel: failed to clear project lock", "project_id", projectID, "error", lErr)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true})
}

// handleParkingAckFulfilled limpia las filas ya entregadas del panel
// «Pendientes» del servidor (23.19-10 Task 5). Sólo operador. Las filas
// `parked` no se tocan: siguen esperando entrega a su destinatario.
func (s *Server) handleParkingAckFulfilled(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}
	acked, err := s.database.AcknowledgeAllDeliveredParking()
	if err != nil {
		http.Error(w, `{"error":"no se pudieron limpiar las filas entregadas"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"acked": acked})
}

// handleParkingTTLEndpoint lee/escribe parking_ttl_days. Solo operador.
// GET devuelve {"parking_ttl_days": N}; POST {"days": N} valida 1-30 y persiste.
func (s *Server) handleParkingTTLEndpoint(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	opID, err := s.database.GetOperatorUserID()
	if err != nil || opID == 0 || opID != userID {
		http.Error(w, `{"error":"solo el operador"}`, http.StatusForbidden)
		return
	}

	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"parking_ttl_days": s.database.ParkingTTLDays(),
		})
	case http.MethodPost:
		var req struct {
			Days int `json:"days"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		if req.Days < 1 || req.Days > 30 {
			http.Error(w, `{"error":"days must be between 1 and 30"}`, http.StatusBadRequest)
			return
		}
		if err := s.database.SetParkingTTLDays(req.Days); err != nil {
			http.Error(w, `{"error":"failed to save ttl"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"parking_ttl_days": req.Days,
		})
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
