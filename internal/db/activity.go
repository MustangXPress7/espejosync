package db

import "database/sql"

func (db *Database) LogActivity(userID int64, action, path, details string, txs ...*sql.Tx) error {
	_, err := db.exec(firstTx(txs),
		`INSERT INTO activity_log (user_id, action, path, details) VALUES (?, ?, ?, ?)`,
		userID, action, path, details,
	)
	return err
}

func (db *Database) GetActivity(userID int64, limit, offset int) ([]Activity, error) {
	return db.GetActivityCategory(userID, limit, offset, "")
}

// GetActivityCategory returns activity rows with an optional UI category
// filter (see ActivityFilterFor). An empty category means no filter, so the
// three-argument GetActivity keeps its old behaviour exactly.
func (db *Database) GetActivityCategory(userID int64, limit, offset int, category string) ([]Activity, error) {
	filter := ActivityFilterFor(category)

	var cond string
	var filterArgs []interface{}
	switch {
	case len(filter.Include) > 0:
		// The base query has no WHERE clause (its two placeholders live in the
		// JOIN...ON conditions), so the filter must open its own WHERE.
		cond = " WHERE a.action IN (" + inClause(len(filter.Include)) + ")"
		for _, a := range filter.Include {
			filterArgs = append(filterArgs, a)
		}
	case len(filter.Exclude) > 0:
		cond = " WHERE a.action NOT IN (" + inClause(len(filter.Exclude)) + ")"
		for _, a := range filter.Exclude {
			filterArgs = append(filterArgs, a)
		}
	}

	// Placeholder consumption order in the SQL below is: userID (contacts),
	// userID (activity_seen), [filter actions], limit, offset.
	args := []interface{}{userID, userID}
	args = append(args, filterArgs...)
	args = append(args, limit, offset)

	rows, err := db.conn.Query(
		`SELECT a.id, a.user_id, u.username,
			COALESCE(c.display_name, u.display_name, u.username) as display_name,
			a.action, a.path, a.details, a.created_at,
			CASE WHEN s.activity_id IS NOT NULL THEN 0 ELSE 1 END as is_new
		 FROM activity_log a
		 JOIN users u ON a.user_id = u.id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = a.user_id
		 LEFT JOIN activity_seen s ON s.activity_id = a.id AND s.user_id = ?`+cond+`
		 ORDER BY a.created_at DESC
		 LIMIT ? OFFSET ?`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var activities []Activity
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.UserID, &a.Username, &a.DisplayName, &a.Action, &a.Path, &a.Details, &a.CreatedAt, &a.IsNew); err != nil {
			continue
		}
		activities = append(activities, a)
	}
	return activities, nil
}

// GetActivityCategoryFor is like GetActivityCategory but additionally filters
// by collaborator user_id and/or project path. The two extra predicates are
// appended AFTER the action filter (cond) and BEFORE LIMIT/OFFSET, preserving
// the placeholder consumption order:
//
//	userID (contacts), userID (activity_seen), [filter actions],
//	actorUserID (? = 0 sentinel), actorUserID (a.user_id = ?),
//	pathFilter (? = '' sentinel), pathFilter (a.path = ?), limit, offset.
//
// A zero actorUserID or empty pathFilter acts as a no-op filter via the
// sentinel comparison (? = 0 / ? = ”), so existing callers that pass 0 / ""
// see identical results.
func (db *Database) GetActivityCategoryFor(userID, actorUserID int64, pathFilter string, limit, offset int, category string) ([]Activity, error) {
	filter := ActivityFilterFor(category)

	var cond string
	var filterArgs []interface{}
	switch {
	case len(filter.Include) > 0:
		cond = " WHERE a.action IN (" + inClause(len(filter.Include)) + ")"
		for _, a := range filter.Include {
			filterArgs = append(filterArgs, a)
		}
	case len(filter.Exclude) > 0:
		cond = " WHERE a.action NOT IN (" + inClause(len(filter.Exclude)) + ")"
		for _, a := range filter.Exclude {
			filterArgs = append(filterArgs, a)
		}
	}

	// Collaborator filters appended AFTER the action filter, BEFORE LIMIT/OFFSET.
	// Each predicate uses a sentinel comparison so a zero/empty value means "no filter":
	// (? = 0 OR a.user_id = ?) is always true when actorUserID == 0;
	// (? = '' OR a.path = ?) is always true when pathFilter == "".
	// When no action filter was added, cond is empty, so we must open a WHERE
	// clause instead of appending AND to the trailing JOIN...ON condition.
	if cond == "" {
		cond = " WHERE (? = 0 OR a.user_id = ?)"
	} else {
		cond += " AND (? = 0 OR a.user_id = ?)"
	}
	filterArgs = append(filterArgs, actorUserID, actorUserID)
	if cond == "" {
		cond = " WHERE (? = '' OR a.path = ?)"
	} else {
		cond += " AND (? = '' OR a.path = ?)"
	}
	filterArgs = append(filterArgs, pathFilter, pathFilter)

	// Placeholder consumption order: userID (contacts), userID (activity_seen),
	// [filter actions], actorUserID (sentinel), actorUserID (value), pathFilter (sentinel),
	// pathFilter (value), limit, offset.
	args := []interface{}{userID, userID}
	args = append(args, filterArgs...)
	args = append(args, limit, offset)

	rows, err := db.conn.Query(
		`SELECT a.id, a.user_id, u.username,
			COALESCE(c.display_name, u.display_name, u.username) as display_name,
			a.action, a.path, a.details, a.created_at,
			CASE WHEN s.activity_id IS NOT NULL THEN 0 ELSE 1 END as is_new
		 FROM activity_log a
		 JOIN users u ON a.user_id = u.id
		 LEFT JOIN contacts c ON c.local_user_id = ? AND c.remote_user_id = a.user_id
		 LEFT JOIN activity_seen s ON s.activity_id = a.id AND s.user_id = ?`+cond+`
		 ORDER BY a.created_at DESC
		 LIMIT ? OFFSET ?`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var activities []Activity
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.UserID, &a.Username, &a.DisplayName, &a.Action, &a.Path, &a.Details, &a.CreatedAt, &a.IsNew); err != nil {
			continue
		}
		activities = append(activities, a)
	}
	return activities, nil
}

func (db *Database) GetUnreadCount(userID int64) (int, error) {
	var count int
	err := db.conn.QueryRow(
		`SELECT COUNT(*) FROM activity_log a
		 JOIN users u ON a.user_id = u.id
		 LEFT JOIN activity_seen s ON s.activity_id = a.id AND s.user_id = ?
		 WHERE s.activity_id IS NULL`,
		userID,
	).Scan(&count)
	return count, err
}

func (db *Database) MarkAsSeen(userID int64, activityIDs []int64) error {
	for _, id := range activityIDs {
		_, err := db.conn.Exec(
			`INSERT OR IGNORE INTO activity_seen (activity_id, user_id) VALUES (?, ?)`,
			id, userID,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (db *Database) MarkAllAsSeen(userID int64) error {
	_, err := db.conn.Exec(
		`INSERT OR IGNORE INTO activity_seen (activity_id, user_id)
		 SELECT id, ? FROM activity_log
		 WHERE id NOT IN (SELECT activity_id FROM activity_seen WHERE user_id = ?)`,
		userID, userID,
	)
	return err
}
