package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"espejosync/internal/db"
	"espejosync/internal/sync"
)

// Grupo mirror de SyncClient: mirrors + autosync (RegisterBridgeMirror, pullBridgeMirrors, AutoSyncLoop/sweep), extraido de client.go
// byte-identico (fase 22.9 plan 03, Q25-01). El struct SyncClient
// con clientFor/tailcatClientFor, los guards begin/endPull y los
// helpers multi-grupo quedan intactos en client.go: aqui solo
// viven movidos tal cual:
//   - isBridgeMirror
//   - pullBridgeMirrors
//   - AutoSyncLoop
//   - autoSyncSweep
//   - autoSyncOne
//   - autoSyncEligible
//   - autoSyncBackingOff
//   - advanceAutoSyncBackoff
//   - resetAutoSyncBackoff
//   - RegisterBridgeMirror
//   - AutoSyncInterval

// isBridgeMirror reports whether rp is THIS node's own mirror of a remote
// owner, as opposed to a collaborator sharing whose upstream happens to be a
// bridge node. Only RegisterBridgeMirror writes bridge_state with a non-zero
// LocalProjectID, and it runs on the bridge node. The lookup is remote-row
// scoped (F-04): a direct row sharing the owner's project id must never read
// the mirror's state and take the unconditional mirror path.
func (c *SyncClient) isBridgeMirror(rp *db.RemoteProject) bool {
	if c == nil || c.Database == nil || rp == nil || !rp.IsBridge {
		return false
	}
	state, err := c.Database.GetBridgeStateByRemote(int64(rp.ID))
	return err == nil && state != nil && state.LocalProjectID != 0
}

// pullBridgeMirrors refreshes the local mirror projects of every is_bridge
// remote project by pulling changes from the owner. Together with
// pullBridgeManifests this keeps the bridge able to serve collaborators
// while the owner is offline.
func (c *SyncClient) pullBridgeMirrors() {
	if c.Database == nil {
		return
	}
	rps, err := c.Database.ListRemoteProjects()
	if err != nil {
		slog.Error("bridge-pull: list remote projects failed", "error", err)
		return
	}
	for i := range rps {
		rp := &rps[i]
		if !rp.IsBridge || rp.RevokedAt != nil || rp.LocalPath == "" || rp.ProjectID == 0 || rp.ServerURL == "" {
			continue
		}
		// Resolve the acting principal from the local mirror project's owner.
		// A bridge mirror is written on that project's behalf, so its owner
		// is the real person behind the pull.
		actingPrincipal := int64(0)
		if state, err := c.Database.GetBridgeStateByRemote(int64(rp.ID)); err == nil && state != nil && state.LocalProjectID != 0 {
			if proj, err := c.Database.GetProjectByID(state.LocalProjectID); err == nil {
				actingPrincipal = proj.OwnerID
			}
		}
		if actingPrincipal == 0 {
			slog.Warn("bridge-pull: could not resolve acting principal for mirror", "project", rp.ProjectID)
		}
		if _, err := c.PullChanges(rp, actingPrincipal); err != nil {
			slog.Error("bridge-pull: mirror sync failed", "project", rp.ProjectID, "error", err)
			c.logBackgroundSyncPullFailed(rp, actingPrincipal, err)
		}
	}
}

