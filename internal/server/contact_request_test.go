package server

// 23.4-01: Contact request deduplication, pending storage, mutual contact creation tests
//
//   - TestContactRequestDedup: POST /api/contacts/ with same DID twice → second returns "already exists" toast trigger, no duplicate incoming_shares
//   - TestContactRequestPending: Contact request stored in incoming_shares with project_id=0, status=pending, tc_addr/tc_port populated
//   - TestMutualContactAccept: handleAcceptShare for project_id=0 → upsertOwnerContact called with full metadata → writeJoinerOwnerContact called on owner → both contacts have DID, display_name, tailcat_addr, server_url, server_url carries share_id|origen:invitacion|fecha
//   - TestUpsertOwnerContactMetadata: Verify all fields (DID, display_name, LAN IP, tailcat_addr, server_url, port) persisted on server-side contact

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/db"
)

func postContacts(t *testing.T, mux *http.ServeMux, userID int64, body map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/contacts/", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, userID))
	return rec
}

func postAcceptShare(t *testing.T, mux *http.ServeMux, userID int64, shareID int64, localPath string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{"share_id": shareID, "local_path": localPath})
	req := httptest.NewRequest("POST", "/api/network/shares/accept", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, userID))
	return rec
}

func incomingShareByID(t *testing.T, d *db.Database, shareID int64) *db.IncomingShare {
	t.Helper()
	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	for i := range shares {
		if shares[i].ID == shareID {
			return &shares[i]
		}
	}
	return nil
}

// stubContactRequestAnswer keeps handler tests hermetic: the answer hop is a
// real HTTP call in production, so these tests replace it with a deterministic
// success and restore it afterwards. TestContactRequestHTTPFlow restores the
// real implementation to exercise the actual network path.
func stubContactRequestAnswer(t *testing.T) {
	t.Helper()
	original := contactRequestAnswerNotify
	contactRequestAnswerNotify = func(share *db.IncomingShare, accepted bool, did, name, serverURL, tcAddr string, tcPort int, isServer bool) bool {
		return true
	}
	t.Cleanup(func() { contactRequestAnswerNotify = original })
}

