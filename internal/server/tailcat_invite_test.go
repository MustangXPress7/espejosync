package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// La invitación en modo Tailcat existe: mientras A está en modo internet con
// una URL pública estable, la invitación generada enraíza su server_url en
// la URL del túnel (B se une a través del relay) y se persiste para
// Gestión de Miembros. Si el túnel aún no está listo, se NIEGA a emitir una
// invitación con IP LAN (503), en lugar de mal-generar la invitación.
func TestCreateInvite_InternetMode_EmbedsTunnelURL(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("venus", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	network := &NetworkHandler{status: NetworkStatus{Mode: ModeIntenet, TunnelURL: "https://venus-owner.example.com"}}
	h := &ProjectInviteHandler{Database: d, JoinSecret: []byte("secret"), Network: network}

	body := `{"project_id":` + strconv.FormatInt(proj.ID, 10) + `,"folder_path":"/","access":"rw","expires_days":7}`
	req := reqWithUser("POST", "/api/projects/invites", body, owner.ID, "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var created struct {
		Token     string `json:"token"`
		ServerURL string `json:"server_url"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.ServerURL != "https://venus-owner.example.com" {
		t.Fatalf("server_url = %q, want the tunnel URL (tailcat-mode invite)", created.ServerURL)
	}
	if len(created.Token) == 0 {
		t.Fatal("invitation token missing")
	}

	// Gestión de Miembros debe listar esta invitación enraizada en el túnel.
	list, err := d.ListProjectInvites(proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ServerURL != "https://venus-owner.example.com" || list[0].Used {
		t.Fatalf("persisted tailcat invite mismatch: %+v", list)
	}

	// Túnel aún pendiente: negar (503), jamás emitir una invitación LAN-url.
	networkPending := &NetworkHandler{status: NetworkStatus{Mode: ModeIntenet, TunnelURL: "Waiting for tunnel URL..."}}
	hPending := &ProjectInviteHandler{Database: d, JoinSecret: []byte("secret"), Network: networkPending}
	rec2 := httptest.NewRecorder()
	hPending.ServeHTTP(rec2, reqWithUser("POST", "/api/projects/invites", body, owner.ID, "application/json"))
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("tunnel pending: expected 503, got %d: %s", rec2.Code, rec2.Body.String())
	}
}