// logBackgroundSyncPullFailed records one durable sync_pull_failed row for a
// background pull (bridge mirror, auto-sync sweep, or immediate auto-sync)
// failure. It is the single writer behind those three loops (WR-01/WR-04):
//
//   - Attribution: the row is written under eventPrincipal's resolved user.
//     When no principal resolves the user is 0, and a user-0 row joins to no
//     users row — every activity feed excludes it, so it would be invisible
//     to the very panel it exists for. Background loops therefore skip the
//     write entirely in that case (loud Warn instead), unlike the success
//     path's explicit zero-principal occurrence rows.
//   - Dedupe: the bridge loop runs on a fixed cadence with no backoff of its
//     own and the auto-sync tailcat path backs off by only ~5 s, so an
//     unreachable owner can otherwise spam one row per attempt. A recent
//     sync_pull_failed for the same user and project path inside the window
//     suppresses the new write; successes and manual HTTP failures (written
//     by the request handlers, untouched here) still record normally.
//   - Failures of the activity write itself are Warn-logged instead of
//     silently dropped (IN-01).
func (c *SyncClient) logBackgroundSyncPullFailed(rp *db.RemoteProject, actingPrincipal int64, pullErr error) {
	if c == nil || c.Database == nil || rp == nil || pullErr == nil || errors.Is(pullErr, context.Canceled) {
		return
	}
	projectName := rp.ProjectName
	user := c.eventPrincipal(rp, actingPrincipal)
	if user == 0 {
		slog.Warn("auto-sync: background pull failed with no resolvable principal; skipping sync_pull_failed activity row that no feed would show",
			"rp_id", rp.ID, "project", projectName, "error", pullErr)
		return
	}
	const dedupeWindow = 30 * time.Minute
	if projectName != "" {
		rows, err := c.Database.GetActivityCategoryFor(user, user, projectName, 20, 0, "")
		if err != nil {
			slog.Warn("auto-sync: could not check recent sync_pull_failed activity before logging",
				"rp_id", rp.ID, "project", projectName, "user_id", user, "error", err)
		} else {
			now := time.Now()
			for _, a := range rows {
				if a.Action != "sync_pull_failed" || a.UserID != user || a.Path != projectName {
					continue
				}
				// Rows come back newest first, so the first matching failure
				// is the latest one. An unparseable/zero timestamp means the
				// ordering cannot be trusted; treat the latest same-project
				// failure itself as the dedupe signal rather than writing a
				// duplicate on every loop pass.
				if a.CreatedAt.IsZero() {
					return
				}
				if age := now.Sub(a.CreatedAt); age >= 0 && age < dedupeWindow {
					return
				}
				break
			}
		}
	}
	if err := c.Database.LogActivity(user, "sync_pull_failed", projectName,
		fmt.Sprintf("Descarga de cambios fallida: %v", pullErr)); err != nil {
		slog.Warn("auto-sync: failed to log sync_pull_failed activity",
			"rp_id", rp.ID, "project", projectName, "user_id", user, "error", err)
	}
}

// AutoSyncLoop keeps every shared remote project current without the user
// touching anything (22.6-B1). Before this loop existed, a project that arrived
// via invite or share link sat empty until the user pressed "Actualizar", and
// the first transfer — the one that matters most — was the one manual step.
//
// It sweeps on a timer and also drains the pullNow queue, so accepting an
// invite triggers the first transfer within milliseconds instead of up to one
// interval later. Bridge projects are skipped: BridgePullLoop already owns
// them, and two loops applying the same folder is exactly the corruption this
// phase is fixing.
func (c *SyncClient) AutoSyncLoop(ctx context.Context, interval time.Duration) {
	if c.Database == nil {
		return
	}
	if c.pullNow == nil {
		c.pullNow = make(chan int64, 32)
	}
	configured := c.autoSyncInterval(interval)
	if configured <= 0 {
		configured = AutoSyncIntervalDefault
	}
	sweepTicker := time.NewTicker(configured)
	scanEvery := autoSyncScanInterval(configured)
	scanTicker := time.NewTicker(scanEvery)
	defer sweepTicker.Stop()
	defer scanTicker.Stop()
	c.setAutoSyncInterval(configured)

	c.autoSyncSweep(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case rpID := <-c.pullNow:
			c.autoSyncOne(ctx, rpID)
		case <-scanTicker.C:
			c.autoSyncScanOnly()
		case <-sweepTicker.C:
			c.autoSyncSweep(ctx)
		}

		next := c.autoSyncInterval(interval)
		if next <= 0 {
			next = AutoSyncIntervalDefault
		}
		if next != configured {
			configured = next
			sweepTicker.Reset(configured)
		}
		c.setAutoSyncInterval(configured)
		nextScan := autoSyncScanInterval(configured)
		if nextScan != scanEvery {
			scanEvery = nextScan
			scanTicker.Reset(scanEvery)
		}
	}
}

// resolveAutoSyncPrincipal returns the local operator user id background
// pulls run as, or 0 when no operator identity exists. It never invents a
// principal: the id comes from settings.operator_user_id (written once at
// setup, gate.go) and is returned only when the users row still exists, so
// an attributed row always survives the activity JOIN and stays visible to
// the collaborator instead of degrading into badge-invisible silence. A
// stale or missing identity yields 0 and the caller records an explicit
// occurrence event instead of attributing rows to nobody.
func (c *SyncClient) resolveAutoSyncPrincipal() int64 {
	if c == nil || c.Database == nil {
		return 0
	}
	id, err := c.Database.GetOperatorUserID()
	if err != nil || id == 0 {
		return 0
	}
	if _, err := c.Database.GetUserByID(id); err != nil {
		slog.Warn("auto-sync: operator user missing, pulls will record occurrence events", "operator_id", id)
		return 0
	}
	return id
}

