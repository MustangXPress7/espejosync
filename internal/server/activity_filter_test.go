package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"espejosync/internal/db"
)

// activityFilterResp mirrors the /api/activity response shape.
type activityFilterResp struct {
	Activities []db.Activity `json:"activities"`
	Unread     int           `json:"unread"`
}

// newActivityFilterFixture builds a DB + ActivityHandler with two users
// (owner and collaborator) so the collaborator filter can be exercised.
func newActivityFilterFixture(t *testing.T) (*db.Database, *ActivityHandler, int64, int64) {
	t.Helper()
	d := newTestDB(t)
	t.Cleanup(func() { d.Close() })
	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	return d, &ActivityHandler{Database: d}, owner.ID, collab.ID
}

// seedActivityFilterRows writes activity rows for both users across two
// project paths.
func seedActivityFilterRows(t *testing.T, d *db.Database, ownerID, collabID int64) {
	t.Helper()
	rows := []struct {
		userID int64
		action string
		path   string
		detail string
	}{
		{ownerID, "upload", "Project A", "subir archivo"},
		{ownerID, "sync_push", "Project A", "push de cambios"},
		{ownerID, "join", "Project B", "miembro agregado"},
		{collabID, "upload", "Project A", "subir archivo"},
		{collabID, "join", "Project A", "miembro agregado"},
		{collabID, "upload", "Project C", "subir archivo"},
	}
	if err := d.WithTx(func(tx *sql.Tx) error {
		for _, r := range rows {
			if err := d.LogActivity(r.userID, r.action, r.path, r.detail, tx); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// fetchActivityFilter calls the activity handler directly with the given
// query string and returns the decoded response.
func fetchActivityFilter(t *testing.T, h *ActivityHandler, userID int64, query string) activityFilterResp {
	t.Helper()
	req := reqWithUser("GET", "/api/activity"+query, "", userID, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/activity%s failed: %d %s", query, rec.Code, rec.Body.String())
	}
	var resp activityFilterResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid activity JSON: %v (%s)", err, rec.Body.String())
	}
	return resp
}

func actionsOf(acts []db.Activity) []string {
	out := make([]string, 0, len(acts))
	for _, a := range acts {
		out = append(out, a.Action)
	}
	return out
}

// TestActivityFilterUserIDOnly filters by collaborator user_id alone.
func TestActivityFilterUserIDOnly(t *testing.T) {
	d, h, ownerID, collabID := newActivityFilterFixture(t)
	seedActivityFilterRows(t, d, ownerID, collabID)

	resp := fetchActivityFilter(t, h, ownerID, fmt.Sprintf("?user_id=%d", collabID))
	got := actionsOf(resp.Activities)
	if len(got) != 3 {
		t.Fatalf("user_id filter: got %d rows, want 3 (%v)", len(got), got)
	}
	for _, a := range resp.Activities {
		if a.UserID != collabID {
			t.Errorf("row returned for user_id=%d but has user_id=%d (path=%s)", collabID, a.UserID, a.Path)
		}
	}
}

// TestActivityFilterPathOnly filters by project path alone (any user).
func TestActivityFilterPathOnly(t *testing.T) {
	d, h, ownerID, collabID := newActivityFilterFixture(t)
	seedActivityFilterRows(t, d, ownerID, collabID)

	resp := fetchActivityFilter(t, h, ownerID, "?path="+url.QueryEscape("Project A"))
	got := actionsOf(resp.Activities)
	if len(got) != 4 {
		t.Fatalf("path filter: got %d rows, want 4 (%v)", len(got), got)
	}
	for _, a := range resp.Activities {
		if a.Path != "Project A" {
			t.Errorf("row returned for path=Project A but has path=%s", a.Path)
		}
	}
}

// TestActivityFilterCombined filters by user_id + path together.
func TestActivityFilterCombined(t *testing.T) {
	d, h, ownerID, collabID := newActivityFilterFixture(t)
	seedActivityFilterRows(t, d, ownerID, collabID)

	resp := fetchActivityFilter(t, h, ownerID, fmt.Sprintf("?user_id=%d&path=%s", collabID, url.QueryEscape("Project A")))
	got := actionsOf(resp.Activities)
	if len(got) != 2 {
		t.Fatalf("combined filter: got %d rows, want 2 (%v)", len(got), got)
	}
	for _, a := range resp.Activities {
		if a.UserID != collabID || a.Path != "Project A" {
			t.Errorf("combined filter row mismatch: user_id=%d path=%s", a.UserID, a.Path)
		}
	}
}

// TestActivityFilterActionAndUserID verifies the action/type filter coexists
// with the user_id filter.
func TestActivityFilterActionAndUserID(t *testing.T) {
	d, h, ownerID, collabID := newActivityFilterFixture(t)
	seedActivityFilterRows(t, d, ownerID, collabID)

	resp := fetchActivityFilter(t, h, ownerID, fmt.Sprintf("?type=invitation&user_id=%d", collabID))
	got := actionsOf(resp.Activities)
	if len(got) != 1 || got[0] != "join" {
		t.Fatalf("action+user_id filter: got %v, want [join]", got)
	}
}

// TestActivityFilterLimitOffset verifies limit/offset still bind with a filter.
func TestActivityFilterLimitOffset(t *testing.T) {
	d, h, _, collabID := newActivityFilterFixture(t)
	seedActivityFilterRows(t, d, 0, collabID)

	first := fetchActivityFilter(t, h, 0, fmt.Sprintf("?user_id=%d&limit=1", collabID))
	if len(first.Activities) != 1 {
		t.Fatalf("limit=1: got %d rows, want 1", len(first.Activities))
	}
	second := fetchActivityFilter(t, h, 0, fmt.Sprintf("?user_id=%d&limit=1&offset=1", collabID))
	if len(second.Activities) != 1 {
		t.Fatalf("limit=1 offset=1: got %d rows, want 1", len(second.Activities))
	}
	if first.Activities[0].ID == second.Activities[0].ID {
		t.Error("limit/offset pagination returned the same row twice")
	}
}

// TestActivityFilterNoMatch returns no rows when the filter matches nothing.
func TestActivityFilterNoMatch(t *testing.T) {
	d, h, ownerID, _ := newActivityFilterFixture(t)
	seedActivityFilterRows(t, d, ownerID, 0)

	resp := fetchActivityFilter(t, h, ownerID, "?user_id=999999")
	if len(resp.Activities) != 0 {
		t.Fatalf("no-match filter: got %d rows, want 0", len(resp.Activities))
	}
	resp = fetchActivityFilter(t, h, ownerID, "?path="+url.QueryEscape("NoSuchProject"))
	if len(resp.Activities) != 0 {
		t.Fatalf("no-match path filter: got %d rows, want 0", len(resp.Activities))
	}
}

// TestActivityFilterUnchangedWhenNoParams verifies existing callers see
// identical results when neither user_id nor path is supplied.
func TestActivityFilterUnchangedWhenNoParams(t *testing.T) {
	d, h, ownerID, collabID := newActivityFilterFixture(t)
	seedActivityFilterRows(t, d, ownerID, collabID)

	resp := fetchActivityFilter(t, h, ownerID, "")
	if len(resp.Activities) != 6 {
		t.Fatalf("no params: got %d rows, want 6", len(resp.Activities))
	}
}
