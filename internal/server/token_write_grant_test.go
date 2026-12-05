package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"testing"

	"espejosync/internal/sync"
)

// B+C product decision: the authority-signed token is a single-project WRITE
// grant. A bearer-only collaborator can submit a change; the change stays
// parked (INV-01/04) and the invitee is registered as a real project member
// with the granted scope even if the authority was offline at redemption (B).
// Every request goes through the real registerRoutes mux + auth chain.
func tokenPushRequest(t *testing.T, rig *readTokenRig, projectID int64, path, content string) (int, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("project_id", strconv.FormatInt(projectID, 10))
	_ = mw.WriteField("instance_id", "inst-token")
	_ = mw.WriteField("instance_name", "Colaborador por token")
	ops, _ := json.Marshal([]sync.Op{{Type: "upload", Path: path, Size: int64(len(content))}})
	_ = mw.WriteField("ops", string(ops))
	manifest := sync.Manifest{path: {Hash: "tokenhash", Size: int64(len(content)), MTime: 1}}
	_ = mw.WriteField("manifest", manifest.Marshal())
	part, err := mw.CreateFormFile(path, path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	_ = mw.Close()

	req, err := http.NewRequest(http.MethodPost, rig.ts.URL+"/api/sync/push", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+rig.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func TestTokenIsWriteGrantAndRegistersInvitee(t *testing.T) {
	rig := bootReadTokenRig(t)

	status, body := tokenPushRequest(t, rig, rig.projectID, "token-change.txt", "hola!")
	if status != http.StatusOK {
		t.Fatalf("token push = %d: %s", status, body)
	}

	// The change exists, attributed to a real local user — not user 0, which
	// the activity JOIN would hide.
	pending, err := rig.srv.database.GetPendingChanges(rig.projectID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, change := range pending {
		if change.TargetPath == "token-change.txt" && change.UserID != 0 {
			found = true
			// The actor must be a registered member with the granted rw scope.
			var members int
			if err := rig.srv.database.QueryRow(
				`SELECT COUNT(*) FROM project_members WHERE project_id = ? AND user_id = ? AND access = 'rw'`,
				rig.projectID, change.UserID,
			).Scan(&members); err != nil {
				t.Fatal(err)
			}
			if members != 1 {
				t.Fatalf("token actor %d is not a registered rw member", change.UserID)
			}
		}
	}
	if !found {
		t.Fatalf("token push did not park an attributed change: %+v", pending)
	}
}

func TestTokenCannotPushAnotherProject(t *testing.T) {
	rig := bootReadTokenRig(t)
	status, body := tokenPushRequest(t, rig, rig.otherID, "escape.txt", "no")
	if status != http.StatusForbidden {
		t.Fatalf("cross-project token push = %d: %s, want 403", status, body)
	}
}
