package server

// Phase 24.6-01 T2 (D-24.6-02/06/07): ProjectJoinAcceptHandler consumes an
// invitation token at membership materialization, once, with a secret-free
// sha256 fingerprint. Consumed + already-member retries are traced, not
// blocked; consumed + not-member reuse is rejected honestly. `MarkProjectInviteUsed`
// stays intact. Real mux + real auth; nothing calls the handler directly.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"espejosync/internal/crypto"
)

func postJoinAccept(t *testing.T, mux *http.ServeMux, body map[string]interface{}) (int, string) {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/project/join/accept", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func joinAcceptFreshServer(t *testing.T, name, joinSecret string) (*Server, *http.ServeMux, int64, string) {
	t.Helper()
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser(name+"_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject(name, "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	joinMux := http.NewServeMux()
	joinMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: srv.database, JoinSecret: []byte(joinSecret)})
	return srv, joinMux, project.ID, project.Name
}

func mkJoinToken(t *testing.T, joinSecret, projectName string, projectID int64) string {
	t.Helper()
	token, err := GenerateJoinToken([]byte(joinSecret), "http://127.0.0.1:1", projectName, projectID, "/", "rw", time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestJoinAcceptConsumesInviteFingerprint(t *testing.T) {
	const joinSecret = "24-6-join-secret"

	t.Run("first accept consumes once with secret-free fingerprint", func(t *testing.T) {
		srv, joinMux, projectID, projectName := joinAcceptFreshServer(t, "j24_case1", joinSecret)
		collabIdent, _ := crypto.GenerateIdentity()
		token := mkJoinToken(t, joinSecret, projectName, projectID)

		// 24.7-04: el holder debe ser contacto verificado del propietario;
		// de lo contrario el canje queda bloqueado tras un contact_request.
		operatorID, _ := srv.database.GetOperatorUserID()
		if _, err := srv.database.UpsertContactByDID(operatorID, collabIdent.UserID, "Collab", "", ""); err != nil {
			t.Fatal(err)
		}
		if err := srv.database.MarkContactVerified(operatorID, collabIdent.UserID); err != nil {
			t.Fatal(err)
		}

		code, body := postJoinAccept(t, joinMux, map[string]interface{}{"token": token, "joiner_did": collabIdent.UserID})
		if code != http.StatusOK {
			t.Fatalf("first accept = %d body=%s", code, body)
		}
		var consumido int
		if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE outcome='consumido'`).Scan(&consumido); err != nil {
			t.Fatal(err)
		}
		if consumido != 1 {
			t.Fatalf("consumido rows = %d, want 1", consumido)
		}
		var fp string
		if err := srv.database.QueryRow(`SELECT token_fp FROM invite_token_redemption WHERE outcome='consumido' LIMIT 1`).Scan(&fp); err != nil {
			t.Fatal(err)
		}
		if len(fp) != 64 || strings.Contains(fp, token) {
			t.Fatalf("fingerprint shape wrong %q", fp)
		}
		var raw int
		if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE consumer_did = ? OR token_fp = ?`, token, token).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if raw != 0 {
			t.Fatal("raw token leaked")
		}
	})

	t.Run("retry by already-materialized member traced not blocked", func(t *testing.T) {
		srv, joinMux, projectID, projectName := joinAcceptFreshServer(t, "j24_case2", joinSecret)
		collabIdent, _ := crypto.GenerateIdentity()
		token := mkJoinToken(t, joinSecret, projectName, projectID)

		// 24.7-04: el holder debe ser contacto verificado del propietario.
		operatorID, _ := srv.database.GetOperatorUserID()
		if _, err := srv.database.UpsertContactByDID(operatorID, collabIdent.UserID, "Collab", "", ""); err != nil {
			t.Fatal(err)
		}
		if err := srv.database.MarkContactVerified(operatorID, collabIdent.UserID); err != nil {
			t.Fatal(err)
		}

		if code, body := postJoinAccept(t, joinMux, map[string]interface{}{"token": token, "joiner_did": collabIdent.UserID}); code != http.StatusOK {
			t.Fatalf("first accept = %d body=%s", code, body)
		}
		// The already-materialized member check keys on remote_project_members
		// (real DID + approved), matching a server-hosted / registered join.
		if m, _ := srv.database.GetRemoteProjectMember(projectID, collabIdent.UserID); m == nil {
			if err := srv.database.AddRemoteProjectMember(projectID, nil, collabIdent.UserID, "collaborator", "approved"); err != nil {
				t.Fatal(err)
			}
		}

		code, body := postJoinAccept(t, joinMux, map[string]interface{}{"token": token, "joiner_did": collabIdent.UserID})
		if code < 200 || code >= 300 {
			t.Fatalf("retry by member blocked = %d body=%s", code, body)
		}
		var consumido int
		if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE outcome='consumido'`).Scan(&consumido); err != nil {
			t.Fatal(err)
		}
		if consumido != 1 {
			t.Fatalf("consumido duplicated: %d", consumido)
		}
		var reused int
		if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE outcome='rechazado_ya_usado'`).Scan(&reused); err != nil {
			t.Fatal(err)
		}
		if reused == 0 {
			t.Fatal("no rechazado_ya_usado trace on retry by member")
		}
	})

	t.Run("consumed + not member rejected honestly", func(t *testing.T) {
		srv, joinMux, projectID, projectName := joinAcceptFreshServer(t, "j24_case3", joinSecret)
		otherIdent, _ := crypto.GenerateIdentity()
		// 24.7-04: el holder debe ser contacto verificado del propietario.
		operatorID, _ := srv.database.GetOperatorUserID()
		if _, err := srv.database.UpsertContactByDID(operatorID, otherIdent.UserID, "Other", "", ""); err != nil {
			t.Fatal(err)
		}
		if err := srv.database.MarkContactVerified(operatorID, otherIdent.UserID); err != nil {
			t.Fatal(err)
		}
		orphanToken := mkJoinToken(t, joinSecret, projectName, projectID)
		if _, err := srv.database.ConsumeInviteTokenByFingerprint(inviteTokenFingerprint(orphanToken), projectID, "did:ed25519:BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"); err != nil {
			t.Fatal(err)
		}

		code, body := postJoinAccept(t, joinMux, map[string]interface{}{"token": orphanToken, "joiner_did": otherIdent.UserID})
		if code != http.StatusForbidden {
			t.Fatalf("orphan reuse = %d body=%s, want 403", code, body)
		}
		if !strings.Contains(body, "Invitación ya usada; solicita una nueva") {
			t.Fatalf("rejection message = %s", body)
		}
	})

	t.Run("passive validation does not consume", func(t *testing.T) {
		srv, _, projectID, projectName := joinAcceptFreshServer(t, "j24_case4", joinSecret)
		tok := mkJoinToken(t, joinSecret, projectName, projectID)
		fp := inviteTokenFingerprint(tok)
		var before int
		if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE token_fp=?`, fp).Scan(&before); err != nil {
			t.Fatal(err)
		}
		if _, verr := ValidateJoinToken([]byte(joinSecret), tok); verr != nil {
			t.Fatalf("validate: %v", verr)
		}
		var after int
		if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE token_fp=?`, fp).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if before != after {
			t.Fatal("passive validation consumed token")
		}
	})
}

