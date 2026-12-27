package db

import "testing"

func TestCollaboratorRulesCRUD(t *testing.T) {
	d := testDB(t)
	defer d.Close()

	owner, err := d.CreateUser("owner", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	collab, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}
	project, err := d.CreateProject("p", "", "", owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	if err := d.SetCollaboratorRule(project.ID, collab.ID, CollaboratorRuleDenyExt, "prproj"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetCollaboratorRule(project.ID, collab.ID, CollaboratorRuleDenyFolder, "footage/raw"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetCollaboratorRule(project.ID, collab.ID, CollaboratorRuleMaxSizeBytes, "1048576"); err != nil {
		t.Fatal(err)
	}

	rules, err := d.GetCollaboratorRules(project.ID, collab.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("expected 3 rules, got %d: %#v", len(rules), rules)
	}

	all, err := d.ListProjectCollaboratorRules(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 listed rules, got %d", len(all))
	}

	if err := d.DeleteCollaboratorRule(project.ID, rules[0].ID); err != nil {
		t.Fatal(err)
	}
	rules2, _ := d.GetCollaboratorRules(project.ID, collab.ID)
	if len(rules2) != 2 {
		t.Fatalf("expected 2 rules after delete, got %d", len(rules2))
	}
}
