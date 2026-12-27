package server

import (
	"encoding/json"
	"testing"
)

func TestChangeCreatedWithNote(t *testing.T) {
	srv, _, _, opID := reviewTestServer(t)
	projDir := t.TempDir()
	project, err := srv.database.CreateProject("notaproj", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("nota_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	note := "nuevo etalonaje, escena 3"
	id, err := srv.database.CreatePendingChangeFullWithStagedKey(
		project.ID, collab.ID, "upload", "", "clips/escena3.mov", note, "inst", "PC", "hash-note", "",
	)
	if err != nil {
		t.Fatal(err)
	}

	got, err := srv.database.GetPendingChange(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Details != note {
		t.Fatalf("details = %q, want %q", got.Details, note)
	}
}

func TestChangeCreatedWithoutNoteKeepsAutoDescription(t *testing.T) {
	srv, _, _, opID := reviewTestServer(t)
	projDir := t.TempDir()
	project, err := srv.database.CreateProject("notaproj2", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("nota_collab2", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	auto := "Subir clips/escena3.mov"
	id, err := srv.database.CreatePendingChangeFullWithStagedKey(
		project.ID, collab.ID, "upload", "", "clips/escena3.mov", auto, "inst", "PC", "hash-auto", "",
	)
	if err != nil {
		t.Fatal(err)
	}

	got, err := srv.database.GetPendingChange(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Details != auto {
		t.Fatalf("details = %q, want %q", got.Details, auto)
	}
}

func TestRejectPendingChangePersistsReason(t *testing.T) {
	srv, mux, cookie, opID := reviewTestServer(t)
	projDir := t.TempDir()
	project, err := srv.database.CreateProject("rejectproj2", "", projDir, opID)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := srv.database.CreateUser("reject_note_collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	changeID := seedPendingUpload(t, srv, project, projDir, collab.ID, "mal.mov", "bytes")

	body, _ := json.Marshal(map[string]interface{}{
		"project_id":       project.ID,
		"change_id":        changeID,
		"decision":         "reject",
		"rejection_reason": "falta el clip de audio",
	})
	rec := authed(t, mux, cookie, "POST", "/api/sync/decide", body)
	if rec.Code != 200 {
		t.Fatalf("decide reject = %d (%s)", rec.Code, rec.Body.String())
	}
	ch, err := srv.database.GetPendingChange(changeID)
	if err != nil {
		t.Fatalf("rejected row must be kept: %v", err)
	}
	if ch.Status != "rejected" {
		t.Fatalf("status = %q, want rejected", ch.Status)
	}
	if ch.RejectionReason != "falta el clip de audio" {
		t.Fatalf("rejection_reason = %q, want %q", ch.RejectionReason, "falta el clip de audio")
	}
}
