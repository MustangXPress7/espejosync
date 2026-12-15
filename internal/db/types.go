package db

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type User struct {
	ID           int64          `json:"id"`
	Username     string         `json:"username"`
	DisplayName  sql.NullString `json:"display_name,omitempty"`
	VisibleName  string         `json:"visible_name,omitempty"` // COALESCE(display_name, username)
	PasswordHash string         `json:"-"`
	Role         string         `json:"role"`
	ServerAdmin  bool           `json:"server_admin"`
	Confirmed    bool           `json:"confirmed"`
	QuotaBytes   int64          `json:"quota_bytes"`
	CreatedAt    time.Time      `json:"created_at"`
}

type Project struct {
	ID           int64         `json:"id"`
	GlobalID     string        `json:"global_id,omitempty"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	OwnerID      int64         `json:"owner_id"`
	OwnerName    string        `json:"owner_name,omitempty"`
	StoragePath  string        `json:"storage_path,omitempty"`
	BridgeNodeID *int64        `json:"bridge_node_id,omitempty"`
	QuotaBytes   *int64        `json:"quota_bytes,omitempty"`
	StorageMode  string        `json:"storage_mode,omitempty"`
	UsedBytes    int64         `json:"used_bytes,omitempty"`
	LockedUntilSynced bool      `json:"locked_until_synced,omitempty"`
	CreatedAt    time.Time     `json:"created_at"`
	MemberCount  int           `json:"member_count,omitempty"`
	LastPingAt   *time.Time    `json:"last_ping_at,omitempty"`
	PendingCount int           `json:"pending_count,omitempty"`
}

type BridgeQueue struct {
	ID               int64      `json:"id"`
	ProjectID        int64      `json:"project_id"`
	SourceInstanceID string     `json:"source_instance_id"`
	TargetInstanceID string     `json:"target_instance_id"`
	Direction        string     `json:"direction"`
	Payload          string     `json:"payload"`
	Status           string     `json:"status"`
	Attempts         int        `json:"attempts"`
	CreatedAt        time.Time  `json:"created_at"`
	ForwardedAt      *time.Time `json:"forwarded_at,omitempty"`
	ExpiresAt        string     `json:"expires_at,omitempty"`
	NextRetryAt      string     `json:"next_retry_at,omitempty"`
}

type BridgeState struct {
	ProjectID          int64     `json:"project_id"`
	BridgeInstanceID   string    `json:"bridge_instance_id"`
	LastOwnerManifest  string    `json:"last_owner_manifest"`
	LastBridgeManifest string    `json:"last_bridge_manifest"`
	LocalProjectID     int64     `json:"local_project_id,omitempty"`
	RemoteProjectID    int64     `json:"remote_project_id,omitempty"`
	LastSyncAt         *time.Time `json:"last_sync_at,omitempty"`
}

type ProjectMember struct {
	ID          int64  `json:"id"`
	ProjectID   int64  `json:"project_id"`
	UserID      int64  `json:"user_id"`
	Username    string `json:"username,omitempty"`
	DisplayName string `json:"display_name,omitempty"`
	FolderPath  string `json:"folder_path"`
	Access      string `json:"access"`
	// Remote marks a row synthesized from remote_project_members (the
	// membership projected by the custodian/authority grant) instead of a
	// local users row: UserID is 0 and DID carries the member identity.
	// The UI renders name/role but offers no local actions (Enviar/Revocar)
	// for such rows — those need a local user id this row does not have.
	Remote bool   `json:"remote,omitempty"`
	DID    string `json:"did,omitempty"`
}

type RevokeCleanupOptions struct {
	PendingChanges  bool `json:"pending_changes"`
	IncomingChanges bool `json:"incoming_changes"`
	Exclusions      bool `json:"exclusions"`
}

type ProjectInvite struct {
	ID           int64      `json:"id"`
	ProjectID    int64      `json:"project_id"`
	Token        string     `json:"token"`
	CreatedBy    int64      `json:"created_by"`
	TargetUserID *int64     `json:"target_user_id"`
	FolderPath   string     `json:"folder_path"`
	Access       string     `json:"access"`
	ExpiresAt    time.Time  `json:"expires_at"`
	Used         bool       `json:"used"`
	ServerURL    string     `json:"server_url,omitempty"`
	UsedBy       *int64     `json:"used_by,omitempty"`
	UsedAt       *time.Time `json:"used_at,omitempty"`
}

type KnownMember struct {
	UserID       int64      `json:"user_id"`
	Username     string     `json:"username"`
	DisplayName  string     `json:"display_name"`
	ProjectID    int64      `json:"project_id"`
	ProjectName  string     `json:"project_name"`
	LastActivity *time.Time `json:"last_activity,omitempty"`
}

type PendingChange struct {
	ID                int64      `json:"id"`
	ProjectID         int64      `json:"project_id"`
	UserID            int64      `json:"user_id"`
	Username          string     `json:"username,omitempty"`
	Action            string     `json:"action"`
	SourcePath        string     `json:"source_path"`
	TargetPath        string     `json:"target_path"`
	Details           string     `json:"details"`
	Status            string     `json:"status"`
	State             string     `json:"state,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	ReviewedAt        *time.Time `json:"reviewed_at,omitempty"`
	ReviewedBy        int64      `json:"reviewed_by,omitempty"`
	AppliedAt         *time.Time `json:"applied_at,omitempty"`
	AutoRevertAt      *time.Time `json:"auto_revert_at,omitempty"`
	SnapshotPath      string     `json:"snapshot_path,omitempty"`
	SourceInstance    string     `json:"source_instance,omitempty"`
	InstanceName      string     `json:"instance_name,omitempty"`
	ContentHash       string     `json:"-"`
	StagedKey         string     `json:"staged_key,omitempty"`
	AuthorDID         string     `json:"author_did,omitempty"`
	AuthorDisplayName string     `json:"author_display_name,omitempty"`
	RejectionReason   string     `json:"rejection_reason,omitempty"`
	CanExclude        bool       `json:"can_exclude"`
	Conflict          bool       `json:"conflict"`
}

