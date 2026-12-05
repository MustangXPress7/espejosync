package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/db"
)

// El token de invitación en modo internet debe llevar la información tailcat
// COMPLETA: la dirección (tc_addr) y el puerto TCP exacto del servicio del
// owner (tc_port). El server_url público del túnel (frp) lleva el puerto del
// vhost — que NO es el puerto que el servidor tailcat embebido sirve — así
// que sin este claim el dial por tailcat apunta a un puerto equivocado y todo
// falla con 502. Al ir firmado junto a la identidad tailcat (estable entre
// reinicios), la conexión se regenera y sobrevive a cambios de red del owner.

func TestGenerateJoinTokenWithPort_RoundTrip(t *testing.T) {
	const secret = "tcsecret"
	expires := time.Now().Add(30 * time.Minute)

	// Con información tailcat: el puerto y la dirección viajan firmados.
	token, err := GenerateJoinTokenWithPort([]byte(secret), "https://venus-owner.example.com", "venus", 2, "/", "rw", expires, "tc://venus-owner?wire=sample", 9091)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := ValidateJoinToken([]byte(secret), token)
	if err != nil {
		t.Fatalf("token no válido: %v", err)
	}
	if payload.TcAddr != "tc://venus-owner?wire=sample" {
		t.Errorf("tc_addr = %q, want el del owner", payload.TcAddr)
	}
	if payload.TcPort != 9091 {
		t.Errorf("tc_port = %d, want 9091 (el puerto HTTP del owner que el túnel sirve)", payload.TcPort)
	}

	// LAN (sin túnel): GenerateJoinToken no embebe puerto.
	lanToken, err := GenerateJoinToken([]byte(secret), "http://192.168.1.34:9091", "venus", 2, "/", "rw", expires, "")
	if err != nil {
		t.Fatal(err)
	}
	lanPayload, err := ValidateJoinToken([]byte(secret), lanToken)
	if err != nil {
		t.Fatalf("token LAN no válido: %v", err)
	}
	if lanPayload.TcPort != 0 {
		t.Errorf("tc_port LAN = %d, want 0", lanPayload.TcPort)
	}

	// Firma distinta: un token con el puerto alterado no pasa la validación.
	wrong := token[:len(token)-8] + "AAAAAA==" // corrompe la firma
	if payload2, err := ValidateJoinToken([]byte(secret), wrong); err == nil && payload2 != nil {
		t.Error("esperaba rechazo de firma alterada")
	}
}

func TestTailcatDialPort(t *testing.T) {
	cases := []struct {
		name string
		rp   *db.RemoteProject
		want uint16
	}{
		{"nil project defaults to 9091", nil, 9091},
		{"explicit port wins over URL port", &db.RemoteProject{ServerURL: "https://venus-owner.example.com:8080", TailcatPort: 9091}, 9091},
		{"explicit port wins over no-URL-port", &db.RemoteProject{ServerURL: "https://venus-owner.example.com", TailcatPort: 9091}, 9091},
		{"legacy row with TailcatAddr uses default 9091, not URL port", &db.RemoteProject{ServerURL: "http://192.168.1.34:9091", TailcatAddr: "tc://owner"}, 9091},
		{"legacy URL without port defaults to 9091", &db.RemoteProject{ServerURL: "https://venus-owner.example.com"}, 9091},
		{"no port and zero tailcat_port defaults to 9091", &db.RemoteProject{TailcatAddr: "tc://venus-owner"}, 9091},
		{"bug scenario: ServerURL port 9595 differs from default 9091, TailcatAddr present, TailcatPort=0", &db.RemoteProject{ServerURL: "https://frp-tunnel.example.com:9595", TailcatAddr: "tc://owner"}, 9091},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tailcatDialPort(tc.rp); got != tc.want {
				t.Errorf("tailcatDialPort() = %d, want %d", got, tc.want)
			}
		})
	}
}

// La invitación generada por Invitar Miembro mientras A está en modo internet
// embebe el puerto tailcat real del owner (su puerto HTTP), no el del vhost.
func TestCreateInvite_InternetMode_EmbedsTailcatPort(t *testing.T) {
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

	network := &NetworkHandler{
		status: NetworkStatus{Mode: ModeIntenet, TunnelURL: "https://venus-owner.example.com"},
	}
	// A running tunnel: this test is about the embedded port, not boot/start.
	network.tailcat = &tailcatManager{h: network, addr: "tc://venus-owner?wire=sample", running: true}
	h := &ProjectInviteHandler{Database: d, JoinSecret: []byte("secret"), Network: network, Port: 9091}

	body := `{"project_id":` + strconv.FormatInt(proj.ID, 10) + `,"folder_path":"/","access":"rw","expires_days":7}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithUser("POST", "/api/projects/invites", body, owner.ID, "application/json"))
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
		t.Fatalf("server_url = %q, want the tunnel URL", created.ServerURL)
	}
	payload, err := ValidateJoinToken([]byte("secret"), created.Token)
	if err != nil {
		t.Fatalf("token no válido: %v", err)
	}
	if payload.TcAddr != "tc://venus-owner?wire=sample" {
		t.Errorf("tc_addr = %q, want el del owner", payload.TcAddr)
	}
	if payload.TcPort != 9091 {
		t.Errorf("tc_port = %d, want 9091 (puerto HTTP del owner)", payload.TcPort)
	}
}

// Una invitación minteada en modo LAN TAMBIÉN lleva la identidad tailcat: la
// identidad es estable (clave persistida) y el dial híbrido de B usa la red
// directa primero, así que el token sigue siendo válido cuando el owner
// cambia de red — sin re-invitar.
func TestCreateInvite_LANMode_CarriesTailcatIdentity(t *testing.T) {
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

	network := &NetworkHandler{
		status: NetworkStatus{Mode: ModeLAN, LANIP: "192.168.1.34"},
		port:   9091,
	}
	network.tailcat = &tailcatManager{h: network, addr: "tc://venus-owner?wire=sample", running: true}
	h := &ProjectInviteHandler{Database: d, JoinSecret: []byte("secret"), Network: network, Port: 9091}

	body := `{"project_id":` + strconv.FormatInt(proj.ID, 10) + `,"folder_path":"/","access":"rw","expires_days":7}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqWithUser("POST", "/api/projects/invites", body, owner.ID, "application/json"))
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
	if created.ServerURL != "http://192.168.1.34:9091" {
		t.Fatalf("server_url = %q, want the LAN URL", created.ServerURL)
	}
	payload, err := ValidateJoinToken([]byte("secret"), created.Token)
	if err != nil {
		t.Fatalf("token no válido: %v", err)
	}
	if payload.TcAddr != "tc://venus-owner?wire=sample" {
		t.Errorf("tc_addr = %q, want la identidad tailcat (el token debe sobrevivir al cambio de red)", payload.TcAddr)
	}
	if payload.TcPort != 9091 {
		t.Errorf("tc_port = %d, want 9091", payload.TcPort)
	}
}