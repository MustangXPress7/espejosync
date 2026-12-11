package db

import (
	"database/sql"
	"time"
)

func (db *Database) CreateIncomingShare(token, fromName, fromURL string, projectID int64, projectName, folderPath, access string, expiresAt time.Time, tcAddr string, tcPort int, fromDID ...string) (*IncomingShare, error) {
	did := ""
	if len(fromDID) > 0 {
		did = fromDID[0]
	}
	result, err := db.conn.Exec(
		`INSERT INTO incoming_shares (token, from_name, from_url, project_id, project_name, folder_path, access, expires_at, tc_addr, tc_port, from_did, direction)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'in')`,
		token, fromName, fromURL, projectID, projectName, folderPath, access, expiresAt, tcAddr, tcPort, did,
	)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return &IncomingShare{
		ID:          id,
		Token:       token,
		FromName:    fromName,
		FromURL:     fromURL,
		FromDID:     did,
		ProjectID:   projectID,
		ProjectName: projectName,
		FolderPath:  folderPath,
		Access:      access,
		ExpiresAt:   expiresAt,
		Status:      "pending",
		TcAddr:      tcAddr,
		TcPort:      tcPort,
		Direction:   ShareDirectionIn,
	}, nil
}

// CreateOutgoingContactRequest records a contact request this node sent and is
// waiting to see accepted. The token is the capability the peer presents when
// it answers; toDID pins the peer identity so a leaked token cannot bind this
// row to a different person. The row lives in incoming_shares so the existing
// poll, status vocabulary and cleanup keep working (no second queue).
func (db *Database) CreateOutgoingContactRequest(localUserID int64, token, fromDID, toDID, fromName, fromURL, tcAddr string, tcPort int, expiresAt time.Time) (*IncomingShare, error) {
	result, err := db.conn.Exec(
		`INSERT INTO incoming_shares (token, from_name, from_url, project_id, project_name, folder_path, access, expires_at, tc_addr, tc_port, from_did, direction, to_did, local_user_id)
		 VALUES (?, ?, ?, 0, 'Contacto', '/', 'rw', ?, ?, ?, ?, 'out', ?, ?)`,
		token, fromName, fromURL, expiresAt, tcAddr, tcPort, fromDID, toDID, localUserID,
	)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return &IncomingShare{
		ID:          id,
		Token:       token,
		FromName:    fromName,
		FromURL:     fromURL,
		FromDID:     fromDID,
		ProjectID:   0,
		ProjectName: "Contacto",
		FolderPath:  "/",
		Access:      "rw",
		ExpiresAt:   expiresAt,
		Status:      "pending",
		TcAddr:      tcAddr,
		TcPort:      tcPort,
		Direction:   ShareDirectionOut,
		ToDID:       toDID,
		LocalUserID: localUserID,
	}, nil
}