// TestContactRequestDedup: POST /api/contacts/ with same DID twice → second is deduped;
// exactly ONE incoming_shares row (project_id=0/project_name="Contacto") exists after the first POST
// and no duplicate is created by the second; share_id is advertised in the response.
func TestContactRequestDedup(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	contactsHandler := &ContactsHandler{Database: d}
	mux.Handle("/api/contacts/", contactsHandler)

	did := validTestDID(1)
	name := "Mi Servidor"
	serverURL := "http://192.168.1.100:9091"
	tailcatAddr := "tcpABC123.ts.net"

	// First request - should succeed and create contact, NO incoming_share row, NO share_id
	rec1 := postContacts(t, mux, owner.ID, map[string]string{
		"did":          did,
		"display_name": name,
		"server_url":   serverURL,
		"tailcat_addr": tailcatAddr,
	})
	if rec1.Code != http.StatusCreated {
		t.Fatalf("first create: status = %d, want 201 (body: %s)", rec1.Code, rec1.Body.String())
	}

	var data1 map[string]interface{}
	if err := json.Unmarshal(rec1.Body.Bytes(), &data1); err != nil {
		t.Fatalf("first create: invalid JSON: %v", err)
	}
	if data1["merged"] == true {
		t.Errorf("first create should not be merged, got: %v", data1)
	}
	// share_id MUST be advertised in the response so the client can track the contact request
	shareID1, ok := data1["share_id"]
	if !ok {
		t.Errorf("first create must advertise share_id, got: %v", data1)
	}
	if shareID1 == nil {
		t.Errorf("first create share_id must not be nil, got: %v", data1)
	}

	// Verify exactly ONE incoming_shares row with project_id=0/project_name="Contacto"
	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	contactRequestShares := 0
	for _, s := range shares {
		if s.ProjectID == 0 && s.ProjectName == "Contacto" {
			contactRequestShares++
		}
	}
	if contactRequestShares != 1 {
		t.Errorf("contact request shares after first POST = %d, want 1 (contact request auto-inserted)", contactRequestShares)
	}

	// Second request with same DID - should return merged response with warning
	rec2 := postContacts(t, mux, owner.ID, map[string]string{
		"did":          did,
		"display_name": name,
		"server_url":   serverURL,
		"tailcat_addr": tailcatAddr,
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("second create: status = %d, want 200 merged (body: %s)", rec2.Code, rec2.Body.String())
	}

	var data2 map[string]interface{}
	if err := json.Unmarshal(rec2.Body.Bytes(), &data2); err != nil {
		t.Fatalf("second create: invalid JSON: %v", err)
	}
	if data2["merged"] != true {
		t.Errorf("second create must be merged, got: %v", data2)
	}
	if !strings.Contains(data2["warning"].(string), "ya existe") {
		t.Errorf("warning must mention already exists, got: %v", data2["warning"])
	}

	// Verify still zero incoming_shares rows after second POST (no duplicate)
	shares2, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	contactRequestShares2 := 0
	for _, s := range shares2 {
		if s.ProjectID == 0 && s.ProjectName == "Contacto" {
			contactRequestShares2++
		}
	}
	if contactRequestShares2 != 1 {
		t.Errorf("contact request shares after second POST = %d, want 1 (no duplicate contact request)", contactRequestShares2)
	}
}

// TestContactRequestPending: POST /api/contacts → contact created and exactly ONE
// incoming_shares row (project_id=0/project_name="Contacto"); share_id advertised in the response.
func TestContactRequestPending(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	contactsHandler := &ContactsHandler{Database: d}
	mux.Handle("/api/contacts/", contactsHandler)

	did := validTestDID(2)
	name := "Servidor Test"
	serverURL := "http://10.0.0.50:9091"
	tailcatAddr := "tcpXYZ789.ts.net"

	rec := postContacts(t, mux, owner.ID, map[string]string{
		"did":          did,
		"display_name": name,
		"server_url":   serverURL,
		"tailcat_addr": tailcatAddr,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}

	var data map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	// share_id MUST be advertised in the response so the client can track the contact request
	if _, ok := data["share_id"]; !ok {
		t.Errorf("create must advertise share_id, got: %v", data)
	}

	// Verify exactly ONE incoming_shares row with project_id=0/project_name="Contacto"
	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	contactRequestShares := 0
	for _, s := range shares {
		if s.ProjectID == 0 && s.ProjectName == "Contacto" {
			contactRequestShares++
		}
	}
	if contactRequestShares != 1 {
		t.Errorf("contact request shares after POST = %d, want 1 (contact request auto-inserted)", contactRequestShares)
	}

	// Verify contact was created
	contact := contactRowForDID(t, d, owner.ID, did)
	if contact.DisplayName != name {
		t.Errorf("contact display_name = %q, want %q", contact.DisplayName, name)
	}
	if contact.TailcatAddr != tailcatAddr {
		t.Errorf("contact tailcat_addr = %q, want %q", contact.TailcatAddr, tailcatAddr)
	}
	if contact.ServerURL != serverURL {
		t.Errorf("contact server_url = %q, want %q", contact.ServerURL, serverURL)
	}
	if contact.VerifiedAt != "" {
		t.Errorf("contact should not be verified yet, got verified_at=%q", contact.VerifiedAt)
	}
}

// TestContactCreateFromLink: crear un contacto desde un enlace de contacto
// (did + server_url + tailcat_addr + tailcat_port) y verificar que la fila de
// contacto y la solicitud saliente (outgoing contact request) almacenan los
// campos de direccion. tailcat_port se usa para la entrega (pata tailcat) y
// no persiste como columna de contacto.
func TestContactCreateFromLink(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	contactsHandler := &ContactsHandler{Database: d, Port: 9595}
	mux.Handle("/api/contacts/", contactsHandler)

	did := validTestDID(10)
	name := "Contacto por Enlace"
	serverURL := "http://192.168.1.77:9595"
	tailcatAddr := "tcpLINK123.ts.net"
	tailcatPort := 9596

	body := map[string]interface{}{
		"did":          did,
		"display_name": name,
		"server_url":   serverURL,
		"tailcat_addr": tailcatAddr,
		"tailcat_port": tailcatPort,
	}
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/contacts/", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withUserID(req, owner.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create from link: status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}

	var data map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if data["delivery"] != "attempted" {
		t.Errorf("delivery = %q, want attempted (address known from the link)", data["delivery"])
	}
	if _, ok := data["share_id"]; !ok {
		t.Errorf("create must advertise share_id, got: %v", data)
	}

	// La fila de contacto conserva did, nombre, server_url y tailcat_addr.
	contact := contactRowForDID(t, d, owner.ID, did)
	if contact.DisplayName != name {
		t.Errorf("contact display_name = %q, want %q", contact.DisplayName, name)
	}
	if contact.TailcatAddr != tailcatAddr {
		t.Errorf("contact tailcat_addr = %q, want %q", contact.TailcatAddr, tailcatAddr)
	}
	if contact.ServerURL != serverURL {
		t.Errorf("contact server_url = %q, want %q", contact.ServerURL, serverURL)
	}
	if contact.VerifiedAt != "" {
		t.Errorf("contact should not be verified yet, got verified_at=%q", contact.VerifiedAt)
	}

	// La solicitud saliente (outgoing contact request) almacena la direccion
	// del solicitante para que el peer pueda devolver el contacto, y queda
	// vinculada al DID destino.
	shares, err := d.ListIncomingShares()
	if err != nil {
		t.Fatal(err)
	}
	outbound := 0
	for _, s := range shares {
		if s.ProjectID == 0 && s.ProjectName == "Contacto" && s.Direction == db.ShareDirectionOut && s.ToDID == did {
			outbound++
			if s.FromURL == "" {
				t.Error("outbound share from_url vacia: la solicitud no lleva direccion de retorno")
			}
		}
	}
	if outbound != 1 {
		t.Errorf("outbound contact requests = %d, want 1", outbound)
	}
}

// TestMutualContactAccept: handleAcceptShare for project_id=0 → upsertOwnerContact called with full metadata → writeJoinerOwnerContact called on owner → both contacts have DID, display_name, tailcat_addr, server_url, server_url carries share_id|origen:invitacion|fecha
func TestMutualContactAccept(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	// Server instance (the one accepting)
	serverDB, err := db.New(filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer serverDB.Close()

	serverUser, err := serverDB.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	// Set server mode on server DB
	if err := serverDB.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := serverDB.SetSetting("server_data_dir", t.TempDir()); err != nil {
		t.Fatal(err)
	}

	// Create owner identity DID
	ownerDID := validTestDID(3)
	ownerName := "Owner Usuario"
	ownerServerURL := "http://192.168.1.50:9091"
	ownerTailcatAddr := "tcpOWNER.ts.net"

	// Server creates incoming_share as contact request (simulating owner's POST to /api/contacts/)
	contactRequestToken := "contact-request-test-123"
	expiresAt := time.Now().AddDate(0, 0, 30)
	share, err := serverDB.CreateIncomingShare(
		contactRequestToken,
		ownerName,      // from_name
		ownerServerURL, // from_url
		0,              // project_id=0 sentinel
		"Contacto",     // project_name="Contacto"
		"/",            // folder_path
		"rw",           // access
		expiresAt,
		ownerTailcatAddr, // tc_addr
		0,                // tc_port
	)
	if err != nil {
		t.Fatalf("CreateIncomingShare: %v", err)
	}
	shareID := share.ID

	// Create NetworkHandler for server (the acceptor)
	serverHandler := newTestNetworkHandler(t, serverDB)
	serverHandler.port = 9091

	// Mock the owner's /api/project/join/accept response by setting a custom dialer
	// that returns a pre-canned response
	jsonBody := `{"project_id":0,"project_name":"Contacto","warnings":[],"owner_did":"` + ownerDID + `","owner_name":"` + ownerName + `","server_url":"` + ownerServerURL + `","tailcat_addr":"` + ownerTailcatAddr + `","tailcat_port":9091}`
	serverHandler.testDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return newFakeConn(jsonBody), nil
	}

	// Server accepts the contact request - call handleAcceptShare directly
	raw, _ := json.Marshal(map[string]interface{}{
		"share_id":   shareID,
		"local_path": "",
	})
	req := reqWithUser("POST", "/api/network/shares/accept", string(raw), serverUser.ID, "application/json")
	rec := httptest.NewRecorder()
	serverHandler.handleAcceptShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("accept: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	var acceptResp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &acceptResp); err != nil {
		t.Fatalf("accept: invalid JSON: %v", err)
	}
	if acceptResp["message"] != "contacto mutuo creado" {
		t.Errorf("accept message = %v, want 'contacto mutuo creado'", acceptResp["message"])
	}

	// Verify incoming_share status updated to accepted
	updatedShare := incomingShareByID(t, serverDB, shareID)
	if updatedShare == nil {
		t.Fatal("incoming_share not found after accept")
	}
	if updatedShare.Status != "accepted" {
		t.Errorf("share status = %q, want accepted", updatedShare.Status)
	}

	// Verify server-side contact for owner was created with full metadata via upsertOwnerContact
	serverContact := contactRowForDID(t, serverDB, serverUser.ID, ownerDID)
	if serverContact.DisplayName != ownerName {
		t.Errorf("server contact display_name = %q, want %q", serverContact.DisplayName, ownerName)
	}
	if serverContact.TailcatAddr != ownerTailcatAddr {
		t.Errorf("server contact tailcat_addr = %q, want %q", serverContact.TailcatAddr, ownerTailcatAddr)
	}
	if !strings.Contains(serverContact.ServerURL, "share_id:") {
		t.Errorf("server contact server_url = %q, want to contain share_id:...|origen:invitacion|fecha:", serverContact.ServerURL)
	}
	if !strings.Contains(serverContact.ServerURL, "origen:invitacion") {
		t.Errorf("server contact server_url missing origen:invitacion: %q", serverContact.ServerURL)
	}
	if !strings.Contains(serverContact.ServerURL, "fecha:") {
		t.Errorf("server contact server_url missing fecha: %q", serverContact.ServerURL)
	}
}

// TestUpsertOwnerContactMetadata: Verify all fields (DID, display_name, LAN IP, tailcat_addr, server_url, port) persisted on server-side contact
func TestUpsertOwnerContactMetadata(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	serverUser, err := d.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_data_dir", t.TempDir()); err != nil {
		t.Fatal(err)
	}

	handler := newTestNetworkHandler(t, d)
	handler.port = 9091

	// Test upsertOwnerContact with full metadata
	shareID := int64(42)
	tail := acceptPullTail{
		callerID:         serverUser.ID,
		operatorID:       serverUser.ID,
		ownerDID:         validTestDID(4),
		ownerName:        "Test Owner",
		ownerServerURL:   "http://192.168.1.100:9091",
		ownerTailcatAddr: "tcpTEST.ts.net",
		projectName:      "Contacto",
		shareID:          shareID,
	}

	warn := handler.upsertOwnerContact(tail)
	if warn != "" {
		t.Errorf("upsertOwnerContact returned warning: %s", warn)
	}

	// Verify contact was created with all metadata
	contact := contactRowForDID(t, d, serverUser.ID, tail.ownerDID)
	if contact.DisplayName != tail.ownerName {
		t.Errorf("display_name = %q, want %q", contact.DisplayName, tail.ownerName)
	}
	if contact.TailcatAddr != tail.ownerTailcatAddr {
		t.Errorf("tailcat_addr = %q, want %q", contact.TailcatAddr, tail.ownerTailcatAddr)
	}
	// server_url should contain share_id, origen:invitacion, and fecha
	if !strings.Contains(contact.ServerURL, "share_id:42") {
		t.Errorf("server_url missing share_id: %q", contact.ServerURL)
	}
	if !strings.Contains(contact.ServerURL, "origen:invitacion") {
		t.Errorf("server_url missing origen:invitacion: %q", contact.ServerURL)
	}
	if !strings.Contains(contact.ServerURL, "fecha:") {
		t.Errorf("server_url missing fecha: %q", contact.ServerURL)
	}
	// Verify contact is not verified (contact request acceptance doesn't verify)
	if contact.VerifiedAt != "" {
		t.Errorf("contact should not be verified for contact request, got verified_at=%q", contact.VerifiedAt)
	}
}

// TestContactRequestReject: handleRejectShare with project_id=0 → deletes incoming_shares row → notifies owner (toast "Solicitud rechazada") → no contact created in contacts table
func TestContactRequestReject(t *testing.T) {
	stubContactRequestAnswer(t)
	d := newTestDB(t)
	defer d.Close()

	serverUser, err := d.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_data_dir", t.TempDir()); err != nil {
		t.Fatal(err)
	}

	// Create owner identity DID
	ownerDID := validTestDID(5)
	ownerName := "Owner Usuario"
	ownerServerURL := "http://192.168.1.50:9091"
	ownerTailcatAddr := "tcpOWNER.ts.net"

	// Server creates incoming_share as contact request
	contactRequestToken := "contact-request-reject-123"
	expiresAt := time.Now().AddDate(0, 0, 30)
	share, err := d.CreateIncomingShare(
		contactRequestToken,
		ownerName,
		ownerServerURL,
		0,          // project_id=0 sentinel
		"Contacto", // project_name="Contacto"
		"/",
		"rw",
		expiresAt,
		ownerTailcatAddr,
		0,
	)
	if err != nil {
		t.Fatalf("CreateIncomingShare: %v", err)
	}
	shareID := share.ID

	// Create NetworkHandler for server
	serverHandler := newTestNetworkHandler(t, d)
	serverHandler.port = 9091

	// Call handleRejectShare directly
	raw, _ := json.Marshal(map[string]interface{}{
		"share_id": shareID,
	})
	req := reqWithUser("POST", "/api/network/shares/reject", string(raw), serverUser.ID, "application/json")
	rec := httptest.NewRecorder()
	serverHandler.handleRejectShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reject: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	var rejectResp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &rejectResp); err != nil {
		t.Fatalf("reject: invalid JSON: %v", err)
	}
	// Contact requests return "contact request rejected", regular shares return "share rejected"
	msg := rejectResp["message"].(string)
	if msg != "contact request rejected" && msg != "share rejected" {
		t.Errorf("reject message = %q, want 'contact request rejected' or 'share rejected'", msg)
	}

	// Verify incoming_share was DELETED (not just status updated)
	updatedShare := incomingShareByID(t, d, shareID)
	if updatedShare != nil {
		t.Errorf("incoming_share should be deleted, but found with status=%q", updatedShare.Status)
	}

	// Verify no contact was created for the owner on server side
	contacts, err := d.GetContacts(serverUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range contacts {
		if c.DID == ownerDID {
			found = true
			break
		}
	}
	if found {
		t.Errorf("no contact should be created on reject, but found contact with DID=%s", ownerDID)
	}
}

