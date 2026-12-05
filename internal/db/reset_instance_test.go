package db

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestResetInstanceData verifies the atomic ResetInstanceData contract:
// - remotos, bridge y proyectos alojados del operador se borran
// - log_retention_days desaparece (clave real usada por main.go)
// - server_mode vuelve a 0
// - contactos, usuarios y operator_user_id se conservan
func TestResetInstanceData(t *testing.T) {
	t.Helper()
	d, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("sync_toast_silenced", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("log_retention_days", "45"); err != nil {
		t.Fatal(err)
	}
	if v, err := d.GetSetting("log_retention_days"); err != nil || v != "45" {
		t.Fatalf("log_retention_days no sembrado: %q err=%v", v, err)
	}
	if _, err := d.UpsertContactByDID(op.ID, "did:example:owner", "Owner", "tc", "http://x"); err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "hosted")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("hosted", "", projDir, op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, op.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://x", "remote", 42, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	// Dependiente de remotos: parking (incoming_changes) -> local_backups.
	icID, err := d.CreateIncomingChange(1, "pull", "fichero.txt", "fichero.txt", 10, 1, "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateLocalBackup(1, "fichero.txt", ".espejosync/backup/fichero.bak", "proyecto", "overwrite", 10, &icID); err != nil {
		t.Fatal(err)
	}
	// bridge_state con alcance remoto (remote_project_id = 1).
	if err := d.SetBridgeStateRemote(&BridgeState{
		ProjectID:          1,
		BridgeInstanceID:   "inst-remote",
		RemoteProjectID:    1,
		LastOwnerManifest:  "om",
		LastBridgeManifest: "bm",
	}); err != nil {
		t.Fatal(err)
	}

	if err := d.ResetInstanceData(op.ID); err != nil {
		t.Fatalf("ResetInstanceData falló: %v", err)
	}

	// Contactos y usuario intactos.
	contacts, err := d.GetContacts(op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) == 0 {
		t.Fatal("contactos no preservados")
	}
	if _, err := d.GetOperatorUserID(); err != nil {
		t.Fatalf("operator_user_id se perdió: %v", err)
	}

	// Todo lo dependiente de remotos a cero.
	var incoming int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'incoming_changes'`).Scan(&incoming); err != nil {
		t.Fatal(err)
	}
	if incoming != 0 {
		t.Fatalf("parking incoming_changes no borrado: %d", incoming)
	}
	if n := countTable(d, "local_backups"); n != 0 {
		t.Fatalf("local_backups no borrado: %d", n)
	}
	if n := countTable(d, "bridge_state"); n != 0 {
		t.Fatalf("bridge_state no borrado: %d", n)
	}
	if n := countTable(d, "remote_projects"); n != 0 {
		t.Fatalf("remote_projects no borrado: %d", n)
	}

	// Proyectos alojados borrados.
	if n := countTable(d, "projects"); n != 0 {
		t.Fatalf("projects no borrado: %d", n)
	}
	if n := countTable(d, "project_members"); n != 0 {
		t.Fatalf("project_members no borrado: %d", n)
	}

	// log_retention_days ya no existe.
	if _, err := d.GetSetting("log_retention_days"); err == nil {
		t.Fatal("log_retention_days sigue existiendo tras el reset")
	}

	// server_mode = 0.
	v, err := d.GetSetting("server_mode")
	if err != nil || v != "0" {
		t.Fatalf("server_mode no es 0: %q err=%v", v, err)
	}
}

// TestResetInstanceDataAtomic verifica que un fallo intermedio revierte TODO
// el reset (ningún borrado parcial): instala un trigger que aborta el borrado
// de proyectos y exige que, tras el error, nada haya cambiado.
func TestResetInstanceDataAtomic(t *testing.T) {
	t.Helper()
	d, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	op, err := d.CreateUser("op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("server_mode", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("log_retention_days", "45"); err != nil {
		t.Fatal(err)
	}
	projDir := filepath.Join(t.TempDir(), "hosted")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	proj, err := d.CreateProject("hosted", "", projDir, op.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.AddProjectMember(proj.ID, op.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRemoteProject("http://x", "remote", 42, "/", "rw", "u", "p", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetBridgeStateRemote(&BridgeState{
		ProjectID:          1,
		BridgeInstanceID:   "inst-remote",
		RemoteProjectID:    1,
		LastOwnerManifest:  "om",
		LastBridgeManifest: "bm",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.UpsertContactByDID(op.ID, "did:example:owner", "Owner", "tc", "http://x"); err != nil {
		t.Fatal(err)
	}

	// Trigger que aborta el borrado de proyectos alojados.
	if _, err := d.conn.Exec(`CREATE TRIGGER abort_projects BEFORE DELETE ON projects BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = d.conn.Exec(`DROP TRIGGER IF EXISTS abort_projects`) }()

	// Ejecutar reset: debe fallar por el trigger.
	if err := d.ResetInstanceData(op.ID); err == nil {
		t.Fatal("esperaba error por trigger ABORT, no falló")
	}

	// Nada cambió: transacción revirtió todo.
	if n := countTable(d, "remote_projects"); n != 1 {
		t.Fatalf("remote_projects cambió tras fallo atómico: %d", n)
	}
	var incomingAfter int
	if err := d.QueryRow(`SELECT COUNT(*) FROM parking WHERE source = 'incoming_changes'`).Scan(&incomingAfter); err != nil {
		t.Fatal(err)
	}
	if incomingAfter != 0 {
		t.Fatalf("parking incoming_changes cambió: %d", incomingAfter)
	}
	if n := countTable(d, "bridge_state"); n != 1 {
		t.Fatalf("bridge_state cambió: %d", n)
	}
	if n := countTable(d, "projects"); n != 1 {
		t.Fatalf("projects cambió: %d", n)
	}
	if n := countTable(d, "project_members"); n != 1 {
		t.Fatalf("project_members cambió: %d", n)
	}
	// server_mode sigue en 1.
	v, err := d.GetSetting("server_mode")
	if err != nil || v != "1" {
		t.Fatalf("server_mode cambió tras fallo atómico: %q err=%v", v, err)
	}
	// log_retention_days sigue presente.
	if _, err := d.GetSetting("log_retention_days"); err != nil {
		t.Fatal("log_retention_days cambió tras fallo atómico")
	}
	// Contactos intactos.
	contacts, err := d.GetContacts(op.ID)
	if err != nil || len(contacts) == 0 {
		t.Fatalf("contactos no preservados: %v err=%v", contacts, err)
	}
}

func countTable(d *Database, table string) int {
	var n int
	if err := d.conn.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", table)).Scan(&n); err != nil {
		panic(err)
	}
	return n
}
