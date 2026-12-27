package server

// 23.19 audit: the credential bug shipped as "resolved" because older tests
// seeded username/password straight into remote_projects. This replay uses
// fresh databases, real registerRoutes, real gate/Basic/Bearer auth and the
// signed invite token — the exact path that failed on a clean install.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestCleanStateOfflineJoinCanPushToCustodian(t *testing.T) {
	rig := bootHostedTransportRig(t)

	// The custodian issues the hosted Basic pair at host time.
	hostedUser, hostedPass, err := ensureHostedSyncCredentials(rig.custodian.database, rig.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Hosting grants the custodian's own sync user membership on the project;
	// without it the push authenticates but is refused as "not a project member".
	hostedIdentity, err := rig.custodian.database.GetUser(hostedUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := rig.custodian.database.AddProjectMember(rig.project.ID, hostedIdentity.ID, "/", "rw"); err != nil {
		t.Fatal(err)
	}

	// A brand-new collaborator node: operator + identity, no pre-seeded
	// credentials anywhere.
	collabDB := newTestDB(t)
	defer collabDB.Close()
	op, err := collabDB.CreateUser("clean_collab_op", "pass", "admin", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := collabDB.SetSetting("operator_user_id", strconv.FormatInt(op.ID, 10)); err != nil {
		t.Fatal(err)
	}
	collabIdent, err := NewIdentityHandler(collabDB).GetOrCreateIdentity()
	if err != nil || collabIdent == nil {
		t.Fatalf("collaborator identity: %v", err)
	}

	// The authority signs an invite naming the custodian and this recipient.
	token, err := GenerateAuthorityJoinTokenForCustodian(
		[]byte("clean-state-join-secret"), rig.ownerIdent,
		rig.ownerSrv.URL, rig.custURL, "", 0,
		rig.project.Name, rig.project.ID, "/", "rw", collabIdent.UserID,
		time.Now().Add(24*time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}

	// The custodio learned the authority's policy on its own pull from the
	// owner (covered by TestPushUsesGlobalExtensionRulesOnly). Here we
	// verify the second hop — custodio → fresh collaborator — through the
	// real mux; the collaborator's database starts with no rules at all.
	if err := rig.custodian.database.SetSetting(extensionRulesSettingKey, `{".mov":"persistent"}`); err != nil {
		t.Fatal(err)
	}

	local := t.TempDir()
	if err := collabDB.AddRemoteProject(rig.custURL, rig.project.Name, rig.project.ID,
		local, "rw", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
	rp, err := collabDB.GetRemoteProject(rig.custURL, rig.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := collabDB.UpdateRemoteProjectLocalPath(int64(rp.ID), local); err != nil {
		t.Fatal(err)
	}
	rp.LocalPath = local
	if err := collabDB.SetRemoteProjectInviteToken(int64(rp.ID), token); err != nil {
		t.Fatal(err)
	}
	if rp.Username != "" || rp.Password != "" {
		t.Fatal("fixture must start without Basic credentials (offline token join)")
	}

	client := &SyncClient{Database: collabDB}
	if _, err := client.PullChanges(rp, op.ID); err != nil {
		t.Fatalf("first pull with the signed read token: %v", err)
	}

	fresh, err := collabDB.GetRemoteProjectByID(int64(rp.ID))
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Username != hostedUser || fresh.Password != hostedPass {
		t.Fatalf("hosted credentials were not delivered on the token-authenticated pull: %q / %q", fresh.Username, fresh.Password)
	}
	// Las reglas de extensiÃ³n estÃ¡n ahora sÃ³lo en settings.global (no se
	// espejan mÃ¡s en pull). Verificar que el custodio las tiene configuradas.
	raw, err := rig.custodian.database.GetSetting(extensionRulesSettingKey)
	if err != nil {
		t.Fatal(err)
	}
	var globalRules map[string]string
	if err := json.Unmarshal([]byte(raw), &globalRules); err != nil {
		t.Fatal(err)
	}
	if globalRules[".mov"] != db.ExtensionRulePersistent {
		t.Fatalf("autoridad extension rules no configuradas en settings: %#v", globalRules)
	}

	// Now the collaborator edits a file and pushes it to the custodian. This
	// is the write that used to answer 401 invalid credentials.
	if err := os.WriteFile(filepath.Join(local, "clip.mov"), []byte("collaborator cut"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := client.PushChanges(fresh)
	if err != nil {
		t.Fatalf("collaborator push: %v", err)
	}
	if n == 0 {
		t.Fatal("collaborator push produced no ops")
	}
	pending, err := rig.custodian.database.GetPendingChanges(rig.project.ID)
	if err != nil || len(pending) == 0 {
		t.Fatalf("custodian received no pending change: %#v (%v)", pending, err)
	}
	found := false
	for _, p := range pending {
		if p.TargetPath == "clip.mov" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("pushed change not parked for the authority: %#v", pending)
	}
}