// autoSyncInterval returns the current autosync interval. When a setting is
// explicitly stored it wins (hot-apply); otherwise the boot fallback is kept so
// existing tests that pass a short interval without a DB setting remain stable.
func (c *SyncClient) autoSyncInterval(fallback time.Duration) time.Duration {
	if c != nil && c.Database != nil {
		if v, err := c.Database.GetSetting("autosync_interval_seconds"); err == nil && strings.TrimSpace(v) != "" {
			return GetAutoSyncIntervalFromSettings(c.Database)
		}
	}
	if fallback > 0 {
		return fallback
	}
	return AutoSyncIntervalDefault
}

func autoSyncScanInterval(configured time.Duration) time.Duration {
	scan := 5 * time.Second
	if configured > 0 && configured < scan {
		return configured
	}
	if configured <= 0 {
		return scan
	}
	return scan
}

// autoSyncScanOnly runs stat-only workspace scans (draft detection) without
// pulling. It is the cheap scan subdivision of the autosync loop.
func (c *SyncClient) autoSyncScanOnly() {
	if c == nil || c.Database == nil {
		return
	}
	rps, err := c.Database.ListRemoteProjects()
	if err != nil {
		slog.Error("auto-sync: list remote projects failed", "error", err)
		return
	}
	for i := range rps {
		c.scanWorkspace(&rps[i])
	}
}

// autoSyncSweep pulls every eligible auto-apply remote project once. Failures
// back the project off so an owner that is offline is retried with growing
// delays instead of every single sweep.
// healEmptyCustodianMirror repairs a hosted project whose manifest was cached
// but whose files were never applied (the one-shot initial pull failed before
// the authority went offline). Only a custodian is healed: a collaborator's
// reviewed-mode mirror legitimately keeps its content in .espejosync/inbox
// and must keep its ETag contract (INV-03/12).
func (c *SyncClient) healEmptyCustodianMirror(rp *db.RemoteProject) {
	if c == nil || c.Database == nil || rp == nil || rp.LastManifest == "" {
		return
	}
	if !IsServerMode(c.Database) || !localTreeEmpty(rp.LocalPath) {
		return
	}
	slog.Warn("auto-sync: cached manifest but empty custodian folder; forcing a full pull",
		"rp_id", rp.ID, "project", rp.ProjectName, "dir", rp.LocalPath)
	rp.LastManifest = ""
	_ = c.Database.SetRemoteProjectManifests(int64(rp.ID), "", "")
}

func (c *SyncClient) autoSyncSweep(ctx context.Context) {
	c.recordAutoSyncSweep(0)
	rps, err := c.Database.ListRemoteProjects()
	if err != nil {
		slog.Error("auto-sync: list remote projects failed", "error", err)
		return
	}

	principal := c.resolveAutoSyncPrincipal()
	if principal == 0 {
		slog.Warn("auto-sync: could not resolve operator user, pulls will record occurrence events")
	}

	for i := range rps {
		// Abandon the sweep between projects once shutting down instead of
		// pulling (and writing activity) against a closing DB (IN-01).
		if ctx != nil {
			select {
			case <-ctx.Done():
				return
			default:
			}
		}
		rp := &rps[i]
		// Paso 1 del unico bucle: detectar el delta local y marcarlo como
		// draft. Paso 2: el pull existente, mas abajo. Ninguno de los dos
		// envia nada al custodio (INV-04).
		c.scanWorkspace(rp)
		hasToken := rp.Username != "" && rp.Password != ""
		if !hasToken && c.Database != nil {
			if tok, err := c.Database.GetRemoteProjectInviteToken(int64(rp.ID)); err == nil && tok != "" {
				hasToken = true
			}
		}
		if !autoSyncEligible(rp, hasToken, c.hasHostedSettingsPair(rp)) {
			continue
		}
		if c.autoSyncBackingOff(int64(rp.ID)) {
			continue
		}
		c.healEmptyCustodianMirror(rp)
		if _, err := c.PullChanges(rp, principal); err != nil {
			c.advanceAutoSyncBackoff(int64(rp.ID), err)
			c.logBackgroundSyncPullFailed(rp, principal, err)
			continue
		}
		c.resetAutoSyncBackoff(int64(rp.ID))
	}
}