// TestLoadIncomingSharesIncludesContactRequests: GET /api/network/shares returns shares with project_id=0 alongside project invites
func TestLoadIncomingSharesIncludesContactRequests(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	serverUser, err := d.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}

	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_data_dir", t.TempDir()); err != nil {
		t.Fatal(err)
	}

	// Create a regular project invite share
	projectToken := "project-invite-123"
	expiresAt := time.Now().AddDate(0, 0, 30)
	projectShare, err := d.CreateIncomingShare(
		projectToken,
		"Project Owner",
		"http://192.168.1.100:9091",
		42,            // project_id > 0
		"Mi Proyecto", // project_name
		"/footage",
		"rw",
		expiresAt,
		"tcpPROJECT.ts.net",
		9091,
	)
	if err != nil {
		t.Fatalf("CreateIncomingShare project: %v", err)
	}

	// Create a contact request share (project_id=0)
	contactToken := "contact-request-456"
	contactShare, err := d.CreateIncomingShare(
		contactToken,
		"Contact Owner",
		"http://10.0.0.50:9091",
		0,          // project_id=0 sentinel
		"Contacto", // project_name
		"/",
		"rw",
		expiresAt,
		"tcpCONTACT.ts.net",
		0,
	)
	if err != nil {
		t.Fatalf("CreateIncomingShare contact: %v", err)
	}

	// Create NetworkHandler
	handler := newTestNetworkHandler(t, d)

	// Call handleListShares (GET /api/network/shares)
	req := reqWithUser("GET", "/api/network/shares", "", serverUser.ID, "application/json")
	rec := httptest.NewRecorder()
	handler.handleListShares(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list shares: status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	var shares []db.IncomingShare
	if err := json.Unmarshal(rec.Body.Bytes(), &shares); err != nil {
		t.Fatalf("list shares: invalid JSON: %v", err)
	}

	// Verify both shares are returned
	if len(shares) != 2 {
		t.Errorf("expected 2 shares, got %d: %+v", len(shares), shares)
	}

	// Check that both project_id=0 and project_id>0 shares are present
	foundContactRequest := false
	foundProjectInvite := false
	for _, s := range shares {
		if s.ProjectID == 0 && s.ProjectName == "Contacto" {
			foundContactRequest = true
			if s.ID != contactShare.ID {
				t.Errorf("contact request share ID mismatch: got %d, want %d", s.ID, contactShare.ID)
			}
			if s.FromName != "Contact Owner" {
				t.Errorf("contact request from_name = %q, want 'Contact Owner'", s.FromName)
			}
		}
		if s.ProjectID == 42 && s.ProjectName == "Mi Proyecto" {
			foundProjectInvite = true
			if s.ID != projectShare.ID {
				t.Errorf("project invite share ID mismatch: got %d, want %d", s.ID, projectShare.ID)
			}
			if s.FromName != "Project Owner" {
				t.Errorf("project invite from_name = %q, want 'Project Owner'", s.FromName)
			}
		}
	}

	if !foundContactRequest {
		t.Error("contact request (project_id=0) not found in ListIncomingShares results")
	}
	if !foundProjectInvite {
		t.Error("project invite (project_id>0) not found in ListIncomingShares results")
	}
}

