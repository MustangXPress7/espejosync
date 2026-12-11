package db

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"
)

func (db *Database) GetContacts(localUserID int64) ([]Contact, error) {
	rows, err := db.conn.Query(
		`SELECT id, local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, verified_at, kind, last_seen, added_at
		 FROM contacts WHERE local_user_id = ? ORDER BY added_at DESC`,
		localUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contacts []Contact
	for rows.Next() {
		var c Contact
		var did sql.NullString
		var serverURL sql.NullString
		var verifiedAt sql.NullString
		var kind sql.NullString
		var lastSeen sql.NullTime
		if err := rows.Scan(&c.ID, &c.LocalUserID, &c.RemoteUserID, &did, &c.DisplayName, &c.TailcatAddr, &serverURL, &verifiedAt, &kind, &lastSeen, &c.AddedAt); err != nil {
			continue
		}
		if did.Valid {
			c.DID = did.String
		}
		if serverURL.Valid {
			c.ServerURL = serverURL.String
		}
		if verifiedAt.Valid {
			c.VerifiedAt = verifiedAt.String
		}
		if kind.Valid {
			c.Kind = kind.String
		}
		if c.Kind == "" {
			c.Kind = ContactKindUser
		}
		if lastSeen.Valid {
			c.LastSeen = &lastSeen.Time
		}
		contacts = append(contacts, c)
	}
	if contacts == nil {
		contacts = []Contact{}
	}
	return contacts, nil
}

var collabUsernameRe = regexp.MustCompile(`^collab_\d+_\d+$`)

func IsUsernameShaped(s string) bool {
	return s == "operator" || collabUsernameRe.MatchString(s)
}

func isUsernameShaped(s string) bool {
	return IsUsernameShaped(s)
}

var ErrContactNameRejected = fmt.Errorf("display name rejected: DID or machine shape")

func RejectsDisplayNameShape(name string) bool {
	n := strings.TrimSpace(name)
	return n != "" && (IsDIDShape(n) || IsUsernameShaped(n))
}

func effectiveDisplayName(stored, incoming string) string {
	if incoming == "" {
		return ""
	}
	if isUsernameShaped(incoming) || IsDIDShape(incoming) {
		return ""
	}
	if stored == "" {
		return incoming
	}
	return incoming
}

// guardedDisplayName reads the stored display name for one contact row (by
// integer pair, or by DID when did != "") and resolves the incoming value
// through the D-06 matrix. A missing row counts as empty-stored.
func (db *Database) guardedDisplayName(localUserID, remoteUserID int64, did, incoming string) string {
	var stored sql.NullString
	if did != "" {
		_ = db.conn.QueryRow(
			`SELECT display_name FROM contacts WHERE local_user_id = ? AND did = ?`,
			localUserID, did,
		).Scan(&stored)
	} else {
		_ = db.conn.QueryRow(
			`SELECT display_name FROM contacts WHERE local_user_id = ? AND remote_user_id = ?`,
			localUserID, remoteUserID,
		).Scan(&stored)
	}
	return effectiveDisplayName(stored.String, incoming)
}

func (db *Database) UpsertContact(localUserID, remoteUserID int64, displayName, tailcatAddr, serverURL string) (int64, error) {
	result, err := db.conn.Exec(
		`INSERT INTO contacts (local_user_id, remote_user_id, display_name, tailcat_addr, server_url, last_seen)
		 VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(local_user_id, remote_user_id) DO UPDATE SET
		 display_name = COALESCE(NULLIF(excluded.display_name, ''), contacts.display_name),
		 tailcat_addr = COALESCE(NULLIF(excluded.tailcat_addr, ''), contacts.tailcat_addr),
		 server_url = COALESCE(NULLIF(excluded.server_url, ''), contacts.server_url),
		 last_seen = CURRENT_TIMESTAMP`,
		localUserID, remoteUserID, db.guardedDisplayName(localUserID, remoteUserID, "", displayName), tailcatAddr, serverURL,
	)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	if id == 0 {
		err = db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND remote_user_id = ?`,
			localUserID, remoteUserID,
		).Scan(&id)
	}
	return id, err
}

func (db *Database) UpsertContactByDID(localUserID int64, did, displayName, tailcatAddr, serverURL string) (int64, error) {
	if did == "" {
		return 0, fmt.Errorf("UpsertContactByDID requires a non-empty DID")
	}
	var placeholder int64
	if err := db.conn.QueryRow(
		`SELECT COALESCE(MIN(remote_user_id), 0) - 1 FROM contacts WHERE local_user_id = ?`,
		localUserID,
	).Scan(&placeholder); err != nil {
		return 0, err
	}
	result, err := db.conn.Exec(
		`INSERT INTO contacts (local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, last_seen)
		 VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(local_user_id, did) WHERE did <> '' DO UPDATE SET
		 display_name = COALESCE(NULLIF(excluded.display_name, ''), contacts.display_name),
		 tailcat_addr = COALESCE(NULLIF(excluded.tailcat_addr, ''), contacts.tailcat_addr),
		 server_url = COALESCE(NULLIF(excluded.server_url, ''), contacts.server_url),
		 last_seen = CURRENT_TIMESTAMP`,
		localUserID, placeholder, did, db.guardedDisplayName(localUserID, 0, did, displayName), tailcatAddr, serverURL,
	)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	if id == 0 {
		err = db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND did = ?`,
			localUserID, did,
		).Scan(&id)
	}
	return id, err
}