// GetPendingOutgoingContactRequest returns the still-pending contact request
// this user already sent to toDID, if any. The add-contact dialog is
// idempotent: re-adding the same DID refreshes that request instead of
// minting a second token and a second card on the peer.
func (db *Database) GetPendingOutgoingContactRequest(localUserID int64, toDID string) (*IncomingShare, error) {
	row := db.conn.QueryRow(
		`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id
		 FROM incoming_shares
		 WHERE direction = 'out' AND status = 'pending' AND project_id = 0 AND project_name = 'Contacto'
		   AND local_user_id = ? AND to_did = ?
		 ORDER BY id DESC LIMIT 1`,
		localUserID, toDID,
	)
	share, err := scanIncomingShare(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return share, err
}

// GetIncomingShareByToken finds the row a peer's answer refers to. Token
// uniqueness is not enforced by the schema (old rows may collide), so the
// query returns the newest row and callers still verify direction and status.
func (db *Database) GetIncomingShareByToken(token string) (*IncomingShare, error) {
	row := db.conn.QueryRow(
		`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id
		 FROM incoming_shares WHERE token = ? ORDER BY id DESC LIMIT 1`,
		token,
	)
	return scanIncomingShare(row)
}

// UpsertIncomingContactRequest stores a contact request received from a peer,
// collapsing repeats from the same DID into one pending row. Re-sending the
// same request (retry, second click) must never paint a second card or leave
// two capabilities pointing at the same handshake.
func (db *Database) UpsertIncomingContactRequest(token, fromName, fromURL, tcAddr string, tcPort int, fromDID string, expiresAt time.Time) (*IncomingShare, error) {
	if fromDID != "" {
		var id int64
		err := db.conn.QueryRow(
			`SELECT id FROM incoming_shares
			 WHERE direction = 'in' AND status = 'pending' AND project_id = 0 AND project_name = 'Contacto' AND from_did = ?
			 ORDER BY id DESC LIMIT 1`,
			fromDID,
		).Scan(&id)
		if err == nil {
			if _, uerr := db.conn.Exec(
				`UPDATE incoming_shares SET token = ?, from_name = ?, from_url = ?, tc_addr = ?, tc_port = ?, expires_at = ? WHERE id = ?`,
				token, fromName, fromURL, tcAddr, tcPort, expiresAt, id,
			); uerr != nil {
				return nil, uerr
			}
			return db.GetIncomingShare(id)
		}
	}
	return db.CreateIncomingShare(token, fromName, fromURL, 0, "Contacto", "/", "rw", expiresAt, tcAddr, tcPort, fromDID)
}

// scanIncomingShare scans one row in the column order shared by every reader
// below. Kept next to the readers so adding a column cannot silently drift.
func scanIncomingShare(row *sql.Row) (*IncomingShare, error) {
	s := &IncomingShare{}
	err := row.Scan(&s.ID, &s.Token, &s.FromName, &s.FromURL, &s.FromDID, &s.ProjectID, &s.ProjectName,
		&s.FolderPath, &s.Access, &s.ExpiresAt, &s.Status, &s.LocalPath, &s.CreatedAt,
		&s.TcAddr, &s.TcPort, &s.Direction, &s.ToDID, &s.LocalUserID)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (db *Database) ListIncomingShares() ([]IncomingShare, error) {
	rows, err := db.conn.Query(`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id FROM incoming_shares ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var shares []IncomingShare
	for rows.Next() {
		var s IncomingShare
		if err := rows.Scan(&s.ID, &s.Token, &s.FromName, &s.FromURL, &s.FromDID, &s.ProjectID, &s.ProjectName, &s.FolderPath, &s.Access, &s.ExpiresAt, &s.Status, &s.LocalPath, &s.CreatedAt, &s.TcAddr, &s.TcPort, &s.Direction, &s.ToDID, &s.LocalUserID); err != nil {
			continue
		}
		shares = append(shares, s)
	}
	if shares == nil {
		shares = []IncomingShare{}
	}
	return shares, nil
}

func (db *Database) GetIncomingShare(id int64) (*IncomingShare, error) {
	return scanIncomingShare(db.conn.QueryRow(
		`SELECT id, token, from_name, from_url, from_did, project_id, project_name, folder_path, access, expires_at, status, local_path, created_at, tc_addr, tc_port, direction, to_did, local_user_id FROM incoming_shares WHERE id = ?`,
		id,
	))
}

func (db *Database) UpdateIncomingShare(id int64, status, localPath string) error {
	_, err := db.conn.Exec(`UPDATE incoming_shares SET status = ?, local_path = ? WHERE id = ?`, status, localPath, id)
	return err
}

func (db *Database) DeleteIncomingShare(id int64) error {
	_, err := db.conn.Exec(`DELETE FROM incoming_shares WHERE id = ?`, id)
	return err
}

func (db *Database) CreateInviteToken(createdBy int64, targetFolder string, expiresAt time.Time) (*InviteToken, error) {
	token := generateToken()

	result, err := db.conn.Exec(
		`INSERT INTO invite_tokens (token, created_by, target_folder, expires_at) VALUES (?, ?, ?, ?)`,
		token, createdBy, targetFolder, expiresAt,
	)
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &InviteToken{
		ID:           id,
		Token:        token,
		CreatedBy:    createdBy,
		TargetFolder: targetFolder,
		ExpiresAt:    expiresAt,
	}, nil
}

func (db *Database) ValidateInviteToken(token string) (*InviteToken, error) {
	it := &InviteToken{}
	err := db.conn.QueryRow(
		`SELECT id, token, created_by, target_folder, expires_at, used FROM invite_tokens WHERE token = ?`,
		token,
	).Scan(&it.ID, &it.Token, &it.CreatedBy, &it.TargetFolder, &it.ExpiresAt, &it.Used)
	if err != nil {
		return nil, err
	}
	return it, nil
}

func (db *Database) MarkInviteUsed(token string) error {
	_, err := db.conn.Exec(`UPDATE invite_tokens SET used = 1 WHERE token = ?`, token)
	return err
}

func (db *Database) ListInviteTokens() ([]InviteToken, error) {
	rows, err := db.conn.Query(`SELECT id, token, created_by, target_folder, expires_at, used FROM invite_tokens`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []InviteToken
	for rows.Next() {
		var it InviteToken
		if err := rows.Scan(&it.ID, &it.Token, &it.CreatedBy, &it.TargetFolder, &it.ExpiresAt, &it.Used); err != nil {
			continue
		}
		tokens = append(tokens, it)
	}
	return tokens, nil
}

func (db *Database) GetRemoteProjectInviteToken(id int64) (string, error) {
	var token string
	err := db.conn.QueryRow(`SELECT invite_token FROM remote_projects WHERE id = ?`, id).Scan(&token)
	return token, err
}