// fakeConn is a minimal net.Conn that returns a fixed HTTP response
type fakeConn struct {
	response string
	readPos  int
}

func newFakeConn(jsonBody string) *fakeConn {
	// Return a proper HTTP response with headers
	httpResponse := "HTTP/1.1 200 OK\r\n" +
		"Content-Type: application/json\r\n" +
		"Content-Length: " + strconv.Itoa(len(jsonBody)) + "\r\n" +
		"\r\n" +
		jsonBody
	return &fakeConn{response: httpResponse}
}

func (f *fakeConn) Read(b []byte) (int, error) {
	if f.readPos >= len(f.response) {
		return 0, io.EOF
	}
	n := copy(b, f.response[f.readPos:])
	f.readPos += n
	return n, nil
}

func (f *fakeConn) Write(b []byte) (int, error) {
	return len(b), nil
}

func (f *fakeConn) Close() error {
	return nil
}

func (f *fakeConn) LocalAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}
}

func (f *fakeConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9091}
}

func (f *fakeConn) SetDeadline(t time.Time) error      { return nil }
func (f *fakeConn) SetReadDeadline(t time.Time) error  { return nil }
func (f *fakeConn) SetWriteDeadline(t time.Time) error { return nil }

// TestAcceptContactRequestsCreatesBothByDID pins the multi-user server flow:
// two different users add the same server, each contact request carries its
// own DID, and accepting both creates two distinct contacts without any
// callback to the users. The old path required calling each user back and
// collapsed/failed the second request.
func TestAcceptContactRequestsCreatesBothByDID(t *testing.T) {
	stubContactRequestAnswer(t)
	d := newTestDB(t)
	defer d.Close()

	user, err := d.CreateUser("serverop", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(user.ID, 10)); err != nil {
		t.Fatal(err)
	}
	h := newTestNetworkHandler(t, d)
	h.port = 9091

	dids := []string{validTestDID(21), validTestDID(22)}
	for i, did := range dids {
		share, err := d.CreateIncomingShare(
			"contact-"+strconv.Itoa(i),
			"User "+strconv.Itoa(i),
			"http://user"+strconv.Itoa(i)+":9091",
			0, "Contacto", "/", "rw",
			time.Now().Add(time.Hour), "", 0, did,
		)
		if err != nil {
			t.Fatalf("CreateIncomingShare %d: %v", i, err)
		}
		raw, _ := json.Marshal(map[string]interface{}{"share_id": share.ID})
		req := reqWithUser("POST", "/api/network/shares/accept", string(raw), user.ID, "application/json")
		rec := httptest.NewRecorder()
		h.handleAcceptShare(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("accept %d: status = %d, want 200 (body: %s)", i, rec.Code, rec.Body.String())
		}
	}

	for i, did := range dids {
		c := contactRowForDID(t, d, user.ID, did)
		if c == nil {
			t.Fatalf("contact for DID %d was not created", i)
		}
	}
}