// scanWorkspace ejecuta la deteccion local de un proyecto una vez por ciclo de
// AutoSyncLoop. Los paths detectados quedan como drafts en memoria: nunca se
// envian. El unico camino a parked sigue siendo el boton Enviar del usuario
// (INV-04). No se crea ninguna cola ni estado nuevo.
func (c *SyncClient) scanWorkspace(rp *db.RemoteProject) {
	if c == nil || c.Database == nil || rp == nil || rp.ID == 0 ||
		rp.LocalPath == "" || rp.IsBridge || rp.RevokedAt != nil {
		return
	}
	rpID := int64(rp.ID)
	if c.workspaceWatchers == nil {
		c.workspaceWatchers = make(map[int64]*sync.WorkspaceWatcher)
	}
	if c.workspaceDrafts == nil {
		c.workspaceDrafts = make(map[int64]map[string]string)
	}
	if c.workspaceDraftCount == nil {
		c.workspaceDraftCount = make(map[int64]int)
	}

	w := c.workspaceWatchers[rpID]
	if w == nil || w.Root() != rp.LocalPath {
		var err error
		w, err = sync.NewWorkspaceWatcher(rp.LocalPath, c.workspaceExclusions(rp))
		if err != nil {
			slog.Warn("auto-sync: cannot watch workspace", "rp_id", rpID,
				"dir", rp.LocalPath, "error", err)
			return
		}
		c.workspaceWatchers[rpID] = w
	}

	changes := w.Scan(nil)
	if len(changes) == 0 {
		return
	}
	drafts := c.workspaceDrafts[rpID]
	if drafts == nil {
		drafts = make(map[string]string)
		c.workspaceDrafts[rpID] = drafts
	}
	for _, ch := range changes {
		if ch.Op == sync.WorkspaceOpDelete {
			delete(drafts, ch.Path)
		} else {
			drafts[ch.Path] = ch.Op
		}
	}
	c.workspaceMu.Lock()
	c.workspaceDraftCount[rpID] = len(drafts)
	c.workspaceMu.Unlock()
	slog.Info("auto-sync: local changes ready to send (draft, not sent)",
		"rp_id", rpID, "project", rp.ProjectName, "changes", len(changes))
}

