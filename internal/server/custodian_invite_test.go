package server

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
)

// TestCustodianAddressForProject locks the rule that an invite for a hosted
// project must address the custodian (the server), never the authority's own
// LAN address. When that rule broke, the collaborator stored the owner's URL
// and, with the owner offline, pushed and pulled against itself (step 11 of the
// 10-step E2E flow).
func TestCustodianAddressForProject(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	const custodianURL = "http://192.168.1.36:9595"
	const custodianTc = "tcpCUSTODIAN.example"
	if err := d.AddRemoteProject(custodianURL, "Proyyyy", 1, "/", "rw", "u", "p", custodianTc, 9595); err != nil {
		t.Fatal(err)
	}

	url, tc, port := custodianAddressForProject(d, 1, "http://192.168.1.44:9595")
	if url != custodianURL {
		t.Fatalf("custodian url = %q, want %q", url, custodianURL)
	}
	if tc != custodianTc {
		t.Fatalf("custodian tailcat = %q, want %q", tc, custodianTc)
	}
	if port != 9595 {
		t.Fatalf("custodian tailcat port = %d, want 9595", port)
	}

	// A row that points at this very node is not a custodian: an invite that
	// points back at the authority is what made the collaborator dial itself.
	url, _, _ = custodianAddressForProject(d, 1, custodianURL)
	if url != "" {
		t.Fatalf("self address must be rejected, got %q", url)
	}

	// Unknown project: no custodian, no override.
	url, _, _ = custodianAddressForProject(d, 999, "http://192.168.1.44:9595")
	if url != "" {
		t.Fatalf("unknown project must have no custodian, got %q", url)
	}
}

// TestHandleShareAddressesInviteToHostedCustodian exercises handleShare over
// a real HTTP POST: the share payload delivered to the peer must carry the
// custodian's server_url and Tailcat identity, not the owner's own address.
func TestHandleShareAddressesInviteToHostedCustodian(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("Proyyyy", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	const custodianURL = "http://192.168.1.36:9595"
	const custodianTc = "tcpCUSTODIAN.example"
	if err := d.AddRemoteProject(custodianURL, project.Name, project.ID, "/", "rw", "u", "p", custodianTc, 9595); err != nil {
		t.Fatal(err)
	}

	type capturedShare struct {
		ServerURL string `json:"server_url"`
		TcAddr    string `json:"tc_addr"`
		TcPort    int    `json:"tc_port"`
	}
	captured := make(chan capturedShare, 4)
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got capturedShare
		// Boot may send a bodyless probe once the tunnel comes up; only the
		// JSON share payload is relevant to this assertion. 24.3-02: share-incoming
		// now carries a signed canonical envelope; decode the inner payload.
		raw, _ := io.ReadAll(r.Body)
		if len(raw) == 0 {
			w.WriteHeader(http.StatusOK)
			return
		}
		var env crypto.SignedEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			w.WriteHeader(http.StatusOK)
			return
		}
		if payloadBytes, derr := base64.RawURLEncoding.DecodeString(env.Payload); derr == nil {
			_ = json.Unmarshal(payloadBytes, &got)
		} else {
			_ = json.Unmarshal(raw, &got) // legacy flat fallback
		}
		// Never block the HTTP handler: a failed assertion below must not
		// leave peer.Close() waiting on this goroutine at test teardown.
		select {
		case captured <- got:
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer peer.Close()

	// Custodian admission fixture (D-27/D-29): this test asserts the invite
	// addresses the hosted custodian, not admission itself.
	seedAcceptedCustodian(t, d, owner.ID, admissionTestDID(24), peer.URL)

	h := newTestNetworkHandler(t, d)
	h.port = 9595
	h.joinSecret = []byte("test-join-secret-32-bytes-long!")

	body, _ := json.Marshal(map[string]interface{}{
		"project_id":      project.ID,
		"project_name":    project.Name,
		"folder_path":     "/",
		"access":          "rw",
		"peer_server_url": peer.URL,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/network/share", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handleShare(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("handleShare status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	var got capturedShare
	select {
	case got = <-captured:
	case <-time.After(5 * time.Second):
		t.Fatal("no share payload reached the peer")
	}
	if got.ServerURL != custodianURL {
		t.Fatalf("share server_url = %q, want custodian %q", got.ServerURL, custodianURL)
	}
	if got.TcAddr != custodianTc {
		t.Fatalf("share tc_addr = %q, want custodian %q", got.TcAddr, custodianTc)
	}
	if got.TcPort != 9595 {
		t.Fatalf("share tc_port = %d, want 9595", got.TcPort)
	}
}
