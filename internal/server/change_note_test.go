package server

import "testing"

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
