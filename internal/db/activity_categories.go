package db

import "strings"

// ActivityCategory describes the user-facing buckets the alerts UI filters
// by. The taxonomy lives here, next to the action vocabulary that
// LogActivity writes, so the filter and the truth are the same function. The
// frontend select (index.html:1013-1020) uses the same five keys:
// "invitation" | "sync" | "conflict" | "connection" | "other".
//
// An action that is not listed under invitation/sync/conflict/connection
// belongs to "other" (implemented as NOT IN the four explicit sets), so no
// activity disappears from the filtered views just because its action string
// is unknown here.
type ActivityCategory struct {
	Name    string
	Actions []string
}

var activityCategories = []ActivityCategory{
	{Name: "invitation", Actions: []string{"join", "ownership_transferred"}},
	{
		Name: "sync",
		Actions: []string{
			"upload", "delete", "move", "mkdir", "mark_persistent",
			"sync_push", "sync_push_received", "sync_push_skipped",
			"sync_pull_received", "force_push", "reverted",
			"sync_push_started", "sync_push_failed",
			"sync_pull_started", "sync_pull_failed",
			"accepted", "rejected", "permanent_refusal",
			"incoming_accepted", "incoming_rejected",
			"incoming_accepted_all", "incoming_rejected_all",
			"auto_sync_applied", "project_force_sync", "project_locked",
			// 22.10-05 (F-18/D-16): background-pull collaborator events.
			// changes_published announces new owner content, sync_completed
			// records each finished pull so the badge has rows to count.
			"changes_published", "sync_completed",
		},
	},
	{
		Name:    "conflict",
		Actions: []string{"conflict_resolved_theirs", "conflict_resolved_mine", "conflict_resolved_merged"},
	},
	// tunnel_hostname_expired is attributed to the operator at network.go:448
	// (the raw INSERT at network.go:321 is the zero-actor legacy site and the
	// JOIN already keeps those rows out of the list).
	{Name: "connection", Actions: []string{"tunnel_hostname_expired"}},
}

// ActivityFilter describes how to narrow a query for one category.
type ActivityFilter struct {
	// Include is non-nil when the category has an explicit action set.
	Include []string
	// Exclude is non-nil for "other": everything that is NOT in the four
	// explicit categories. Include and Exclude are mutually exclusive.
	Exclude []string
}

// ActivityFilterFor returns the SQL filter for a UI category key. Unknown
// keys and the empty string map to zero filtering (all actions returned),
// preserving the pre-filter behaviour of /api/activity.
func ActivityFilterFor(category string) ActivityFilter {
	explicit := []string{}
	for _, cat := range activityCategories {
		if cat.Name == category {
			return ActivityFilter{Include: cat.Actions}
		}
		explicit = append(explicit, cat.Actions...)
	}
	if category == "other" {
		return ActivityFilter{Exclude: explicit}
	}
	return ActivityFilter{}
}

// inClause renders "?,?,?" with n placeholders for an IN/NOT IN predicate.
func inClause(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