// 24.7-03 (task 3, TDD): el canje de token rechaza cuando el holder
// (joiner_did) no es el destinatario (aud) del token. Antes del parche
// aceptaba cualquier poseedor; ahora devuelve 403 honesto.
func TestJoinAcceptRejectsHolderNotDestinatario(t *testing.T) {
	const joinSecret = "24-7-holder-binding"
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("hb_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("hb-project", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := crypto.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	recipientDID := identity.UserID
	otherDID := "did:ed25519:holder-jeno"
	mint := func(aud string) string {
		tok, err := GenerateAuthorityJoinTokenForCustodian(
			[]byte(joinSecret), identity, "http://local", "http://local", "", 0,
			"hb-project", project.ID, "/", "rw", aud,
			time.Now().Add(time.Hour), "")
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	joinMux := http.NewServeMux()
	joinMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: srv.database, JoinSecret: []byte(joinSecret)})

	tok := mint(recipientDID) // token fresco, aun no consumido

	// holder != destinatario: rechaza con 403 honesto (antes de cualquier consumo).
	code, body := postJoinAccept(t, joinMux, map[string]interface{}{
		"token":    tok,
		"joiner_did": otherDID,
	})
	if code != http.StatusForbidden {
		t.Fatalf("holder != destinatario = %d body=%s, want 403", code, body)
	}
	if !strings.Contains(body, "Invitaci\u00f3n no v\u00e1lida para este destinatario") {
		t.Errorf("cuerpo 403 inesperado: %s", body)
	}
	var redemptions int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM invite_token_redemption WHERE token_fp = ?`, inviteTokenFingerprint(tok)).Scan(&redemptions); err != nil {
		t.Fatal(err)
	}
	if redemptions != 0 {
		t.Fatalf("el rechazo por holder != aud consumo el token: %d redemptions", redemptions)
	}

	// holder == destinatario: acepta y consume el mismo token.
	// 24.7-04: el holder debe ser contacto verificado del propietario.
	if _, err := srv.database.UpsertContactByDID(owner.ID, recipientDID, "Destinatario", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.MarkContactVerified(owner.ID, recipientDID); err != nil {
		t.Fatal(err)
	}
	code, body = postJoinAccept(t, joinMux, map[string]interface{}{
		"token":       tok,
		"joiner_did":  recipientDID,
		"display_name": "Destinatario",
	})
	if code != http.StatusOK {
		t.Fatalf("holder == destinatario = %d body=%s, want 200", code, body)
	}
}

// 24.7-04 (D-24.7-04): el canje de token por un holder que NO es un contacto
// verificado del propietario dispara un contact_request dirigido al
// propietario y NO completa el canje (fail-closed: sin membresía). Tras
// aprobar el contacto, el mismo token puede canjearse.
func TestJoinAcceptParksContactRequestWhenHolderNotVerifiedContact(t *testing.T) {
	const joinSecret = "24-7-04-contact-gate"
	srv := bootReadinessServer(t)
	owner, err := srv.database.CreateUser("cg_owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.database.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	project, err := srv.database.CreateProject("cg-project", "", t.TempDir(), owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	holderIdent, _ := crypto.GenerateIdentity()
	holderDID := holderIdent.UserID
	token, err := GenerateJoinToken([]byte(joinSecret), "http://127.0.0.1:1", project.Name, project.ID, "/", "rw", time.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}
	joinMux := http.NewServeMux()
	joinMux.Handle("/api/project/join/accept", &ProjectJoinAcceptHandler{Database: srv.database, JoinSecret: []byte(joinSecret)})

	// 1er canje: holder no es contacto verificado → 403, contact_request aparcado, sin membresía.
	code, body := postJoinAccept(t, joinMux, map[string]interface{}{"token": token, "joiner_did": holderDID})
	if code != http.StatusForbidden {
		t.Fatalf("primer canje sin contacto verificado = %d body=%s, want 403", code, body)
	}
	var parked int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind='contact_request' AND project_id=0`).Scan(&parked); err != nil {
		t.Fatal(err)
	}
	if parked != 1 {
		t.Fatalf("contact_request rows parked = %d, want 1", parked)
	}
	var members int
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM remote_project_members WHERE project_id=? AND did=?`, project.ID, holderDID).Scan(&members); err != nil {
		t.Fatal(err)
	}
	if members != 0 {
		t.Fatalf("miembro creado antes de la aprobación: %d", members)
	}

	// El propietario aprueba el contacto: lo crea y lo marca verificado.
	if _, err := srv.database.UpsertContactByDID(owner.ID, holderDID, "Holder", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := srv.database.MarkContactVerified(owner.ID, holderDID); err != nil {
		t.Fatal(err)
	}

	// 2do canje: holder es contacto verificado → 200, membresía creada.
	code, body = postJoinAccept(t, joinMux, map[string]interface{}{"token": token, "joiner_did": holderDID})
	if code != http.StatusOK {
		t.Fatalf("segundo canje tras aprobar contacto = %d body=%s, want 200", code, body)
	}
	if err := srv.database.QueryRow(`SELECT COUNT(*) FROM project_members WHERE project_id=?`, project.ID).Scan(&members); err != nil {
		t.Fatal(err)
	}
	if members != 1 {
		t.Fatalf("miembros del proyecto tras aceptación = %d, want 1", members)
	}
}

// 24.7-04 (Task 2, TDD RED): un contact_request aparcado por canje de token
// (fila de parking con kind contact_request, SIN incoming_share) debe poder
// ser aprobado/rechazado por el owner vía handleContactRequestAnswer. El
// handler hoy exige una fila incoming_share, así que este test cae en RED
// hasta que se añada el fallback por fila de parking.
func TestContactRequestTokenRedemptionAnswer(t *testing.T) {
	stubContactRequestAnswer(t)
	d := newTestDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(owner.ID, 10)); err != nil {
		t.Fatal(err)
	}
	holderDID := validTestDID(9)

	park := func(token string) {
		expires := time.Now().AddDate(0, 0, 30).Format(time.RFC3339)
		payload := `{"token":"` + token + `","did":"` + holderDID + `","display_name":"Holder Name","project_id":0,"project_name":"Contacto"}`
		if _, err := d.EnqueueInbox(0, holderDID, "contact_request", payload, expires); err != nil {
			t.Fatal(err)
		}
	}
	postAnswer := func(token string, accepted bool) int {
		raw, _ := json.Marshal(map[string]interface{}{
			"token":       token,
			"accepted":    accepted,
			"did":         holderDID,
			"display_name": "Holder Name",
		})
		req := httptest.NewRequest(http.MethodPost, contactRequestAnswerPath, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h := &ContactsHandler{Database: d}
		h.handleContactRequestAnswer(rec, req)
		return rec.Code
	}

	// Approve un contact_request de parking.
	const approveTok = "contact-request-approve-1"
	park(approveTok)
	if code := postAnswer(approveTok, true); code != http.StatusOK {
		t.Fatalf("aprobar contact_request de parking = %d, want 200", code)
	}
	if c := contactRowForDID(t, d, owner.ID, holderDID); c == nil {
		t.Fatal("contacto no creado tras aprobar contact_request de parking")
	} else if c.VerifiedAt == "" {
		t.Errorf("contacto no verificado tras aprobar: verified_at=%q", c.VerifiedAt)
	}
	var parked int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind='contact_request' AND state='parked'`).Scan(&parked); err != nil {
		t.Fatal(err)
	}
	if parked != 0 {
		t.Fatalf("parking contact_request no acked tras aprobar: %d filas", parked)
	}

	// Rechaza otro contact_request de parking.
	const rejectTok = "contact-request-reject-1"
	park(rejectTok)
	if code := postAnswer(rejectTok, false); code != http.StatusOK {
		t.Fatalf("rechazar contact_request de parking = %d, want 200", code)
	}
	var stillParked int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE kind='contact_request'`).Scan(&stillParked); err != nil {
		t.Fatal(err)
	}
	if stillParked != 0 {
		t.Fatalf("parking contact_request no acked tras rechazar: %d filas", stillParked)
	}
}
