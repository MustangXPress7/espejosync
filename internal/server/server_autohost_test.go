package server

// 23.10 â€” a server hosts a project from a user it already accepted, without
// asking the operator to accept the share. The owner (A) mints a join token,
// pushes the project share to the server (B), and B auto-accepts it: the share
// stops being pending and a remote_project row lands in B's data folder.
//
// The trust gate is the accepted connection: an unknown DID still lands as a
// pending request (asserted first), so a stranger cannot fill the server disk.

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/crypto"
	"espejosync/internal/db"
)

func TestServerAutoHostsProjectFromAcceptedUser(t *testing.T) {
	// --- Owner A: the user who accepted the server connection --------------
	aDB, err := db.New(filepath.Join(t.TempDir(), "owner.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer aDB.Close()
	aUser, err := aDB.CreateUser("alice", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := aDB.UpdateDisplayName(aUser.ID, "Alicia"); err != nil {
		t.Fatal(err)
	}
	if err := aDB.SetSetting("operator_user_id", strconv.FormatInt(aUser.ID, 10)); err != nil {
		t.Fatal(err)
	}
	aIdent, err := NewIdentityHandler(aDB).GetOrCreateIdentity()
	if err != nil || aIdent == nil {
		t.Fatalf("A identity: %v", err)
	}
	projectDir := t.TempDir()
	project, err := aDB.CreateProject("auto", "", projectDir, aUser.ID)
	if err != nil {
		t.Fatal(err)
	}

	const joinSecret = "autohostsecret"
	aMux := http.NewServeMux()
	aMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: aDB, JoinSecret: []byte(joinSecret)})
	aSrv := httptest.NewServer(aMux)
	defer aSrv.Close()

	token, err := GenerateJoinToken([]byte(joinSecret), aSrv.URL, project.Name, project.ID, "/", "rw", time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}

	// --- Server B ---------------------------------------------------------
	bDB, err := db.New(filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer bDB.Close()
	bUser, err := bDB.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	for k, v := range map[string]string{
		"server_mode":      "1",
		"operator_user_id": strconv.FormatInt(bUser.ID, 10),
		"server_data_dir":  dataDir,
		"lan_invite_host":  "127.0.0.1",
	} {
		if err := bDB.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	bHandler := newTestNetworkHandler(t, bDB)
	bMux := http.NewServeMux()
	bMux.Handle("/api/network/share-incoming", http.HandlerFunc(bHandler.handleShareIncoming))
	bMux.Handle("/api/network/shares/accept", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHandler.handleAcceptShare(w, withUserID(r, bUser.ID))
	}))
	bMux.Handle("/api/network/shares", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHandler.handleListShares(w, withUserID(r, bUser.ID))
	}))
	bSrv := httptest.NewServer(bMux)
	defer bSrv.Close()
	bURL, _ := url.Parse(bSrv.URL)
	bPort, _ := strconv.Atoi(bURL.Port())
	bHandler.port = bPort

	// 24.3-02: share-incoming requires a canonical payload signed with the
	// authority's Ed25519 key; to_did targets B; ts+nonce are fresh per POST.
	bIdent, berr := NewIdentityHandler(bDB).GetOrCreateIdentity()
	if berr != nil || bIdent == nil {
		t.Fatalf("B identity: %v", berr)
	}
	shareBody := func() []byte {
		// D-0.2.0: the accepted connection is the authority to host. The
		// sender declares an unknown URL; the server must still auto-host,
		// using the address it already has on file for this DID.
		// signedShareBody sets FromDID=aIdent.UserID, TS and a fresh nonce.
		return signedShareBody(t, aIdent, crypto.SignedPayload{
			ToDID:       bIdent.UserID,
			Token:       token,
			ServerURL:   "http://unknown.example:1234",
			ProjectID:   project.ID,
			ProjectName: project.Name,
			FolderPath:  "/",
			Access:      "rw",
			ExpiresAt:   time.Now().Add(time.Hour).Format(time.RFC3339),
			FromName:    "Alicia",
			TcAddr:      "",
			TcPort:      0,
		})
	}
	postShare := func() int {
		resp, perr := http.Post(bSrv.URL+"/api/network/share-incoming", "application/json", bytes.NewReader(shareBody()))
		if perr != nil {
			t.Fatal(perr)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// 1. Unknown sender (no verified contact yet): the share stays pending and
	// nothing is written to the data folder.
	if code := postShare(); code != http.StatusOK {
		t.Fatalf("share-incoming (unknown): status = %d, want 200", code)
	}
	time.Sleep(1500 * time.Millisecond)
	if rows, _ := bDB.ListRemoteProjects(); len(rows) != 0 {
		t.Fatalf("unknown sender must not be auto-hosted; remote_projects = %d", len(rows))
	}

	// 2. The server accepts the owner: from now on its project shares are
	// hosted automatically.
	if _, err := bDB.UpsertContactByDID(bUser.ID, aIdent.UserID, "Alicia", "", aSrv.URL); err != nil {
		t.Fatal(err)
	}
	if err := bDB.MarkContactVerified(bUser.ID, aIdent.UserID); err != nil {
		t.Fatal(err)
	}
	if code := postShare(); code != http.StatusOK {
		t.Fatalf("share-incoming (accepted user): status = %d, want 200", code)
	}

	deadline := time.Now().Add(20 * time.Second)
	var hosted []db.RemoteProject
	var acceptedShare *db.IncomingShare
	for time.Now().Before(deadline) {
		hosted, err = bDB.ListRemoteProjects()
		if err != nil {
			t.Fatal(err)
		}
		shares, lerr := bDB.ListIncomingShares()
		if lerr != nil {
			t.Fatal(lerr)
		}
		acceptedShare = nil
		for i := range shares {
			if shares[i].ProjectID == project.ID && shares[i].Status == "accepted" {
				acceptedShare = &shares[i]
			}
		}
		if len(hosted) > 0 && hosted[0].LocalPath != "" && acceptedShare != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(hosted) == 0 {
		t.Fatal("server did not auto-host the accepted user's project")
	}
	if hosted[0].ProjectName != project.Name {
		t.Errorf("hosted project name = %q, want %q", hosted[0].ProjectName, project.Name)
	}
	if hosted[0].LocalPath == "" {
		t.Errorf("hosted project has no local path (data folder)")
	}
	if acceptedShare == nil {
		t.Errorf("no accepted project share: the accepted user's push stayed pending")
	}
	// The unknown sender's share (the first one) is still pending for the
	// operator, exactly as the trust gate intends.
	shares, err := bDB.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	pendingUnknown := 0
	for _, s := range shares {
		if s.ProjectID == project.ID && s.Status == "pending" {
			pendingUnknown++
		}
	}
	if pendingUnknown != 1 {
		t.Errorf("pending project shares from unknown senders = %d, want 1", pendingUnknown)
	}
	// Let the internal accept goroutine finish its tail before the deferred
	// DB close (otherwise it logs "database is closed").
	time.Sleep(500 * time.Millisecond)
}

// TestAutohost ... alias matching the plan verify pattern.
func TestAutohostFromAcceptedUser(t *testing.T) {
	TestServerAutoHostsProjectFromAcceptedUser(t)
}
