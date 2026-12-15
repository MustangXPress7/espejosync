package server

// 24.15-11 (S1/S3, debug Z5 + servidofeo shape): on a server-mode custodian
// whose DB has NO projects row for project 1 (orphan remote_projects row
// id=1/project_id=1 "proyeserverrr" with local_path, operator_user_id=1),
// a served pull must not leave a readable transfer report behind: right
// after POST /api/sync/pull is served, pull/status?id=1 must read inactive
// instead of the static bytes==total phantom that lived until the 5-minute
// TTL. The same fixture pins the seed chain inputs: /api/projects is []
// (empty table) while /api/remote-projects (gate/operator) returns row 1.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPullServedReportClearedOrphanCustodianShape(t *testing.T) {
	srv := bootReadinessServer(t)
	d := srv.database
	mux := http.NewServeMux()
	if err := srv.registerRoutes(mux); err != nil {
		t.Fatal(err)
	}
	cookieVal, err := srv.gate.gateSessionCookie()
	if err != nil {
		t.Fatal(err)
	}
	gateGet := func(path string) (int, []byte) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: gateCookieName, Value: cookieVal})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}

	operator, err := d.CreateUser("operator", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateUser("hosted_1", "pass", "user", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(operator.ID, 10)); err != nil {
		t.Fatal(err)
	}

	tree := t.TempDir()
	content := []byte("pull-served-bytes")
	if err := os.WriteFile(filepath.Join(tree, "clip.mov"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://192.168.1.40:9595", "proyeserverrr", 1, "/", "rw", "hosted_1", "pass", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := d.GetRemoteProjectByProjectID(1)
	if err != nil || rp == nil {
		t.Fatalf("orphan remote fixture: rp=%v err=%v", rp, err)
	}
	if rp.ID != 1 {
		t.Fatalf("fixture rp id=%d, want 1 (servidofeo shape)", rp.ID)
	}
	if err := d.UpdateRemoteProjectLocalPath(1, tree); err != nil {
		t.Fatal(err)
	}
	// servidofeo orphan shape: project_members row 1 exists (operator rw)
	// even though the projects row 1 does not — that membership is what
	// authorizes the hosted pull (memberFor reads project_members only).
	if err := d.AddProjectMember(1, operator.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting(hostedSyncUserKey(1), "hosted_1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting(hostedSyncPassKey(1), "pass"); err != nil {
		t.Fatal(err)
	}
	if got, gerr := d.GetProjectByID(1); gerr == nil && got != nil {
		t.Fatalf("fixture must have NO projects row 1, got %+v", got)
	}

	// Seed inputs on the custodian UI (gate cookie = operator identity).
	code, body := gateGet("/api/projects")
	if code != http.StatusOK {
		t.Fatalf("/api/projects: got %d (%s)", code, body)
	}
	var localProjects []map[string]interface{}
	if err := json.Unmarshal(body, &localProjects); err != nil || len(localProjects) != 0 {
		t.Fatalf("/api/projects = %s, want [] (empty projects table)", body)
	}
	code, body = gateGet("/api/remote-projects")
	if code != http.StatusOK {
		t.Fatalf("/api/remote-projects: got %d (%s)", code, body)
	}
	var remotes []map[string]interface{}
	if err := json.Unmarshal(body, &remotes); err != nil {
		t.Fatalf("/api/remote-projects bad JSON: %v (%s)", err, body)
	}
	seeded := false
	for _, row := range remotes {
		if fmt.Sprint(row["id"]) == "1" && row["project_name"] == "proyeserverrr" {
			seeded = true
		}
	}
	if !seeded {
		t.Fatalf("/api/remote-projects = %s, want row id=1 proyeserverrr for operator seed", body)
	}

	// Pull served as operator (Basic Auth through the real mux).
	pullReq := httptest.NewRequest("POST", "/api/sync/pull", strings.NewReader(`{"project_id":1,"since":""}`))
	pullReq.Header.Set("Content-Type", "application/json")
	pullReq.SetBasicAuth("operator", "pass")
	pullRec := httptest.NewRecorder()
	mux.ServeHTTP(pullRec, pullReq)
	if pullRec.Code != http.StatusOK {
		t.Fatalf("pull served: got %d (%s)", pullRec.Code, pullRec.Body.String())
	}
	var pulled struct {
		ProjectName string `json:"project_name"`
		Ops         []struct {
			Type string `json:"type"`
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"ops"`
	}
	if err := json.Unmarshal(pullRec.Body.Bytes(), &pulled); err != nil {
		t.Fatalf("pull response bad JSON: %v", err)
	}
	served := false
	for _, op := range pulled.Ops {
		if op.Type == "upload" && op.Path == "clip.mov" && op.Size == int64(len(content)) {
			served = true
		}
	}
	if !served {
		t.Fatalf("pull did not serve clip.mov upload op (pullBytes would be 0): %+v", pulled.Ops)
	}

	// Immediately after serving, the seeded poll id must read inactive.
	code, body = gateGet("/api/remote-projects/pull/status?id=1")
	if code != http.StatusOK {
		t.Fatalf("pull/status: got %d (%s)", code, body)
	}
	var st receiverStatus
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatalf("pull/status bad JSON: %v (%s)", err, body)
	}
	if st.Active {
		t.Fatalf("pull/status active right after served pull (%+v): final pull report must be cleared on delivery, not readable until TTL", st)
	}

	// The serve-side report is named push from this node's side; it must be
	// cleared on delivery too, not readable until TTL on push/status.
	code, body = gateGet("/api/remote-projects/push/status?id=1")
	if code != http.StatusOK {
		t.Fatalf("push/status: got %d (%s)", code, body)
	}
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatalf("push/status bad JSON: %v (%s)", err, body)
	}
	if st.Active {
		t.Fatalf("push/status active right after served pull (%+v): serve report must be cleared on delivery, not readable until TTL", st)
	}
}