// workspaceExclusions traduce las reglas activas del proyecto a un predicado de
// ruta relativa para el watcher. Las exclusiones por content_hash no se usan
// aqui: hashlear cada fichero en cada barrido seria inviable con media de 35 GB.
func (c *SyncClient) workspaceExclusions(rp *db.RemoteProject) func(string) bool {
	if c == nil || c.Database == nil || rp == nil {
		return nil
	}
	rows, err := c.Database.ListProjectExclusions(rp.ProjectID)
	if err != nil || len(rows) == 0 {
		return nil
	}
	paths := make(map[string]struct{}, len(rows))
	for _, e := range rows {
		rel := filepath.ToSlash(strings.TrimPrefix(e.ResourcePath, "/"))
		if rel != "" {
			paths[rel] = struct{}{}
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return func(rel string) bool {
		_, ok := paths[rel]
		return ok
	}
}

// recordAutoSyncSweep records the start of a sweep so the gated settings
// endpoint can expose last/next measurement without touching the loop from HTTP.
func (c *SyncClient) recordAutoSyncSweep(interval time.Duration) {
	if c == nil {
		return
	}
	c.workspaceMu.Lock()
	c.lastSweepAt = time.Now()
	if interval > 0 {
		c.lastSweepInterval = interval
	}
	c.workspaceMu.Unlock()
}

// setAutoSyncInterval publishes the interval the loop is currently applying.
func (c *SyncClient) setAutoSyncInterval(interval time.Duration) {
	if c == nil || interval <= 0 {
		return
	}
	c.workspaceMu.Lock()
	c.lastSweepInterval = interval
	c.workspaceMu.Unlock()
}

// SweepSnapshot returns the last sweep timestamp and the configured interval
// the loop is currently applying. Zero timestamp means no sweep has run.
func (c *SyncClient) SweepSnapshot() (time.Time, time.Duration) {
	if c == nil {
		return time.Time{}, AutoSyncIntervalDefault
	}
	c.workspaceMu.RLock()
	last := c.lastSweepAt
	interval := c.lastSweepInterval
	c.workspaceMu.RUnlock()
	if interval <= 0 {
		interval = AutoSyncIntervalDefault
	}
	return last, interval
}

// WorkspaceDraftCount devuelve cuantos cambios locales ha detectado el watcher
// y siguen sin enviarse en el proyecto rpID. Es una senal de UI: la verdad
// autoritativa del delta sigue siendo el endpoint existente /local-changes.
func (c *SyncClient) WorkspaceDraftCount(rpID int64) (int, bool) {
	if c == nil {
		return 0, false
	}
	c.workspaceMu.RLock()
	defer c.workspaceMu.RUnlock()
	n, ok := c.workspaceDraftCount[rpID]
	return n, ok
}

// autoSyncOne pulls a single project by id, used for the immediate wake-up
// after an invite or share link is accepted. Any failure is logged and left to
// the next sweep: the user is not waiting on a response here.
func (c *SyncClient) autoSyncOne(ctx context.Context, rpID int64) {
	c.recordAutoSyncSweep(0)
	rp, err := c.Database.GetRemoteProjectByID(rpID)
	if err != nil {
		slog.Error("auto-sync: immediate pull target not found", "rp_id", rpID, "error", err)
		return
	}
	c.scanWorkspace(rp)
	hasToken := rp.Username != "" && rp.Password != ""
	if !hasToken && c.Database != nil {
		if tok, err := c.Database.GetRemoteProjectInviteToken(int64(rp.ID)); err == nil && tok != "" {
			hasToken = true
		}
	}
	if !autoSyncEligible(rp, hasToken, c.hasHostedSettingsPair(rp)) {
		return
	}

	principal := c.resolveAutoSyncPrincipal()
	if principal == 0 {
		slog.Warn("auto-sync: could not resolve operator user, pull will record an occurrence event", "rp_id", rpID)
	}

	start := time.Now()
	c.healEmptyCustodianMirror(rp)
	slog.Info("auto-sync: pulling newly accepted project", "rp_id", rpID, "project", rp.ProjectName)
	n, err := c.PullChanges(rp, principal)
	if err != nil {
		c.advanceAutoSyncBackoff(rpID, err)
		slog.Error("auto-sync: first transfer failed", "rp_id", rpID, "project", rp.ProjectName,
			"duration_ms", time.Since(start).Milliseconds(), "error", err)
		c.logBackgroundSyncPullFailed(rp, principal, err)
		return
	}
	c.resetAutoSyncBackoff(rpID)
	slog.Info("auto-sync: first transfer complete", "rp_id", rpID, "project", rp.ProjectName,
		"changes", n, "duration_ms", time.Since(start).Milliseconds())
}

// autoSyncEligible reports whether a remote project should be pulled without
// the user asking. Revoked shares, bridges (owned by BridgePullLoop), reviewed
// projects and half-configured rows are all left alone. A row is eligible when
// it has Basic Auth credentials or a stored invite token: setReadAuth uses the
// token for reads/pulls, and a real 401 backs off via the normal path.
//
// 24.15-09 (G-24.15-4E): the owner's own-register tracking row (no
// LocalPath by design) is eligible for a deferred-only pull when a usable
// credential exists — a stored invite token or the hosted pair persisted
// in this node's settings. The LocalPath requirement lifts ONLY for that
// shape (isOwnRegisterShape); every other guard stays intact.
func autoSyncEligible(rp *db.RemoteProject, hasInviteToken bool, hasHostedSettingsPair bool) bool {
	if rp == nil || rp.ID == 0 {
		return false
	}
	if rp.RevokedAt != nil {
		return false
	}
	if rp.ServerURL == "" || rp.ProjectID == 0 {
		return false
	}
	if rp.LocalPath == "" && !isOwnRegisterShape(rp) {
		return false
	}
	if rp.IsBridge {
		return false
	}
	// Without any credential the pull cannot authenticate; retrying every sweep
	// would just log the same 401 forever. A stored invite token is enough for
	// read/pull auth (setReadAuth); Basic Auth may be minted later by a
	// successful pull. The settings hosted pair counts the same way for
	// own-register rows (setReadAuth falls back to it).
	if (rp.Username == "" || rp.Password == "") && !hasInviteToken && !hasHostedSettingsPair {
		return false
	}
	return true
}

// hasHostedSettingsPair reports whether this node's settings hold a
// complete hosted credential pair for rp's project (written at
// host/accept time or reconciled by a hydrated pull).
func (c *SyncClient) hasHostedSettingsPair(rp *db.RemoteProject) bool {
	if c == nil || c.Database == nil || rp == nil || rp.ProjectID == 0 {
		return false
	}
	user, uerr := getHostedSyncUserSetting(c.Database, rp)
	pass, perr := getHostedSyncPassSetting(c.Database, rp)
	return uerr == nil && perr == nil && user != "" && pass != ""
}

// autoSyncBackoff tracks per-project retry delay for the auto-sync sweep. Only
// accessed from the single AutoSyncLoop goroutine — no mutex needed.
func (c *SyncClient) autoSyncBackingOff(rpID int64) bool {
	st, ok := c.autoSyncBackoff[rpID]
	if !ok {
		return false
	}
	return time.Since(st.lastTry) < st.delay
}

func (c *SyncClient) advanceAutoSyncBackoff(rpID int64, err error) {
	if c.autoSyncBackoff == nil {
		c.autoSyncBackoff = map[int64]pullBackoffState{}
	}
	st := c.autoSyncBackoff[rpID]
	st.lastTry = time.Now()
	// With a Tailcat fallback available (tailcat_addr persisted at join),
	// short-circuit the fixed 1m→2m→4m→...→30m backoff so the pull can
	// immediately re-dial through the tunnel after a network change instead
	// of waiting out the fixed delay. Without Tailcat, use the exponential
	// backoff so an offline owner isn't retried on every sweep.
	hasTailcat := false
	if c.Database != nil {
		if rp, lerr := c.Database.GetRemoteProjectByID(rpID); lerr == nil && rp != nil && rp.TailcatAddr != "" {
			hasTailcat = true
		}
	}
	if hasTailcat {
		st.delay = 5 * time.Second
	} else if st.delay == 0 {
		st.delay = 1 * time.Minute
	} else {
		st.delay *= 2
	}
	if st.delay > bridgePullMaxBackoff {
		st.delay = bridgePullMaxBackoff
	}
	c.autoSyncBackoff[rpID] = st
	slog.Warn("auto-sync: pull failed, backing off", "rp_id", rpID,
		"retry_in", st.delay.String(), "error", err)
}

func (c *SyncClient) resetAutoSyncBackoff(rpID int64) {
	delete(c.autoSyncBackoff, rpID)
}

// RegisterBridgeMirror turns a remote project into a bridge mirror towards the
// owner backed by the local project localProjectID. It marks the rp as bridge,
// enables auto-apply for unconditional mirroring, and records the mapping so
// the forward loop can route queued pushes to the owner.
//
// F-05: a (re-)register heals the row. Re-invites store fresh credentials
// through the accept paths, but the pull loop's in-memory backoff and
// auth-attention flag would otherwise pin the row for up to 30m; resetting
// both here makes the next tick retry with the fresh credentials.
func (c *SyncClient) RegisterBridgeMirror(rpID int64, localProjectID int64) error {
	if _, err := c.Database.RegisterBridgeMirror(rpID, localProjectID); err != nil {
		return err
	}
	c.ResetBridgeAuth(rpID)
	return nil
}

// AutoSyncIntervalDefault es el intervalo por defecto si no hay setting guardado.
const AutoSyncIntervalDefault = 30 * time.Second

// AutoSyncInterval es el intervalo actual de auto-sync. Se inicializa con el
// default y se sobrescribe con el valor guardado en settings al arrancar, o
// manualmente vía el slider de rendimiento (/api/settings/autosync-interval).
var AutoSyncInterval = AutoSyncIntervalDefault

// GetAutoSyncIntervalFromSettings lee el intervalo guardado en la BD de settings.
// Devuelve el default si no hay valor o no es parseable.
func GetAutoSyncIntervalFromSettings(database *db.Database) time.Duration {
	if database == nil {
		return AutoSyncIntervalDefault
	}
	v, err := database.GetSetting("autosync_interval_seconds")
	if err != nil || v == "" {
		return AutoSyncIntervalDefault
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return AutoSyncIntervalDefault
	}
	return time.Duration(n) * time.Second
}