func IsDIDShape(s string) bool {
	const prefix = "did:ed25519:"
	return len(s) > len(prefix) && strings.HasPrefix(s, prefix)
}

func (db *Database) UpsertContactDIDFirst(localUserID, remoteUserID int64, did, displayName, tailcatAddr, serverURL string) (int64, error) {
	if did != "" {
		var id, storedRemote int64
		var storedName sql.NullString
		err := db.conn.QueryRow(
			`SELECT id, remote_user_id, display_name FROM contacts WHERE local_user_id = ? AND did = ?`,
			localUserID, did,
		).Scan(&id, &storedRemote, &storedName)
		if err == nil {
			_, err = db.conn.Exec(
				`UPDATE contacts SET
				 display_name = COALESCE(NULLIF(?, ''), display_name),
				 tailcat_addr = COALESCE(NULLIF(?, ''), tailcat_addr),
				 server_url = COALESCE(NULLIF(?, ''), server_url),
				 remote_user_id = CASE WHEN remote_user_id <= 0 AND ? > 0 THEN ? ELSE remote_user_id END,
				 last_seen = CURRENT_TIMESTAMP
				 WHERE id = ?`,
				effectiveDisplayName(storedName.String, displayName), tailcatAddr, serverURL, remoteUserID, remoteUserID, id,
			)
			if err != nil {
				return 0, err
			}
			return id, nil
		}
		if err != sql.ErrNoRows {
			return 0, err
		}
	}
	id, err := db.UpsertContact(localUserID, remoteUserID, displayName, tailcatAddr, serverURL)
	if err != nil {
		return 0, err
	}
	if did != "" {
		if err := db.BindContactDID(localUserID, remoteUserID, did); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func (db *Database) BindContactDID(localUserID, remoteUserID int64, did string) error {
	if did == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET did = ? WHERE local_user_id = ? AND remote_user_id = ? AND COALESCE(did, '') = ''`,
		did, localUserID, remoteUserID,
	)
	return err
}

func (db *Database) GetContactByDID(localUserID int64, did string) (*Contact, error) {
	if did == "" {
		return nil, nil
	}
	var c Contact
	var didVal sql.NullString
	var serverURL sql.NullString
	var verifiedAt sql.NullString
	var kindVal sql.NullString
	var lastSeen sql.NullTime
	err := db.conn.QueryRow(
		`SELECT id, local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, verified_at, kind, last_seen, added_at
		 FROM contacts WHERE local_user_id = ? AND did = ?`,
		localUserID, did,
	).Scan(&c.ID, &c.LocalUserID, &c.RemoteUserID, &didVal, &c.DisplayName, &c.TailcatAddr, &serverURL, &verifiedAt, &kindVal, &lastSeen, &c.AddedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if didVal.Valid {
		c.DID = didVal.String
	}
	if serverURL.Valid {
		c.ServerURL = serverURL.String
	}
	if verifiedAt.Valid {
		c.VerifiedAt = verifiedAt.String
	}
	if kindVal.Valid && kindVal.String != "" {
		c.Kind = kindVal.String
	} else {
		c.Kind = ContactKindUser
	}
	if lastSeen.Valid {
		c.LastSeen = &lastSeen.Time
	}
	return &c, nil
}

func (db *Database) GetContactByID(contactID, localUserID int64) (*Contact, error) {
	var c Contact
	var didVal sql.NullString
	var serverURL sql.NullString
	var verifiedAt sql.NullString
	var kindVal sql.NullString
	var lastSeen sql.NullTime
	err := db.conn.QueryRow(
		`SELECT id, local_user_id, remote_user_id, did, display_name, tailcat_addr, server_url, verified_at, kind, last_seen, added_at
		 FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	).Scan(&c.ID, &c.LocalUserID, &c.RemoteUserID, &didVal, &c.DisplayName, &c.TailcatAddr, &serverURL, &verifiedAt, &kindVal, &lastSeen, &c.AddedAt)
	if err == sql.ErrNoRows {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if didVal.Valid {
		c.DID = didVal.String
	}
	if serverURL.Valid {
		c.ServerURL = serverURL.String
	}
	if verifiedAt.Valid {
		c.VerifiedAt = verifiedAt.String
	}
	if kindVal.Valid && kindVal.String != "" {
		c.Kind = kindVal.String
	} else {
		c.Kind = ContactKindUser
	}
	if lastSeen.Valid {
		c.LastSeen = &lastSeen.Time
	}
	return &c, nil
}

func (db *Database) ResolveDIDLiveIdentity(localUserID int64, did string) (remoteUserID int64, tailcatAddr, serverURL string, liveMember bool, err error) {
	if did == "" {
		return 0, "", "", false, nil
	}
	var storedRemote int64
	var tailcat, server sql.NullString
	qerr := db.conn.QueryRow(
		`SELECT remote_user_id, tailcat_addr, server_url FROM contacts WHERE local_user_id = ? AND did = ?`,
		localUserID, did,
	).Scan(&storedRemote, &tailcat, &server)
	if qerr == sql.ErrNoRows {
		return 0, "", "", false, nil
	}
	if qerr != nil {
		return 0, "", "", false, qerr
	}
	if storedRemote <= 0 {
		return 0, tailcat.String, server.String, false, nil
	}
	var one int
	merr := db.conn.QueryRow(
		`SELECT 1 FROM project_members pm JOIN projects p ON p.id = pm.project_id
		 WHERE p.owner_id = ? AND pm.user_id = ? LIMIT 1`,
		localUserID, storedRemote,
	).Scan(&one)
	switch {
	case merr == nil:
		return storedRemote, tailcat.String, server.String, true, nil
	case merr == sql.ErrNoRows:
		return storedRemote, tailcat.String, server.String, false, nil
	default:
		return storedRemote, tailcat.String, server.String, false, merr
	}
}

func (db *Database) MergeStrandedContactIntoDID(localUserID, remoteUserID int64, did string) (int64, bool, error) {
	if !IsDIDShape(did) {
		return 0, false, nil
	}
	var survivorID, survivorRemote int64
	var survivorName, survivorTailcat, survivorURL sql.NullString
	err := db.conn.QueryRow(
		`SELECT id, display_name, tailcat_addr, server_url, remote_user_id FROM contacts WHERE local_user_id = ? AND did = ?`,
		localUserID, did,
	).Scan(&survivorID, &survivorName, &survivorTailcat, &survivorURL, &survivorRemote)
	if err == sql.ErrNoRows {
		if berr := db.BindContactDID(localUserID, remoteUserID, did); berr != nil {
			return 0, false, berr
		}
		var id int64
		if qerr := db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND remote_user_id = ?`,
			localUserID, remoteUserID,
		).Scan(&id); qerr != nil {
			return 0, false, nil
		}
		return id, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var orphanID int64
	var orphanName, orphanTailcat, orphanURL sql.NullString
	err = db.conn.QueryRow(
		`SELECT id, display_name, tailcat_addr, server_url FROM contacts
		 WHERE local_user_id = ? AND remote_user_id = ? AND COALESCE(did, '') = ''`,
		localUserID, remoteUserID,
	).Scan(&orphanID, &orphanName, &orphanTailcat, &orphanURL)
	if err == sql.ErrNoRows {
		return survivorID, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if orphanID == survivorID {
		return survivorID, false, nil
	}
	keptName := effectiveDisplayName(survivorName.String, orphanName.String)
	if _, err := db.conn.Exec(
		`UPDATE contacts SET
		 display_name = COALESCE(NULLIF(?, ''), display_name),
		 tailcat_addr = CASE WHEN COALESCE(tailcat_addr, '') = '' THEN ? ELSE tailcat_addr END,
		 server_url = CASE WHEN COALESCE(server_url, '') = '' THEN ? ELSE server_url END,
		 last_seen = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		keptName, orphanTailcat.String, orphanURL.String, survivorID,
	); err != nil {
		return 0, false, err
	}
	if _, err := db.conn.Exec(`DELETE FROM contacts WHERE id = ?`, orphanID); err != nil {
		return 0, false, err
	}
	if survivorRemote <= 0 && remoteUserID > 0 {
		if _, err := db.conn.Exec(
			`UPDATE contacts SET remote_user_id = ? WHERE id = ?`,
			remoteUserID, survivorID,
		); err != nil {
			return 0, false, err
		}
	}
	keptPath := survivorName.String
	if keptPath == "" {
		keptPath = did
	}
	_ = db.LogActivity(localUserID, "contact_merged", keptPath,
		fmt.Sprintf("Contacto unificado por DID: la fila huerfana %d se unio a la fila %d.", orphanID, survivorID))
	return survivorID, true, nil
}

func (db *Database) MarkContactKind(localUserID int64, did, kind string) error {
	if kind != ContactKindServer && kind != ContactKindUser {
		return fmt.Errorf("invalid contact kind %q", kind)
	}
	if did == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET kind = ? WHERE local_user_id = ? AND did = ?`,
		kind, localUserID, did,
	)
	return err
}

func (db *Database) MarkContactVerified(localUserID int64, did string) error {
	if did == "" {
		return nil
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET verified_at = CURRENT_TIMESTAMP
		 WHERE local_user_id = ? AND did = ? AND COALESCE(verified_at, '') = ''`,
		localUserID, did,
	)
	return err
}

func contactHasColumn(conn *sql.DB, column string) bool {
	rows, err := conn.Query(`PRAGMA table_info(contacts)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false
		}
		if name == column {
			return true
		}
	}
	return false
}

func (db *Database) MergeDuplicateContactsByDID() error {
	var hasContacts int
	if err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'contacts'`,
	).Scan(&hasContacts); err != nil || hasContacts == 0 {
		return err
	}
	groups, err := db.conn.Query(
		`SELECT local_user_id, did FROM contacts
		 WHERE COALESCE(did, '') <> ''
		 GROUP BY local_user_id, did HAVING COUNT(*) > 1`,
	)
	if err != nil {
		return nil
	}
	defer groups.Close()

	type groupKey struct {
		localUserID int64
		did         string
	}
	var dupes []groupKey
	for groups.Next() {
		var g groupKey
		if err := groups.Scan(&g.localUserID, &g.did); err != nil {
			continue
		}
		dupes = append(dupes, g)
	}
	groups.Close()

	hasServerURL := contactHasColumn(db.conn, "server_url")

	for _, g := range dupes {
		var keeperID int64
		if err := db.conn.QueryRow(
			`SELECT id FROM contacts WHERE local_user_id = ? AND did = ?
			 ORDER BY COALESCE(added_at, '9999-12-31') ASC, id ASC LIMIT 1`,
			g.localUserID, g.did,
		).Scan(&keeperID); err != nil {
			continue
		}
		var tailcatAddr sql.NullString
		if err := db.conn.QueryRow(
			`SELECT tailcat_addr FROM contacts WHERE local_user_id = ? AND did = ?
			 AND COALESCE(tailcat_addr, '') <> ''
			 ORDER BY last_seen DESC, added_at DESC, id DESC LIMIT 1`,
			g.localUserID, g.did,
		).Scan(&tailcatAddr); err != nil && err != sql.ErrNoRows {
			return err
		}
		var serverURL sql.NullString
		if hasServerURL {
			if err := db.conn.QueryRow(
				`SELECT server_url FROM contacts WHERE local_user_id = ? AND did = ?
				 AND COALESCE(server_url, '') <> ''
				 ORDER BY last_seen DESC, added_at DESC, id DESC LIMIT 1`,
				g.localUserID, g.did,
			).Scan(&serverURL); err != nil && err != sql.ErrNoRows {
				return err
			}
		}
		var displayName sql.NullString
		if err := db.conn.QueryRow(
			`SELECT display_name FROM contacts WHERE local_user_id = ? AND did = ?
			 AND COALESCE(display_name, '') <> ''
			 ORDER BY last_seen DESC, added_at DESC, id DESC LIMIT 1`,
			g.localUserID, g.did,
		).Scan(&displayName); err != nil && err != sql.ErrNoRows {
			return err
		}
		var maxLastSeen interface{}
		if err := db.conn.QueryRow(
			`SELECT MAX(last_seen) FROM contacts WHERE local_user_id = ? AND did = ?`,
			g.localUserID, g.did,
		).Scan(&maxLastSeen); err != nil {
			return err
		}
		var minAddedAt interface{}
		if err := db.conn.QueryRow(
			`SELECT MIN(added_at) FROM contacts WHERE local_user_id = ? AND did = ?`,
			g.localUserID, g.did,
		).Scan(&minAddedAt); err != nil {
			return err
		}
		if hasServerURL {
			if _, err := db.conn.Exec(
				`UPDATE contacts SET tailcat_addr = ?, server_url = ?, display_name = ?, last_seen = ?, added_at = ?
				 WHERE id = ?`,
				tailcatAddr, serverURL, displayName, maxLastSeen, minAddedAt, keeperID,
			); err != nil {
				return err
			}
		} else if _, err := db.conn.Exec(
			`UPDATE contacts SET tailcat_addr = ?, display_name = ?, last_seen = ?, added_at = ?
			 WHERE id = ?`,
			tailcatAddr, displayName, maxLastSeen, minAddedAt, keeperID,
		); err != nil {
			return err
		}
		if _, err := db.conn.Exec(
			`DELETE FROM contacts WHERE local_user_id = ? AND did = ? AND id <> ?`,
			g.localUserID, g.did, keeperID,
		); err != nil {
			return err
		}
	}
	return nil
}

func (db *Database) UpdateContactTailcat(localUserID, remoteUserID int64, tailcatAddr string) error {
	_, err := db.conn.Exec(
		`UPDATE contacts SET tailcat_addr = ?, last_seen = CURRENT_TIMESTAMP WHERE local_user_id = ? AND remote_user_id = ?`,
		tailcatAddr, localUserID, remoteUserID,
	)
	return err
}

func (db *Database) UpdateContactName(localUserID, contactID int64, displayName string) error {
	if RejectsDisplayNameShape(displayName) {
		return ErrContactNameRejected
	}
	_, err := db.conn.Exec(
		`UPDATE contacts SET display_name = ? WHERE id = ? AND local_user_id = ?`,
		displayName, contactID, localUserID,
	)
	return err
}

func (db *Database) DeleteContact(localUserID, contactID int64) error {
	_, err := db.conn.Exec(
		`DELETE FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	)
	return err
}

var ErrContactNotFound = fmt.Errorf("contact not found")

type ContactDeleteReport struct {
	RemoteProjectsRevoked int    `json:"remote_projects_revoked"`
	MembersRevoked        int    `json:"members_revoked"`
	InvitesCancelled      int    `json:"invites_cancelled"`
	ContactDID            string `json:"-"`
}

func (db *Database) DeleteContactWithCleanup(localUserID, contactID int64) (*ContactDeleteReport, error) {
	tx, err := db.conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var remoteUserID int64
	var did, tailcatAddr, serverURL string
	err = tx.QueryRow(
		`SELECT remote_user_id, COALESCE(did, ''), COALESCE(tailcat_addr, ''), COALESCE(server_url, '')
		 FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	).Scan(&remoteUserID, &did, &tailcatAddr, &serverURL)
	if err == sql.ErrNoRows {
		return nil, ErrContactNotFound
	}
	if err != nil {
		return nil, err
	}

	report := &ContactDeleteReport{ContactDID: did}

	hostFallback := ""
	if serverURL != "" {
		hostFallback = extractHostFromURL(serverURL)
	}

	rows, err := tx.Query(`SELECT id, COALESCE(server_url, ''), COALESCE(tailcat_addr, '') FROM remote_projects WHERE revoked_at IS NULL`)
	if err != nil {
		return nil, err
	}
	type activeRemote struct {
		id          int64
		serverURL   string
		tailcatAddr string
	}
	var matches []activeRemote
	for rows.Next() {
		var r activeRemote
		if err := rows.Scan(&r.id, &r.serverURL, &r.tailcatAddr); err != nil {
			rows.Close()
			return nil, err
		}
		tailcatMatch := tailcatAddr != "" && r.tailcatAddr == tailcatAddr
		hostMatch := hostFallback != "" && extractHostFromURL(r.serverURL) == hostFallback
		if tailcatMatch || hostMatch {
			matches = append(matches, r)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for _, m := range matches {
		if err := db.MarkRemoteProjectRevoked(m.id, tx); err != nil {
			return nil, err
		}
		report.RemoteProjectsRevoked++
	}

	ownerRows, err := tx.Query(
		`SELECT pm.project_id FROM project_members pm
		 JOIN projects p ON p.id = pm.project_id
		 WHERE p.owner_id = ? AND pm.user_id = ?`,
		localUserID, remoteUserID,
	)
	if err != nil {
		return nil, err
	}
	var ownedProjectIDs []int64
	for ownerRows.Next() {
		var pid int64
		if err := ownerRows.Scan(&pid); err != nil {
			ownerRows.Close()
			return nil, err
		}
		ownedProjectIDs = append(ownedProjectIDs, pid)
	}
	if err := ownerRows.Err(); err != nil {
		ownerRows.Close()
		return nil, err
	}
	ownerRows.Close()
	for _, pid := range ownedProjectIDs {
		if err := db.RemoveProjectMember(pid, remoteUserID, &RevokeCleanupOptions{PendingChanges: true}, tx); err != nil {
			return nil, err
		}
		report.MembersRevoked++
	}

	if remoteUserID > 0 {
		res, err := tx.Exec(`DELETE FROM project_invites WHERE target_user_id = ? AND used = 0`, remoteUserID)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err == nil {
			report.InvitesCancelled += int(n)
		}
	}
	if hostFallback != "" {
		shareRows, err := tx.Query(`SELECT id, COALESCE(from_url, '') FROM incoming_shares WHERE status = 'pending'`)
		if err != nil {
			return nil, err
		}
		var shareIDs []int64
		for shareRows.Next() {
			var id int64
			var fromURL string
			if err := shareRows.Scan(&id, &fromURL); err != nil {
				shareRows.Close()
				return nil, err
			}
			if extractHostFromURL(fromURL) == hostFallback {
				shareIDs = append(shareIDs, id)
			}
		}
		if err := shareRows.Err(); err != nil {
			shareRows.Close()
			return nil, err
		}
		shareRows.Close()
		for _, id := range shareIDs {
			if _, err := tx.Exec(`UPDATE incoming_shares SET status = 'cancelled' WHERE id = ?`, id); err != nil {
				return nil, err
			}
			report.InvitesCancelled++
		}
	}

	res, err := tx.Exec(`DELETE FROM contacts WHERE id = ? AND local_user_id = ?`, contactID, localUserID)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return nil, ErrContactNotFound
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return report, nil
}

// extractHostFromURL extracts the host from a URL string for display purposes.
// e.g., "https://example.com:8080/path" -> "example.com:8080"
func extractHostFromURL(urlStr string) string {
	if urlStr == "" {
		return "unknown"
	}
	urlStr = strings.TrimPrefix(urlStr, "http://")
	urlStr = strings.TrimPrefix(urlStr, "https://")
	if idx := strings.Index(urlStr, "/"); idx >= 0 {
		urlStr = urlStr[:idx]
	}
	return urlStr
}

// parseTimeOrZero parses a time string in RFC3339 format, returns zero time on error.
func parseTimeOrZero(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// scanSharedLocalProject scans the canonical local-project column list shared
// by every direction of GetContactSharedProjects. A scan error skips the row.
func scanSharedLocalProject(rows *sql.Rows) (Project, bool) {
	var p Project
	var quota sql.NullInt64
	var lastPing sql.NullTime
	if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.OwnerName, &p.StoragePath, &quota, &p.StorageMode, &p.CreatedAt, &lastPing, &p.MemberCount, &p.PendingCount); err != nil {
		return Project{}, false
	}
	if quota.Valid {
		q := quota.Int64
		p.QuotaBytes = &q
	}
	if lastPing.Valid {
		p.LastPingAt = &lastPing.Time
	}
	return p, true
}

// GetContactSharedProjects returns the projects shared with a contact from all
// perspectives. localUserID = the user on this instance; contactID = the
// contact's local ID (not remote_user_id).
//
// 23.19-09: besides the two historical directions it resolves the collaborator
// view (local user is an approved member and the contact also participates, by
// DID or remote user id) and, for a server contact, the hosted projects with a
// valid grant. Dedup identity is project + DID/tailcat_addr — never server_url
// (D-09). No new storage_path or absolute path leaves this function.
func (db *Database) GetContactSharedProjects(localUserID, contactID int64) (*ContactSharedProjects, error) {
	// Contact identity: DID drives the collaborator join, kind selects the
	// hosted-project view, tailcat_addr matches remote rows. COALESCE keeps the
	// scan tolerant of legacy NULLs.
	var remoteUserID int64
	var tailcatAddr, serverURL, did, kind string
	err := db.conn.QueryRow(
		`SELECT remote_user_id, COALESCE(tailcat_addr,''), COALESCE(server_url,''), COALESCE(did,''), COALESCE(kind,'user')
		 FROM contacts WHERE id = ? AND local_user_id = ?`,
		contactID, localUserID,
	).Scan(&remoteUserID, &tailcatAddr, &serverURL, &did, &kind)
	if err != nil {
		return nil, err
	}

	result := &ContactSharedProjects{
		TheirProjectsWhereICollaborate: []Project{},
		MyProjectsWhereTheyCollaborate: []Project{},
	}

	// Dedup by project + identity (DID/tailcat_addr), never server_url. Local
	// and remote ids live in separate namespaces, hence the prefixes.
	seenLocal := make(map[string]struct{})
	seenRemote := make(map[string]struct{})
	addMine := func(p Project) {
		key := fmt.Sprintf("local:%d|%s", p.ID, did)
		if _, ok := seenLocal[key]; ok {
			return
		}
		seenLocal[key] = struct{}{}
		result.MyProjectsWhereTheyCollaborate = append(result.MyProjectsWhereTheyCollaborate, p)
	}
	addTheirs := func(p Project, identity string) {
		key := fmt.Sprintf("remote:%d|%s", p.ID, identity)
		if _, ok := seenRemote[key]; ok {
			return
		}
		seenRemote[key] = struct{}{}
		result.TheirProjectsWhereICollaborate = append(result.TheirProjectsWhereICollaborate, p)
	}

	// 1. My projects where they collaborate: projects I own where contact.remote_user_id is a member.
	rows, err := db.conn.Query(
		`SELECT p.id, p.name, p.description, p.owner_id, COALESCE(u.display_name, u.username), p.storage_path, p.quota_bytes, p.storage_mode, p.created_at, p.last_ping_at,
		 (SELECT COUNT(*) FROM project_members WHERE project_id = p.id) as member_count,
		 (SELECT COUNT(*) FROM parking WHERE source = 'pending_changes' AND project_id = p.id AND raw_status = 'pending') as pending_count
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 JOIN project_members pm ON pm.project_id = p.id
		 WHERE p.owner_id = ? AND pm.user_id = ?
		 ORDER BY p.created_at DESC`,
		localUserID, remoteUserID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		if p, ok := scanSharedLocalProject(rows); ok {
			addMine(p)
		}
	}

	// 1b. 23.19-09 collaborator perspective: projects where the LOCAL user is
	// an approved member and the contact also participates.
	collabRows, err := db.conn.Query(
		`SELECT p.id, p.name, p.description, p.owner_id, COALESCE(u.display_name, u.username), p.storage_path, p.quota_bytes, p.storage_mode, p.created_at, p.last_ping_at,
		 (SELECT COUNT(*) FROM project_members WHERE project_id = p.id) as member_count,
		 (SELECT COUNT(*) FROM parking WHERE source = 'pending_changes' AND project_id = p.id AND raw_status = 'pending') as pending_count
		 FROM projects p
		 JOIN users u ON p.owner_id = u.id
		 JOIN project_members mine ON mine.project_id = p.id AND mine.user_id = ?
		 WHERE p.owner_id = ?
		    OR EXISTS (SELECT 1 FROM project_members theirs WHERE theirs.project_id = p.id AND theirs.user_id = ?)
		    OR (? <> '' AND EXISTS (SELECT 1 FROM remote_project_members rpm
		         WHERE rpm.project_id = p.id AND rpm.did = ? AND rpm.status = 'approved'))
		 ORDER BY p.created_at DESC`,
		localUserID, remoteUserID, remoteUserID, did, did,
	)
	if err != nil {
		return nil, err
	}
	defer collabRows.Close()
	for collabRows.Next() {
		if p, ok := scanSharedLocalProject(collabRows); ok {
			addTheirs(p, did)
		}
	}

	// 2. Their projects where I collaborate: remote projects on this instance where the remote server matches the contact's server.
	hostFallback := ""
	unionMode := false
	whereClause := "WHERE 1=0" // Default to no matches
	args := []interface{}{}

	if tailcatAddr != "" && serverURL != "" {
		whereClause = ""
		args = []interface{}{}
		hostFallback = extractHostFromURL(serverURL)
		unionMode = true
	} else if tailcatAddr != "" {
		whereClause = `WHERE rp.tailcat_addr = ?`
		args = []interface{}{tailcatAddr}
	} else if serverURL != "" {
		whereClause = ""
		args = []interface{}{}
		hostFallback = extractHostFromURL(serverURL)
	}

	conditions := []string{"rp.revoked_at IS NULL"}
	if whereClause != "" {
		conditions = append(conditions, strings.TrimPrefix(whereClause, "WHERE "))
	}
	query := fmt.Sprintf(`
		SELECT rp.id, rp.project_name, rp.project_id, rp.server_url, rp.folder_path, rp.access, rp.joined_at, rp.last_seen_at, rp.tailcat_addr
		FROM remote_projects rp
		WHERE %s
		ORDER BY rp.joined_at DESC
	`, strings.Join(conditions, " AND "))

	rows2, err := db.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows2.Close()

	for rows2.Next() {
		var rpID int64
		var projectName, rowServerURL, folderPath, access, joinedAt, rowTailcat string
		var projectID int64
		var lastSeenAt sql.NullTime

		if err := rows2.Scan(&rpID, &projectName, &projectID, &rowServerURL, &folderPath, &access, &joinedAt, &lastSeenAt, &rowTailcat); err != nil {
			continue
		}

		if unionMode {
			if rowTailcat != tailcatAddr && extractHostFromURL(rowServerURL) != hostFallback {
				continue
			}
		} else if hostFallback != "" && extractHostFromURL(rowServerURL) != hostFallback {
			continue
		}

		identity := strings.TrimSpace(rowTailcat)
		if identity == "" {
			identity = strings.TrimSpace(did)
		}
		if identity == "" {
			identity = fmt.Sprintf("row:%d", rpID)
		}

		p := Project{
			ID:          projectID,
			Name:        projectName,
			Description: "",
			OwnerID:     0,
			OwnerName:   identity,
			StoragePath: folderPath,
			CreatedAt:   parseTimeOrZero(joinedAt),
		}
		if lastSeenAt.Valid {
			p.LastPingAt = &lastSeenAt.Time
		}

		addTheirs(p, identity)
	}

	// 2b. 23.19-09 server contacts: a hosted project is visible when the
	// server is identified by DID/tailcat_addr (never server_url grouping) and
	// the local user still holds a valid grant.
	if kind == ContactKindServer {
		serverRows, err := db.conn.Query(
			`SELECT rp.id, rp.project_name, rp.project_id, rp.server_url, rp.folder_path, rp.access, rp.joined_at, rp.last_seen_at, rp.tailcat_addr
			 FROM remote_projects rp
			 WHERE rp.revoked_at IS NULL AND COALESCE(rp.access,'') <> ''
			   AND ( (? <> '' AND rp.tailcat_addr = ?)
			      OR (? <> '' AND EXISTS (SELECT 1 FROM remote_project_members rpm
			           WHERE rpm.project_id = rp.id AND rpm.did = ? AND rpm.status = 'approved')) )
			 ORDER BY rp.joined_at DESC`,
			tailcatAddr, tailcatAddr, did, did,
		)
		if err != nil {
			return nil, err
		}
		defer serverRows.Close()
		for serverRows.Next() {
			var rpID int64
			var projectName, rowServerURL, folderPath, access, joinedAt, rowTailcat string
			var projectID int64
			var lastSeenAt sql.NullTime
			if err := serverRows.Scan(&rpID, &projectName, &projectID, &rowServerURL, &folderPath, &access, &joinedAt, &lastSeenAt, &rowTailcat); err != nil {
				continue
			}
			identity := strings.TrimSpace(rowTailcat)
			if identity == "" {
				identity = strings.TrimSpace(did)
			}
			if identity == "" {
				identity = fmt.Sprintf("row:%d", rpID)
			}
			p := Project{
				ID:          projectID,
				Name:        projectName,
				Description: "",
				OwnerID:     0,
				OwnerName:   identity,
				StoragePath: folderPath,
				CreatedAt:   parseTimeOrZero(joinedAt),
			}
			if lastSeenAt.Valid {
				p.LastPingAt = &lastSeenAt.Time
			}
			addTheirs(p, identity)
		}
	}

	return result, nil
}


