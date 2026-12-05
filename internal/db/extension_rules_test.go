package db

// Per-extension rules are a project-level policy (D-07/D-08). They must
// survive a restart: the table is created by a migration and the CRUD helpers
// read it back after reopening the same database file.

import (
	"path/filepath"
	"testing"
)

func TestProjectExtensionRulesPersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.db")
	d, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectExtensionRule(1, ".MOV", ExtensionRulePersistent); err != nil {
		t.Fatal(err)
	}
	if err := d.SetProjectExtensionRule(1, "txt", ExtensionRuleInclude); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	d2, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()

	rules, err := d2.GetProjectExtensionRules(1)
	if err != nil {
		t.Fatal(err)
	}
	byExt := map[string]string{}
	for _, r := range rules {
		byExt[r.Ext] = r.Rule
	}
	if byExt[".mov"] != ExtensionRulePersistent {
		t.Fatalf("persistent rule did not survive reopen: %#v", byExt)
	}
	if byExt[".txt"] != ExtensionRuleInclude {
		t.Fatalf("normalized include rule missing after reopen: %#v", byExt)
	}

	if err := d2.DeleteProjectExtensionRule(1, ".mov"); err != nil {
		t.Fatal(err)
	}
	rules, err = d2.GetProjectExtensionRules(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].Ext != ".txt" {
		t.Fatalf("delete did not remove the rule: %#v", rules)
	}
}

func TestProjectExtensionRuleValidation(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	for _, bad := range []string{"", ".", ".a-b", ".toolongextension", "a/b"} {
		if err := d.SetProjectExtensionRule(1, bad, ExtensionRuleInclude); err == nil {
			t.Errorf("extension %q must be rejected", bad)
		}
	}
	if err := d.SetProjectExtensionRule(1, ".mov", "bogus"); err == nil {
		t.Error("unknown rule must be rejected")
	}
	if err := d.SetProjectExtensionRule(0, ".mov", ExtensionRuleInclude); err == nil {
		t.Error("invalid project id must be rejected")
	}
	if err := d.DeleteProjectExtensionRule(1, "bad ext"); err == nil {
		t.Error("invalid extension must be rejected on delete too")
	}
}
