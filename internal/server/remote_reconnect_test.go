package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Regression for "sync impossible from B after the project was created via
// LAN": B's remote project must be retargeted to the Tailcat tunnel when the
// collaborator re-joins the same owner project through a tunnel invitation —
// one connection, updated transport, same local folder.
// 23.20 audit (supporting only): calls the handler directly with reqWithUser
// instead of registerRoutes, so it can hide a 404/401.
func TestRemoteProjectsPOST_RetargetsExistingConnection(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	user, err := d.CreateUser("buser", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{database: d}

	localDir := filepath.Join(t.TempDir(), "bproj")
	// 22.11-05 (D-10): the join save path is fail-closed — the folder must
	// exist before the POST, like the picker guarantees in production.
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	type rpBody struct {
		ServerURL   string `json:"server_url"`
		ProjectID   int64  `json:"project_id"`
		ProjectName string `json:"project_name"`
		FolderPath  string `json:"folder_path"`
		Access      string `json:"access"`
		Username    string `json:"username"`
		Password    string `json:"password"`
		LocalPath   string `json:"local_path"`
		TailcatAddr string `json:"tailcat_addr"`
		TailcatPort int    `json:"tailcat_port"`
	}

	// 1. B joins over LAN; the chosen local folder is recorded.
	lanBody, _ := json.Marshal(rpBody{
		ServerURL:   "http://192.168.1.34:9091",
		ProjectID:   2,
		ProjectName: "venus",
		FolderPath:  "/",
		Access:      "rw",
		Username:    "collab_lan",
		Password:    "p1",
		LocalPath:   localDir,
	})
	rec := httptest.NewRecorder()
	s.handleRemoteProjects(rec, reqWithUser("POST", "/api/remote-projects", string(lanBody), user.ID, "application/json"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("LAN join: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. B re-joins the same project through the Tailcat tunnel, WITHOUT a
	// local_path on purpose: the existing row must be retargeted in place
	// and the previously chosen folder preserved.
	tcBody, _ := json.Marshal(rpBody{
		ServerURL:   "https://venus-owner.tailcat",
		ProjectID:   2,
		ProjectName: "venus",
		FolderPath:  "/",
		Access:      "rw",
		Username:    "collab_tc",
		Password:    "p2",
		TailcatAddr: "tc://venus-owner",
		TailcatPort: 9091,
	})
	rec2 := httptest.NewRecorder()
	s.handleRemoteProjects(rec2, reqWithUser("POST", "/api/remote-projects", string(tcBody), user.ID, "application/json"))
	if rec2.Code != http.StatusCreated {
		t.Fatalf("Tailcat join: expected 201, got %d: %s", rec2.Code, rec2.Body.String())
	}

	projs, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projs) != 1 {
		t.Fatalf("expected the LAN row to be retargeted (1 row), got %d", len(projs))
	}
	rp := projs[0]
	if rp.ServerURL != "https://venus-owner.tailcat" {
		t.Errorf("server_url = %q, want tunnel URL", rp.ServerURL)
	}
	if rp.TailcatAddr != "tc://venus-owner" {
		t.Errorf("tailcat_addr = %q, want tc://venus-owner", rp.TailcatAddr)
	}
	if rp.TailcatPort != 9091 {
		t.Errorf("tailcat_port = %d, want 9091", rp.TailcatPort)
	}
	if rp.Username != "collab_tc" {
		t.Errorf("username = %q, want refreshed credentials", rp.Username)
	}
	abs, _ := filepath.Abs(localDir)
	// 22.11-05 (D-10): the handler stores the canonicalized path
	// (ResolvePath expands 8.3 short names), so compare canonical.
	wantLocal, _ := filepath.EvalSymlinks(abs)
	if rp.LocalPath != wantLocal {
		t.Errorf("local_path = %q, want %q preserved", rp.LocalPath, wantLocal)
	}

	// 3. A DIFFERENT project from the same transport must still be its own
	// row (no cross-project merging).
	otherBody, _ := json.Marshal(rpBody{
		ServerURL:   "https://venus-owner.tailcat",
		ProjectID:   7,
		ProjectName: "neptune",
		FolderPath:  "/docs",
		Access:      "ro",
		Username:    "other_user",
		Password:    "p3",
		TailcatAddr: "tc://venus-owner",
		TailcatPort: 9091,
	})
	rec3 := httptest.NewRecorder()
	s.handleRemoteProjects(rec3, reqWithUser("POST", "/api/remote-projects", string(otherBody), user.ID, "application/json"))
	if rec3.Code != http.StatusCreated {
		t.Fatalf("other project join: expected 201, got %d: %s", rec3.Code, rec3.Body.String())
	}
	projs3, err := d.ListRemoteProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(projs3) != 2 {
		t.Fatalf("expected 2 remote projects (retargeted + new), got %d", len(projs3))
	}
}