type PersistentResource struct {
	ID           int64     `json:"id"`
	ProjectID    int64     `json:"project_id"`
	ResourcePath string    `json:"resource_path"`
	Kind         string    `json:"kind"`
	AutoSync     bool      `json:"auto_sync"`
	CreatedBy    int64     `json:"created_by"`
	Username     string    `json:"username,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

const (
	PersistentKindOrdinary    = "persistent"
	PersistentKindProjectFile = "project_file"
)

func ValidPersistentKind(kind string) bool {
	return kind == PersistentKindOrdinary || kind == PersistentKindProjectFile
}

type ProjectExclusion struct {
	ID           int64      `json:"id"`
	ProjectID    int64      `json:"project_id"`
	ContentHash  string     `json:"-"`
	ResourcePath string     `json:"resource_path"`
	Reason       string     `json:"reason,omitempty"`
	CreatedBy    int64      `json:"created_by"`
	Username     string     `json:"username,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	RevertedAt   *time.Time `json:"reverted_at,omitempty"`
}

type ProjectExtensionRule struct {
	ProjectID int64  `json:"project_id"`
	Ext       string `json:"ext"`
	Rule      string `json:"rule"`
	Source    string `json:"source,omitempty"`
}

const (
	ExtensionRuleInclude    = "include"
	ExtensionRuleExclude    = "exclude"
	ExtensionRulePersistent = "persistent"
)

func ValidExtensionRule(r string) bool {
	return r == ExtensionRuleInclude || r == ExtensionRuleExclude || r == ExtensionRulePersistent
}

func NormalizeExtensionRuleExt(ext string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(ext))
	if e == "" || e[0] != '.' {
		e = "." + e
	}
	if len(e) < 2 || len(e) > 16 {
		return "", fmt.Errorf("invalid extension")
	}
	for i := 1; i < len(e); i++ {
		c := e[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return "", fmt.Errorf("invalid extension")
		}
	}
	return e, nil
}

type InviteToken struct {
	ID           int64     `json:"id"`
	Token        string    `json:"token"`
	CreatedBy    int64     `json:"created_by"`
	TargetFolder string    `json:"target_folder"`
	ExpiresAt    time.Time `json:"expires_at"`
	Used         bool      `json:"used"`
}

type IncomingShare struct {
	ID          int64     `json:"id"`
	Token       string    `json:"token"`
	FromName    string    `json:"from_name"`
	FromURL     string    `json:"from_url"`
	FromDID     string    `json:"from_did,omitempty"`
	ProjectID   int64     `json:"project_id"`
	ProjectName string    `json:"project_name"`
	FolderPath  string    `json:"folder_path"`
	Access      string    `json:"access"`
	ExpiresAt   time.Time `json:"expires_at"`
	Status      string    `json:"status"`
	LocalPath   string    `json:"local_path"`
	CreatedAt   time.Time `json:"created_at"`
	TcAddr      string    `json:"tc_addr"`
	TcPort      int       `json:"tc_port"`
	Direction   string    `json:"direction"`
	ToDID       string    `json:"to_did,omitempty"`
	LocalUserID int64     `json:"local_user_id,omitempty"`
}

const (
	ShareDirectionIn  = "in"
	ShareDirectionOut = "out"
)

func (s *IncomingShare) IsContactRequest() bool {
	return s != nil && s.ProjectID == 0 && s.ProjectName == "Contacto"
}

type Activity struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name,omitempty"`
	Action      string    `json:"action"`
	Path        string    `json:"path"`
	Details     string    `json:"details"`
	CreatedAt   time.Time `json:"created_at"`
	IsNew       bool      `json:"is_new"`
}

type Contact struct {
	ID           int64  `json:"id"`
	LocalUserID  int64  `json:"local_user_id"`
	RemoteUserID int64  `json:"remote_user_id"`
	DID          string `json:"did,omitempty"`
	DisplayName  string `json:"display_name,omitempty"`
	TailcatAddr  string `json:"tailcat_addr,omitempty"`
	Kind         string `json:"kind,omitempty"`
	ServerURL    string `json:"server_url,omitempty"`
	VerifiedAt   string `json:"verified_at,omitempty"`
	LastSeen   *time.Time `json:"last_seen,omitempty"`
	AddedAt    time.Time  `json:"added_at"`
}

const (
	ContactKindUser  = "user"
	ContactKindServer = "server"
)

func (c *Contact) IsServer() bool {
	return c != nil && c.Kind == ContactKindServer
}

type CollaboratorCredentials struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type ContactSharedProjects struct {
	TheirProjectsWhereICollaborate []Project `json:"their_projects_where_i_collaborate"`
	MyProjectsWhereTheyCollaborate []Project `json:"my_projects_where_they_collaborate"`
}

type ProjectRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type KnownConnection struct {
	UserID         int64        `json:"user_id"`
	Username       string       `json:"username"`
	DisplayName    string       `json:"display_name"`
	LastActivity   *time.Time   `json:"last_activity,omitempty"`
	OriginProjects []ProjectRef `json:"origin_projects"`
	Targets        []ProjectRef `json:"targets"`
}
