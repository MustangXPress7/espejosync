// 24.14-05 (D-24.14-06/07): transfer panel render + store + row actions
// moved verbatim out of app.js. Same payloads (apiRaw timeout:0 + chained
// abort signal, owned by transfer-actions.js), same toast texts and ack
// timing (INV-12), same row buttons (INV-13), single 500 ms store timer.
// The store subscriptions and the manual-transfer bridge stay top-level
// verbatim (same boot timing as app.js); initTransferActions() registers
// the delegated act_136/137/109 + backup-row actions and the shell invokes
// it beside the other feature inits. esbuild inlines this module
// into the app.js bundle (no window exposure, no second timer).
import { apiRaw } from '../../core/api.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { delegateActions } from '../../core/actions.js';
import { showToast } from '../../ui/toast.js';
import { escapeHtml } from '../../lib/escape.js';
import { formatBytes, renderEmptyState } from '../../ui/render-helpers.js';
import { bindDialogClose } from '../ui/app-modals.js';
import { renderConnectionBlocksState as _renderConnectionBlocksState } from '../server/server-dashboard.js';
import {
    buildTransferRows,
    resolveRowStatus,
    STATUS_LABELS,
    NEUTRAL_SPEED,
    dismissed as transferDismissed,
    transferFailureCause,
    sourceDisplayLabel,
    formatSpeed,
} from './transfer-panel.js';
import { showSyncCompletedToast } from './sync-toast.js';
import { getWorkspaceCopyLabel, renderWorkspaceCopiaRow } from './parking-view.js';
import {
    cancelParkingEntry,
    pushRemoteChanges,
    pullRemoteChanges,
    restoreBackup,
    downloadBackup,
    deleteBackup,
} from './transfer-actions.js';

export function setTransferProjectsCache(projects) {
    transferProjectsCache = Array.isArray(projects) ? projects : [];
}

async function queryTransferStatus(kind, id) {
    try {
        const resp = await apiRaw(`/api/remote-projects/${kind}/status?id=${encodeURIComponent(id)}`);
        if (!resp.ok) return { ok: false, active: false, status: {} };
        const st = await resp.json();
        return { ok: true, active: st && st.active === true, status: st || {} };
    } catch (_) {
        return { ok: false, active: false, status: {} };
    }
}

function resetTransferAttempt(id) {
    const key = String(id);
    transferActionResults[key] = null;
    transferActivityCache[key] = [];
    transferActivityLoaded.delete(key);
}

function hasCachedTransferConclusion(list) {
    const entries = Array.isArray(list) ? list.filter(Boolean) : [];
    return entries.some(entry => {
        const type = transferActivityType(entry);   // function declaration; initialized before tick runs
        return /^sync_(push|pull)_(failed|received|success|completed)$/.test(type);
    });
}

// 22-04 (D-13): single source of transfer progress. ONE timer polls the
// status endpoint for every active transfer; the toast and the per-
// connection blocks are subscribers that re-render from this shared state
// and never issue their own progress request, so both surfaces show the
// same numbers by construction.
export const transferStore = {
    state: {},       // { [rpId]: status payload from /api/remote-projects/push/status }
    subscribers: [],
    timer: null,
    skipTicks: 0,    // error backoff: ticks to skip before retrying
    errorStreak: 0,
    reseedCounter: 0,        // 24.15-01 (D-24.15-01): ticks since boot seed
    reseedInFlight: false,   // guards overlapping async reseeds (500 ms timer does not await)
    reseedEnabled: false,    // set by the boot seed; keeps the single timer alive
    reseedEveryTicks: 20,    // reseed cadence: every 20 ticks = 10 s
    completionCallbacks: {},   // { [id]: [fn,...] } run once when a transfer goes inactive

    subscribe(fn) {
        if (typeof fn === 'function' && !this.subscribers.includes(fn)) this.subscribers.push(fn);
    },

    // Register a one-shot callback fired when `id` reports `active:false`.
    // No second timer; piggybacks on the single shared poll.
    onCompleteOnce(id, fn) {
        if (typeof fn !== 'function') return;
        const key = String(id);
        if (!this.completionCallbacks[key]) this.completionCallbacks[key] = [];
        this.completionCallbacks[key].push(fn);
    },

    flushCompletion(id) {
        const key = String(id);
        const callbacks = this.completionCallbacks[key] || [];
        delete this.completionCallbacks[key];
        for (const fn of callbacks) {
            try { Promise.resolve(fn()).catch(() => {}); } catch (_) { /* best effort */ }
        }
    },

    // Canonical store key: legacy String(rpId) by default; when the backend
    // emits detailed source/direction/session_id, key by those so one row per
    // transfer coexists with the legacy rpId row.
    transferStoreKey(id, source, direction, sessionID) {
        const rpKey = String(id);
        if (!source && !direction && !sessionID) return rpKey;
        return `${rpKey}|${source || ''}|${direction || ''}|${sessionID || ''}`;
    },

    startPolling(id, phase, source, direction, sessionID) {
        const key = this.transferStoreKey(id, source, direction, sessionID);
        const prev = this.state[key] || {};
        const startingNewAttempt = !this.state[key] || prev.active === false;
        // Every transferStore.startPolling caller starts from clean per-attempt
        // evidence when a previous attempt is idle; never reuse stale ok/error.
        if (startingNewAttempt) resetTransferAttempt(key);
        // WR-02: a genuinely new attempt (a real push/pull direction, as
        // opposed to the phase-null boot seed / reseed probes) clears any
        // prior dismissal for this project, so a later transfer of a
        // dismissed/cleared project shows again in the same session. The
        // periodic reseed still skips dismissed ids before probing, so
        // probes cannot resurrect a deleted row; and clear() (invoked by
        // transferClearCompleted after dismissing) never reaches this code,
        // keeping the anti-resurrection ordering intact.
        if (startingNewAttempt && (phase === 'push' || phase === 'pull')) {
            try {
                if (typeof transferDismissed !== 'undefined' && transferDismissed) {
                    transferDismissed.delete(String(id));
                    transferDismissed.delete(key);
                }
            } catch (_) { /* extracted-store harnesses may omit the set */ }
            try {
                if (typeof transferCleared !== 'undefined' && transferCleared && transferCleared.has(String(id))) {
                    transferCleared.delete(String(id));
                    transferCleared.delete(key);
                    if (typeof persistTransferCleared === 'function') persistTransferCleared();
                }
            } catch (_) { /* see above */ }
        }
        if (startingNewAttempt) {
            const entry = {
                ...prev,
                active: true,
                idle: false,
                phase: phase || (prev.phase === 'push' || prev.phase === 'pull' ? prev.phase : null),
                initial: true,
                sawActive: false,
                startedAt: Date.now(),
                rpId: id,
            };
            if (source) entry.source = source;
            // S4: a genuinely new push/pull attempt must never inherit the
            // previous attempt's direction or bytes. The showTransferToast
            // path passes no direction, so direction derives from the phase
            // here; without this, a push started after any pull kept
            // direction='pull' and buildTransferRows painted "↓ bajando"
            // (at the previous attempt's bytes) until the first live tick.
            // An explicit direction param (compound-keyed callers passing
            // 'upload'/'download') still wins. Phase-null boot/reseed probes
            // keep the settled row's bytes, but normalize direction to the
            // retained phase so a stale alias cannot repaint backwards.
            if (phase === 'push' || phase === 'pull') {
                entry.direction = direction || phase;
                entry.bytes = 0;
                entry.total = 0;
                delete entry.resolvedStatus;
            } else if (!direction && (prev.phase === 'push' || prev.phase === 'pull')) {
                entry.direction = prev.phase;
            } else if (direction) {
                entry.direction = direction;
            }
            if (sessionID) entry.session_id = sessionID;
            this.state[key] = entry;
        } else if (phase && prev.phase !== phase) {
            // S4: same reset on an already-active entry whose phase switches
            // (e.g. reseed probe flips pull→push): direction follows the new
            // phase and inherited bytes/conclusion are dropped, never painted.
            const switched = { ...prev, phase, direction: direction || phase, bytes: 0, total: 0 };
            delete switched.resolvedStatus;
            this.state[key] = switched;
        }
        this.ensureTimer();
    },

    // 24.15-01 (D-24.15-01): the store's single 500 ms timer, extracted so
    // the boot seed can arm it even with zero projects. Still the only
    // setInterval inside this block (gate test pins it).
    ensureTimer() {
        if (!this.timer) this.timer = setInterval(() => this.tick(), 500);
    },

    stopPolling(id) {
        // Keep resolved inactive rows for the global panel. Explicit cleanup
        // stops callbacks; dismiss/retry are UI-only and do not call this on a
        // failed transfer. `active:false` is a resolved transfer, not deletion.
        delete this.completionCallbacks[String(id)];
        this.maybeStop();
    },

    // 24.5-GAP: "eliminar descargas completadas" removes the row AND its
    // in-memory status so no later poll can resurrect it. No file is touched
    // and no endpoint is called; this is UI/state hygiene only (INV-18).
    clear(id) {
        const key = String(id);
        delete this.state[id];
        delete this.completionCallbacks[key];
        if (typeof resetTransferAttempt === 'function') resetTransferAttempt(key);
        if (typeof transferActionResults === 'object' && transferActionResults) delete transferActionResults[key];
        if (typeof transferActivityCache === 'object' && transferActivityCache) delete transferActivityCache[key];
        if (typeof transferActivityLoaded === 'object' && transferActivityLoaded) transferActivityLoaded.delete(key);
        this.maybeStop();
    },

    hasPollingWork() {
        // Consistent with tick()'s poll filter: only plain numeric rpId
        // entries are ever polled (WR-05). Compound keys and manual entries
        // carry no polling work for this timer.
        return Object.entries(this.state).some(([key, st]) =>
            st && st.active !== false && /^\d+$/.test(key) && !st.manual);
    },

    maybeStop() {
        // 24.15-01 (D-24.15-01): once reseeding is enabled the timer must
        // stay alive even with no active work, or background transfers
        // would never be discovered. The skipTicks/errorStreak reset below
        // only runs on this pre-enable destruction path.
        if (this.timer && !this.reseedEnabled && !this.hasPollingWork()) {
            clearInterval(this.timer);
            this.timer = null;
            this.skipTicks = 0;
            this.errorStreak = 0;
        }
    },

    publish() {
        this.subscribers.forEach(fn => fn(this.state));
    },

    async tick() {
        // Error backoff owns the tick first: during skipTicks there is no
        // reseed and no network (24.15-01 backoff ownership).
        if (this.skipTicks > 0) { this.skipTicks--; return; }
        // 24.15-01 (D-24.15-01): every reseedEveryTicks cycles, re-discover
        // background transfers from the backend on this same single timer.
        // The 500 ms interval does not await this promise, so the
        // reseedInFlight guard is mandatory against overlapping reseeds.
        this.reseedCounter++;
        if (this.reseedEnabled && !this.reseedInFlight
            && this.reseedCounter % this.reseedEveryTicks === 0) {
            this.reseedInFlight = true;
            try {
                await reseedTransferIdsFromRemoteProjects();
            } finally {
                this.reseedInFlight = false;
            }
        }
        // Ids are recomputed after the reseed so a just-discovered transfer
        // is polled in this same tick; an idle tick with no reseed due
        // returns silently without network or publish. Only plain numeric
        // rpId keys are polled (WR-05): compound keys would 400 forever on
        // the status endpoint and manual entries live in the local id space
        // (their progress arrives through the manual-transfer bridge).
        const ids = Object.keys(this.state).filter(id =>
            this.state[id] && this.state[id].active !== false && /^\d+$/.test(id) && !this.state[id].manual);
        if (ids.length === 0) { this.maybeStop(); return; }
        let hadError = false;
        for (const id of ids) {
            const key = String(id);
            const prev = this.state[id] || {};
            // Both transports are queried for every known rpID. `?id=` is the
            // server contract; ids come only from role-filtered remote projects
            // plus transfers started in this session.
            const [push, pull] = await Promise.all([
                queryTransferStatus('push', id),
                queryTransferStatus('pull', id),
            ]);
            if (!push.ok || !pull.ok) {
                // A transient poll error keeps the last known state; it never
                // blanks progress, marks success, or marks failure by itself.
                hadError = true;
                continue;
            }
            this.errorStreak = 0;

            // 24.15-08 (G-24.15-4D): each live direction materializes in its
            // OWN compound entry (transferStoreKey from the payload's
            // source/direction/session_id), so push+pull in flight at the
            // same time paint two independent bars. The plain numeric entry
            // survives only as the polling/settle anchor (flagged `anchor`):
            // polling stays numeric-only (WR-05) and the settle path below
            // keeps its per-id evidence logic; the anchor never renders
            // alongside compound rows (buildTransferRows skips it).
            const liveReports = [];
            if (push.active) liveReports.push({ endpoint: 'push', status: push.status });
            if (pull.active) liveReports.push({ endpoint: 'pull', status: pull.status });
            const hasLiveReport = liveReports.length > 0;
            // Legacy inference below (`prev.sawActive`) refers to any live report.
            var activeStatus = hasLiveReport ? liveReports[0].status : null;

            if (hasLiveReport) {
                // A currently active attempt invalidates any stale POST
                // `ok` / `error`; matching sync_* evidence wins over old results.
                transferActionResults[key] = null;
                const liveCompoundKeys = new Set();
                let anchorWritten = false;
                for (const report of liveReports) {
                    const liveStatus = report.status || {};
                    // 24.15-05 (G-24.15-3e): direction/phase come from THIS live
                    // report (the direction-specific status endpoint that just
                    // answered active), never from historical cached activity.
                    const liveDirection = liveStatus.direction
                        || (liveStatus.phase === 'push' || liveStatus.phase === 'upload' ? 'push'
                        : liveStatus.phase === 'pull' || liveStatus.phase === 'download' ? 'pull' : null);
                    const livePhase = liveStatus.phase === 'push' || liveStatus.phase === 'pull'
                        ? liveStatus.phase
                        : (liveDirection === 'push' || liveDirection === 'upload') ? 'push'
                        : (liveDirection === 'pull' || liveDirection === 'download') ? 'pull'
                        : report.endpoint;
                    const directionForKey = liveDirection || report.endpoint;
                    const compoundKey = this.transferStoreKey(
                        id, liveStatus.source || '', directionForKey, liveStatus.session_id || '');
                    liveCompoundKeys.add(compoundKey);
                    this.state[compoundKey] = {
                        ...(this.state[compoundKey] || {}),
                        ...liveStatus,
                        direction: directionForKey,
                        phase: livePhase,
                        active: true,
                        sawActive: true,
                        initial: false,
                        rpId: id,
                    };
                    if (!anchorWritten) {
                        this.state[id] = {
                            ...liveStatus,
                            direction: directionForKey,
                            phase: livePhase,
                            active: true,
                            sawActive: true,
                            initial: false,
                            anchor: true,
                        };
                        anchorWritten = true;
                    }
                }
                // Compound siblings whose direction is no longer live are
                // stale: mark them inactive (a later settle overwrites their
                // conclusion) so they cannot paint a frozen phantom bar
                // beside the live direction.
                for (const siblingKey of Object.keys(this.state)) {
                    if (!siblingKey.startsWith(key + '|') || liveCompoundKeys.has(siblingKey)) continue;
                    const stale = { ...this.state[siblingKey], active: false, idle: true };
                    delete stale.resolvedStatus;
                    this.state[siblingKey] = stale;
                }
                if (
                    transferActivityLoaded.has(key) &&
                    hasCachedTransferConclusion(transferActivityCache[key] || [])
                ) {
                    await ensureTransferActivity(id, true);   // pick up newer failed/success events
                }
                continue;
            }

            // `active:false` means "not in flight", not success. Resolve from
            // real ack / durable activity; retain the row instead of deleting.
            this.state[id] = { ...prev, active: false };
            const activityForId = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
            const actionResult = transferActionResults[key] || null;
            // 24.15-05 (G-24.15-3b): a stale resolvedStatus from a previous
            // attempt (carried in by the spread above) must never decide
            // this settle — every resolution view below is built WITHOUT it,
            // so the persisted conclusion always comes from current evidence.
            const viewWithoutResolvedStatus = (view) => {
                const stripped = { ...(view || {}) };
                delete stripped.resolvedStatus;
                return stripped;
            };
            let resolved;
            try {
                resolved = resolveRowStatus(viewWithoutResolvedStatus(this.state[id]), activityForId, actionResult);
            } catch (_) {
                resolved = { status: 'fallido', cause: transferFailureCause(this.state[id], actionResult) };
            }
            if (
                resolved.status === 'fallido' ||
                resolved.status === 'reintentando' ||
                Boolean(transferActionResults[key])
            ) {
                await ensureTransferActivity(id, transferActivityLoaded.has(key));   // refresh matching sync_* evidence
            }
            // Post-refresh recompute (24.15-05): the provisional above only
            // decides whether to refresh. The conclusion that gets persisted
            // is ALWAYS recomputed from the activity cache as this tick left
            // it — never from the pre-refresh cache — so success evidence
            // that arrives in this tick's own refresh settles 'completado'
            // instead of degrading to 'neutral' (INV-12).
            try {
                resolved = resolveRowStatus(
                    viewWithoutResolvedStatus(this.state[id]),
                    Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [],
                    actionResult,
                );
            } catch (_) {
                resolved = { status: 'fallido', cause: transferFailureCause(this.state[id], actionResult) };
            }
            const currentPhase = this.state[id] && this.state[id].phase;
            // 24.15-05 (G-24.15-3e): historical inference is legacy-only. It
            // runs only when NO live report ever arrived for this id (no
            // sawActive from a previous tick and no active status now);
            // once a live report exists, its direction/phase is authoritative
            // and cached failures of the other direction cannot flip the
            // row to "bajando".
            if (!prev.sawActive && !activeStatus && currentPhase !== 'push' && currentPhase !== 'pull') {
                const inferredPhase = inferTransferPhaseFromActivity(transferActivityCache[key] || []);
                if (inferredPhase) this.state[id] = { ...this.state[id], phase: inferredPhase };
            }

            // A boot probe over every remote project must not invent a failed
            // transfer for an idle project. Known in-session transfers,
            // matching durable sync events, or real action results are needed.
            // 24.15-11 (S1): *_started is in-progress evidence, never a
            // conclusion — the handlers log sync_push_started /
            // sync_pull_started BEFORE the client runs, so counting them
            // defeated the start grace below and settled the attempt
            // blind on the first inactive poll (emitter invisible until
            // the 10 s reseed). Relevant-for-settle activity excludes them.
            let relevantActivity = (transferActivityCache[key] || []).filter(entry => {
                if (!entry) return false;
                const type = transferActivityType(entry);
                return TRANSFER_ACTIVITY_ACTIONS.has(type) && !type.endsWith('_started');
            });
            const hadRealTransfer =
                prev.phase === 'push' || prev.phase === 'pull' ||
                Boolean(transferActionResults[key]);
            // Grace window for a just-started tracked transfer (e.g. auto-sync pull):
            // the server may still be in manifest/delta before the first
            // ReportTransfer makes /status active. Do not flush a false completion
            // on the first inactive poll; keep polling until we see it active or a
            // real conclusion/evidence appears, or the grace expires.
            const neverSawActive = !prev.sawActive;
            const withinStartGrace = neverSawActive && (Date.now() - (prev.startedAt || 0) < 60000);
            if (hadRealTransfer && withinStartGrace && !actionResult && relevantActivity.length === 0) {
                // Refresh activity so a fast-completing transfer can resolve early.
                await ensureTransferActivity(id, transferActivityLoaded.has(key));
                relevantActivity = (transferActivityCache[key] || []).filter(entry => {
                    if (!entry) return false;
                    const type = transferActivityType(entry);
                    return TRANSFER_ACTIVITY_ACTIONS.has(type) && !type.endsWith('_started');
                });
                if (relevantActivity.length === 0) {
                    this.state[id] = { ...prev, active: true, initial: true, idle: false };
                    continue;
                }
                // Fall through to normal resolution with refreshed evidence.
                const refreshedForId = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
                try { resolved = resolveRowStatus(viewWithoutResolvedStatus(this.state[id]), refreshedForId, actionResult); }
                catch (_) { resolved = { status: 'fallido', cause: 'No se pudo completar la transferencia.' }; }
            }
            const realFailure = Boolean(actionResult && actionResult.error) ||
                (transferActivityCache[key] || []).some(entry => isCurrentAttemptFailure(entry, prev.startedAt));
            // Inactive + no current failure evidence is NOT a failure. Never render
            // a row as "fallido" unless there is real failure evidence (INV-12):
            // an honest successful transfer must not announce "No se pudo completar
            // la transferencia."
            const resolvedStatus = resolved.status === 'fallido' && !realFailure ? 'neutral' : resolved.status;
            const sawActive = Boolean(prev.sawActive);
            const cleanTerminal = resolvedStatus === 'completado' ||
                (resolvedStatus === 'fallido' && realFailure);
            // Una fila con fase push/pull solo se retira como idle cuando hay
            // conclusión clara: completado con acento real, o fallido con
            // evidencia actual. Sin conclusión, se mantiene visible aunque el
            // servidor no reporte active:true (común en subidas push).
            const shouldRetire = cleanTerminal;
            // 24.15-05 (G-24.15-3b): persist the post-refresh conclusion on
            // EVERY settled row, not only clean terminals — the render
            // consumes resolvedStatus as the single terminal source, and a
            // settle degraded to 'neutral' must never fall back to the old
            // "fallido" default. A probe with no real attempt (never active,
            // no action result, no relevant activity) also settles idle so
            // the render hides it instead of painting a phantom failure.
            const noRealAttempt = !sawActive && !actionResult && relevantActivity.length === 0;
            this.state[id] = { ...this.state[id], resolvedStatus: resolvedStatus };
            if (shouldRetire || noRealAttempt) {
                this.state[id] = { ...this.state[id], idle: true, resolvedStatus: resolvedStatus };
            }
            // 24.15-08 (G-24.15-4D): both endpoints read inactive, so every
            // per-direction compound entry for this id settles with the same
            // per-id conclusion. A completed conclusion retires those rows
            // automatically in the render; a stale TTL pull sibling settles
            // inactive here instead of repainting «bajando» forever.
            for (const siblingKey of Object.keys(this.state)) {
                if (!siblingKey.startsWith(key + '|')) continue;
                this.state[siblingKey] = {
                    ...this.state[siblingKey],
                    active: false,
                    idle: this.state[id].idle === true ? true : (this.state[siblingKey].idle === true),
                    resolvedStatus: resolvedStatus,
                };
            }
            this.flushCompletion(id);
        }
        if (hadError) {
            // Back off instead of hammering a failing request, and keep the
            // last known state: a transient error must never blank the
            // display, because an emptied progress reads as "nothing is
            // happening" — the exact failure this store exists to remove.
            this.errorStreak = Math.min(this.errorStreak + 1, 5);
            this.skipTicks = this.errorStreak;
        }
        this.maybeStop();
        this.publish();
    }
};

// Toast subscriber: renders from the shared state. It never fetches.
let activeToastTransferId = null;
// Abort controllers for in-flight push/pull/upload transfers, keyed by
// transferStore key (rpId or compound id|source|direction|session_id).
// Lets close-guard and per-row cancel interrupt real requests.
export const transferAborts = new Map();

export function renderTransferToastState(state) {
    const toast = document.getElementById('transfer-toast');
    if (!toast || activeToastTransferId === null) return;
    const st = state[activeToastTransferId];
    if (!st) {
        toast.classList.add('hidden');
        return;
    }
    toast.classList.remove('hidden');
    if (st.initial) { setTransferBar(0, st.phase); return; }
    const pct = st.total > 0 ? Math.min(100, Math.round(st.bytes * 100 / st.total)) : null;
    const via = st.transport === 'p2p' ? ' (P2P)' : '';
    document.getElementById('transfer-toast-text').textContent =
        `${st.phase === 'push' ? 'Enviando' : 'Recibiendo'}${via}… ` +
        (pct !== null ? `${pct}% · ` : '') +
        formatBytes(st.bytes) + (st.total > 0 ? ` / ${formatBytes(st.total)}` : '');
    setTransferBar(pct === null ? -1 : pct, st.phase);
}

export function showTransferToast(id, phase) {
    const key = String(id);
    const toast = document.getElementById('transfer-toast');
    setTransferBar(0, phase);
    activeToastTransferId = id;
    if (toast) toast.classList.remove('hidden');
    resetTransferAttempt(key);   // per-attempt action result + activity are never inherited
    transferStore.startPolling(id, phase);
    renderTransferPanelState(transferStore.state);
}

export function hideTransferToast(id, transferResult = null, phase = null) {
    if (activeToastTransferId === id || activeToastTransferId === String(id)) activeToastTransferId = null;
    const toast = document.getElementById('transfer-toast');
    if (toast) toast.classList.add('hidden');
    if (transferResult !== null) {
        return settleTransfer(id, phase, transferResult);   // returns promise; callers may await
    }
    renderTransferPanelState(transferStore.state);
    return Promise.resolve();
}

// Interrumpe una transferencia en curso de forma honesta:
// 1. Petición en vuelo (push/pull/upload): aborta el AbortController local.
// 2. Entrada aparcada (parked): cancelación real vía POST /api/parking/cancel.
// 3. Sin medio de interrupción: avisa honestamente que el servidor sigue
//    ejecutando la transferencia (sin inventar éxito). No hay toast de éxito.
function cancelTransfer(key) {
    const k = String(key);
    const st = transferStore.state[k];
    if (!st) {
        showToast('No se encontró la transferencia', 'error');
        return;
    }
    const ctl = transferAborts.get(k);
    if (ctl && !ctl.signal.aborted) {
        ctl.abort();
        transferAborts.delete(k);
        showToast('Transferencia interrumpida', 'info');
        renderTransferPanelState(transferStore.state);
        return;
    }
    if (st.parked) {
        const parkingId = /^\d+$/.test(k) ? Number(k) : (st.rpId != null ? Number(st.rpId) : null);
        if (Number.isFinite(parkingId) && parkingId > 0) {
            cancelParkingEntry(parkingId, st.source || '');
            renderTransferPanelState(transferStore.state);
            return;
        }
    }
    showToast('No se pudo interrumpir la transferencia; el servidor sigue ejecutándola.', 'warning');
}

function setTransferBar(pct, phase) {
    const fill = document.getElementById('transfer-bar-fill');
    if (!fill) return;
    if (pct < 0 || pct === undefined) {
        fill.style.width = '30%';
        fill.classList.add('indeterminate');
    } else {
        fill.classList.remove('indeterminate');
        fill.style.width = pct + '%';
    }
}

// ==== 24.5-01: global transfer panel (third transferStore subscriber) ====
// Fixed panel mounted on <body>; one row per rpId; renders from shared state.
// Never fetches, never creates a timer, never uses innerHTML with backend
// data; every backend string reaches the DOM through textContent. `formatBytes`
// shapes byte counts; names come from `project_name` on /api/remote-projects.

let transferProjectsCache = [];
let transferActivityCache = {};      // { [rpId]: sync activity scoped to this transfer }
let transferActionResults = {};     // { [rpId]: POST ack/error evidence for this session }
let transferActivityLoaded = new Set();   // one /api/activity query per rpID per attempt
let transferAnnouncedStatuses = new Map();

function panelStatusLabel(status) {
    return STATUS_LABELS[status] || STATUS_LABELS.neutral;
}

function panelDirectionLabel(direction) {
    if (direction === 'subiendo') return 'Subida';
    if (direction === 'bajando') return 'Bajada';
    return 'Progreso';
}

function panelDirectionText(direction) {
    // Direction is carried by the arrow glyph + Spanish label, never by colour alone (GAP UI-SPEC).
    if (direction === 'subiendo') return '↑ subiendo';
    if (direction === 'bajando') return '↓ bajando';
    return 'sin dirección';
}

function formatTransferBytes(value) {
    const n = Number(value);
    return formatBytes(Number.isFinite(n) && n > 0 ? n : 0);
}

function pickRelevantTransfer(rows) {
    const priority = { fallido: 4, reintentando: 3, subiendo: 2, bajando: 2, completado: 1, neutral: 0 };
    let best = null;
    for (const row of rows) {
        if (!best || (priority[row.status] || 0) > (priority[best.status] || 0)) best = row;
    }
    return best;
}

function makePanelSpan(className, text) {
    const span = document.createElement('span');
    span.className = className;
    span.textContent = text == null ? '' : String(text);
    return span;
}

function renderTransferPanelRow(row) {
    const li = document.createElement('li');
    li.className = 'transfer-panel-row';
    li.setAttribute('data-rp-id', String(row.rpId));
    // S4: DOM identity is the FULL row key (row.id, the compound store key),
    // not rpId alone — tick materializes one row per live direction, and
    // rpId-only keying collapsed push+pull into a single <li>.
    li.setAttribute('data-row-key', String(row.id !== undefined && row.id !== null ? row.id : row.rpId));

    const head = document.createElement('div');
    head.className = 'transfer-panel-row-head';
    head.appendChild(makePanelSpan('transfer-panel-name', ''));
    head.appendChild(makePanelSpan('transfer-panel-direction', ''));
    head.appendChild(makePanelSpan('transfer-panel-row-status', ''));
    li.appendChild(head);

    const progress = document.createElement('progress');
    progress.className = 'transfer-panel-progress';
    progress.max = 100;
    progress.setAttribute('max', '100');
    progress.setAttribute('aria-label', '');
    li.appendChild(progress);

    const meta = document.createElement('div');
    meta.className = 'transfer-panel-meta';

    const bytesTotal = document.createElement('div');
    bytesTotal.className = 'transfer-panel-bytes';
    meta.appendChild(bytesTotal);

    const pctLine = document.createElement('div');
    pctLine.className = 'transfer-panel-pct';
    meta.appendChild(pctLine);

    const speed = document.createElement('div');
    speed.className = 'transfer-panel-speed';
    meta.appendChild(speed);
    li.appendChild(meta);
    // `row.speed` is produced by formatSpeed from real byte/time samples;
    // `—` means no reliable sample, while `0 B/s` means real zero throughput;
    // `< 1 B/s` is a proven positive rate below displayed precision.

    updateTransferPanelRow(li, row);
    return li;
}

function updateTransferPanelRow(li, row) {
    const status = row.status || 'neutral';
    li.className = 'transfer-panel-row transfer-panel-row--' + status;
    li.setAttribute('data-rp-id', String(row.rpId));
    li.setAttribute('data-row-key', String(row.id !== undefined && row.id !== null ? row.id : row.rpId));   // S4: full compound row identity
    const dir = row.phase === 'push' ? 'push' : (row.phase === 'pull' ? 'pull' : '');
    li.dataset.direction = dir;
    li.classList.toggle('transfer-panel-row--push', dir === 'push');
    li.classList.toggle('transfer-panel-row--pull', dir === 'pull');

    li.querySelector('.transfer-panel-name').textContent = row.name == null ? '' : String(row.name);
    li.querySelector('.transfer-panel-direction').textContent = panelDirectionText(row.direction);
    li.querySelector('.transfer-panel-row-status').textContent = panelStatusLabel(row.status);

    // Origen de la transferencia (servidor / bridge / sync / bandeja / carga / descarga)
    // cuando el backend lo reporta; nunca una ruta absoluta ni dato inventado.
    const sourceEl = li.querySelector('.transfer-panel-source');
    if (row.source) {
        if (!sourceEl) {
            const s = document.createElement('span');
            s.className = 'transfer-panel-source';
            const head = li.querySelector('.transfer-panel-row-head');
            if (head) head.appendChild(s);
        }
        li.querySelector('.transfer-panel-source').textContent = sourceDisplayLabel(row.source);
    } else if (sourceEl) {
        sourceEl.remove();
    }
    if (row.session_id) {
        li.setAttribute('title', `Transferencia ${row.id} · sesión ${row.session_id}`);
        li.setAttribute('aria-label', `${row.name} · ${panelDirectionText(row.direction)} · ${panelStatusLabel(row.status)}`);
    }

    const progress = li.querySelector('.transfer-panel-progress');
    progress.max = 100;
    progress.setAttribute('max', '100');
    progress.setAttribute('aria-label', `${panelDirectionLabel(row.direction)} de ${row.name}`);
    const pctKnown = row.pct !== null && row.pct !== undefined;
    if (pctKnown) {
        progress.value = row.pct;
        progress.setAttribute('value', String(row.pct));
    } else {
        progress.removeAttribute('value');   // native indeterminate; never invented 0%
    }

    const totalText = row.total > 0 ? ` / ${formatTransferBytes(row.total)}` : '';
    li.querySelector('.transfer-panel-bytes').textContent = `${formatTransferBytes(row.bytes)}${totalText}`;
    li.querySelector('.transfer-panel-pct').textContent = pctKnown ? `${row.pct}%` : NEUTRAL_SPEED;
    li.querySelector('.transfer-panel-speed').textContent = `Velocidad: ${row.speed || NEUTRAL_SPEED}`;

    let cause = li.querySelector('.transfer-panel-cause');
    if (row.cause) {
        if (!cause) {
            cause = document.createElement('div');
            cause.className = 'transfer-panel-cause';
            const actions = li.querySelector('.transfer-panel-row-actions');
            if (actions) li.insertBefore(cause, actions);
            else li.appendChild(cause);
        }
        cause.textContent = String(row.cause);   // honest cause; never markup
    } else if (cause) {
        cause.remove();
    }

    const idText = String(row.rpId);
    // S4: reason-span ids derive from the full row key so two coexisting
    // rows for one rpId (push + pull compounds) never duplicate the same
    // aria-describedby id. Legacy rows (row.id === String(rpId)) unchanged.
    const idKey = String(row.id !== undefined && row.id !== null ? row.id : row.rpId).replace(/[^a-zA-Z0-9_-]/g, '-');
    const retryDirectionKnown = row.phase === 'push' || row.phase === 'pull';
    // D-24.15-03 (INV-12/13, INV-18 pruning): a fallido row shows exactly one
    // primary action — Reintentar when the direction is known, Ocultar aviso
    // when it is not — never both, and never a disabled Reintentar with its
    // reason in a terminal state. Active statuses keep today's behaviour.
    const renderRetry = ['subiendo', 'bajando', 'reintentando'].includes(row.status) ||
        (row.status === 'fallido' && retryDirectionKnown);
    const renderDismiss = row.status === 'completado' ||
        (row.status === 'fallido' && !retryDirectionKnown);
    let actions = li.querySelector('.transfer-panel-row-actions');

    if ((renderRetry || renderDismiss) && !actions) {
        actions = document.createElement('div');
        actions.className = 'transfer-panel-row-actions';
        li.appendChild(actions);
    }

    let retry = actions ? actions.querySelector('.transfer-panel-retry') : null;
    if (renderRetry && !retry) {
        retry = document.createElement('button');
        retry.type = 'button';
        retry.className = 'transfer-panel-retry';
        retry.textContent = 'Reintentar';   // rendered inertly; accessible name extended in place
        actions.appendChild(retry);
    } else if (!renderRetry && retry) {
        retry.remove();
        retry = null;
    }

    let reason = actions ? actions.querySelector('.transfer-panel-retry-reason') : null;
    let retryDisabledReason = '';
    if (retry) {
        retry.type = 'button';
        retry.dataset.action = 'act_136';
        retry.dataset.op = 'retry';
        retry.dataset.id = idText;
        retry.textContent = 'Reintentar';
        retry.setAttribute('aria-label', `Reintentar transferencia de ${row.name}`);
        retryDisabledReason = retryReasonForStatus(row.status) ||
            (!retryDirectionKnown ? 'No se puede reintentar porque no se conoce la dirección.' : '');
        retry.disabled = row.status !== 'fallido' || !retryDirectionKnown;
        retry.title = retryDisabledReason || 'Reintentar esta transferencia';

        if (retryDisabledReason) {
            const reasonId = `transfer-retry-reason-${idKey}`;
            if (!reason) {
                reason = document.createElement('span');
                reason.className = 'transfer-panel-retry-reason';
                actions.appendChild(reason);
            }
            reason.id = reasonId;
            reason.textContent = retryDisabledReason;
            retry.setAttribute('aria-describedby', reasonId);
        } else {
            retry.removeAttribute('aria-describedby');
            if (reason) { reason.remove(); reason = null; }
        }

        // Keep retry → disabled reason → dismiss order stable without recreating retry.
        let dismissForOrder = actions.querySelector('.transfer-panel-dismiss');
        if (reason && dismissForOrder) actions.insertBefore(reason, dismissForOrder);
    } else if (reason) {
        reason.remove();
    }

    let dismiss = actions ? actions.querySelector('.transfer-panel-dismiss') : null;
    if (renderDismiss && !dismiss) {
        dismiss = document.createElement('button');
        dismiss.type = 'button';
        dismiss.className = 'transfer-panel-dismiss';
        actions.appendChild(dismiss);
    } else if (!renderDismiss && dismiss) {
        dismiss.remove();
        dismiss = null;
    }

    if (dismiss) {
        dismiss.type = 'button';
        dismiss.dataset.action = 'act_136';
        dismiss.dataset.op = 'dismiss';
        dismiss.dataset.id = idText;
        dismiss.textContent = 'Ocultar aviso';
        dismiss.setAttribute('aria-label', `Ocultar aviso de ${row.name}`);
        dismiss.title = 'Ocultar este aviso; no borra datos.';
    }

    // Interrumpir: sólo para transferencias activas con bytes en vuelo y un
    // medio real de interrupción (petición en vuelo o entrada aparcada).
    // INV-13: cuando no hay medio, el botón se renderiza deshabilitado con
    // motivo, nunca se oculta silenciosamente ni se promete lo que no se cumple.
    let cancelBtn = actions ? actions.querySelector('.transfer-panel-cancel') : null;
    const byteStatuses = ['subiendo', 'bajando', 'reintentando', 'iniciando'];
    // D-24.15-03: fallido is excluded explicitly — a terminal row never shows
    // Interrumpir or its reason, even while the attempt is still marked active.
    const renderCancel = row.status !== 'fallido' && row.active === true && byteStatuses.includes(row.status);
    const cancellable = renderCancel && (transferAborts.has(String(row.id)) || row.parked);
    if (renderCancel && !cancelBtn) {
        cancelBtn = document.createElement('button');
        cancelBtn.type = 'button';
        cancelBtn.className = 'transfer-panel-cancel';
        actions.appendChild(cancelBtn);
    } else if (!renderCancel && cancelBtn) {
        cancelBtn.remove();
        cancelBtn = null;
    }
    if (!renderCancel && actions) {
        // The cancel-reason span is a sibling of the button: removing the
        // button alone leaves the reason orphaned on a terminal row that
        // transitioned out of a byte status (the UAT pile). Prune it too.
        const orphanCancelReason = actions.querySelector('.transfer-panel-cancel-reason');
        if (orphanCancelReason) orphanCancelReason.remove();
    }
    if (cancelBtn) {
        cancelBtn.dataset.action = 'act_136';
        cancelBtn.dataset.op = 'cancel';
        // `data-id` es la clave completa del store (row.id): para claves
        // compuestas (id|source|direction|session_id) es el único valor bajo
        // el que cancelTransfer encuentra la entrada (WR-02). row.rpId solo
        // sirve para reintentar/ocultar, que requieren id numérico.
        cancelBtn.dataset.id = String(row.id);
        cancelBtn.textContent = 'Interrumpir';
        cancelBtn.setAttribute('aria-label', `Interrumpir transferencia de ${row.name}`);
        cancelBtn.disabled = !cancellable;
        cancelBtn.title = cancellable
            ? 'Interrumpir esta transferencia'
            : 'No se puede interrumpir esta transferencia desde aquí.';
        if (!cancellable) {
            const reasonId = `transfer-cancel-reason-${idKey}`;
            let reason = actions.querySelector('.transfer-panel-cancel-reason');
            if (!reason) {
                reason = document.createElement('span');
                reason.className = 'transfer-panel-cancel-reason';
                actions.appendChild(reason);
            }
            reason.id = reasonId;
            reason.textContent = cancelBtn.title;
            cancelBtn.setAttribute('aria-describedby', reasonId);
        } else {
            const reason = actions.querySelector('.transfer-panel-cancel-reason');
            if (reason) reason.remove();
            cancelBtn.removeAttribute('aria-describedby');
        }
    }

    // 24.5-GAP: a finished transfer can be removed for real (row + status),
    // without touching files. Reuses the single act_136 registry.
    // D-24.15-03: Eliminar stays only for completado; fallido rows prune it
    // (named INV-18 deletion for this phase).
    let clearBtn = actions ? actions.querySelector('.transfer-panel-clear') : null;
    const renderClear = row.status === 'completado';
    if (renderClear && !clearBtn) {
        clearBtn = document.createElement('button');
        clearBtn.type = 'button';
        clearBtn.className = 'transfer-panel-clear';
        actions.appendChild(clearBtn);
    } else if (!renderClear && clearBtn) {
        clearBtn.remove();
        clearBtn = null;
    }
    if (clearBtn) {
        clearBtn.dataset.action = 'act_136';
        clearBtn.dataset.op = 'clear';
        clearBtn.dataset.id = idText;
        clearBtn.textContent = 'Eliminar';
        clearBtn.setAttribute('aria-label', `Eliminar transferencia completada de ${row.name}`);
        clearBtn.title = 'Quitar la fila y limpiar su estado; no borra archivos.';
    }

    if (actions && actions.childNodes.length === 0) actions.remove();
}

function retryReasonForStatus(status) {
    if (status === 'subiendo') return 'No se puede reintentar mientras la transferencia está subiendo.';
    if (status === 'bajando') return 'No se puede reintentar mientras la transferencia está bajando.';
    if (status === 'reintentando') return 'La transferencia ya se está reintentando; espera a que termine.';
    return '';
}

function announceTransferPanelChanges(rows, liveRegion) {
    if (!liveRegion) return;
    const seen = new Set();
    for (const row of rows) {
        const key = String(row.rpId);
        seen.add(key);
        const prev = transferAnnouncedStatuses.get(key);
        if (prev !== row.status) {
            transferAnnouncedStatuses.set(key, row.status);
            if (row.status === 'completado' || row.status === 'fallido') {
                liveRegion.textContent = `${row.name}: ${panelStatusLabel(row.status)}`;
            }
        }
    }
    for (const key of [...transferAnnouncedStatuses.keys()]) {
        if (!seen.has(key)) transferAnnouncedStatuses.delete(key);
    }
}

const TRANSFER_ACTIVITY_ACTIONS = new Set([
    'sync_push_started', 'sync_push_failed', 'sync_push_received',
    'sync_push_success', 'sync_push_completed',
    'sync_pull_started', 'sync_pull_failed', 'sync_pull_received',
    'sync_pull_success', 'sync_pull_completed',
    // 24.15-05 (G-24.15-3b): background-pull success row; without it the
    // per-rpId activity cache filters the evidence out before resolution.
    'sync_completed',
]);

function transferActivityType(entry) {
    const raw = entry?.action ?? entry?.type ?? '';
    return typeof raw === 'string' ? raw : String(raw || '');
}

function transferEntryAt(entry) {
    const raw = entry?.created_at ?? entry?.createdAt ?? '';
    if (raw == null || raw === '') return 0;
    if (typeof raw === 'number') return Number.isFinite(raw) ? raw : 0;
    if (typeof raw === 'object' && typeof raw.getTime === 'function') {
        const value = raw.getTime();
        return Number.isFinite(value) ? value : 0;
    }
    const at = Date.parse(String(raw));
    return Number.isFinite(at) ? at : 0;
}

// A failure event only justifies a live "fallido" row when it belongs to the
// current attempt. Old durable `sync_*_failed` rows (or undated legacy ones)
// must not keep an idle project looking broken forever.
function isCurrentAttemptFailure(entry, startedAt) {
    if (!entry) return false;
    const type = transferActivityType(entry);
    if (type !== 'sync_push_failed' && type !== 'sync_pull_failed') return false;
    const at = transferEntryAt(entry);
    if (!at) return false;
    return !startedAt || at + 1000 >= startedAt;
}

function inferTransferPhaseFromActivity(activity) {
    const list = Array.isArray(activity) ? activity.filter(Boolean) : [];
    let bestType = '';
    let bestAt = 0;
    for (const entry of list) {
        const type = transferActivityType(entry);
        if (!/^sync_(push|pull)_/.test(type)) continue;
        // WR-06: reuse the tolerant transferEntryAt (numbers, Dates, SQLite
        // strings). Unknown timestamps (at === 0) mean unknown order: skip
        // them instead of tie-breaking to the last entry in list order, and
        // keep the first entry on exact ties (strict >).
        const at = transferEntryAt(entry);
        if (!at) continue;
        if (at > bestAt) { bestAt = at; bestType = type; }
    }
    if (bestType.startsWith('sync_push_')) return 'push';
    if (bestType.startsWith('sync_pull_')) return 'pull';
    return null;
}

function transferProjectName(id) {
    const key = String(id);
    // 24.15-05 (G-24.15-3d): two passes over the merged cache. Pass 1 matches
    // LOCAL rows (project_id == null, the /api/projects shape) by id, so a
    // remote row whose rp.id or project_id collides numerically with a
    // local id never shadows the local name — and the custodian's
    // path-scoped evidence (sync_push_received with path = local name)
    // survives filterTransferActivity. Pass 2 is the legacy OR, unchanged.
    for (const project of transferProjectsCache) {
        if (!project) continue;
        if (project.project_id == null && String(project.id) === key) {
            return project.project_name || project.name || '';
        }
    }
    for (const project of transferProjectsCache) {
        if (!project) continue;
        if (String(project.id) === key || String(project.project_id || '') === key) {
            return project.project_name || project.name || '';
        }
    }
    return '';
}

function activityMatchesRp(entry, id, projectName) {
    const key = String(id);
    const idFields = ['rpID', 'rpId', 'rp_id', 'remote_project_id', 'project_id', 'remoteProjectId'];
    for (const field of idFields) {
        if (entry?.[field] != null && String(entry[field]) === key) return true;
    }
    // 24.15-11 (FE-B/FE-D): accept one name or every name bound to this id.
    // Backend activity payloads carry only a path (never id fields), and a
    // local id colliding with a remote rp.id/project_id binds TWO names —
    // matching only the local-first name dropped the remote-named success
    // evidence and settled perfect transfers neutral.
    const names = Array.isArray(projectName) ? projectName : [projectName];
    for (const name of names) {
        if (name && entry?.path === name) return true;
        if (name && entry?.project_name === name) return true;
    }
    return false;
}

function filterTransferActivity(all, id) {
    const list = Array.isArray(all) ? all.filter(Boolean) : [];
    const relevant = list.filter(entry => TRANSFER_ACTIVITY_ACTIONS.has(transferActivityType(entry)));
    if (relevant.length === 0) return [];
    // 24.15-11 (FE-B/FE-D): collect EVERY cached name for this id (local
    // and colliding remote rows alike, kept side by side in the cache
    // since this fix) plus the legacy local-first name as fallback.
    const key = String(id);
    const names = new Set();
    for (const project of transferProjectsCache || []) {
        if (!project) continue;
        if (String(project.id) === key || String(project.project_id || '') === key) {
            const n = project.project_name || project.name || '';
            if (n) names.add(n);
        }
    }
    const fallbackName = transferProjectName(id);
    if (fallbackName) names.add(fallbackName);
    return relevant.filter(entry => activityMatchesRp(entry, id, [...names]));
}

async function ensureTransferActivity(id, force = false, render = true) {
    const key = String(id);
    if (!force && transferActivityLoaded.has(key)) return transferActivityCache[key] || [];
    transferActivityLoaded.add(key);   // query once per rpID, not once per render/tick
    let scoped = [];
    let querySucceeded = false;
    try {
        const resp = await apiRaw('/api/activity?type=sync');
        if (resp.ok) {
            const data = await resp.json().catch(() => ({}));
            const all = Array.isArray(data) ? data : (Array.isArray(data?.activities) ? data.activities : []);
            scoped = filterTransferActivity(all, id);
            querySucceeded = true;
        }
    } catch (e) {
        console.error('Transfer activity error:', e);
    }
    if (querySucceeded) {
        transferActivityCache[key] = scoped;
    }
    // Keep last known matching evidence on transient query failure; never
    // invent success or failure from a failed /api/activity request.
    if (render) renderTransferPanelState(transferStore.state);
    return Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
}

async function settleTransfer(id, phase, transferResult) {
    const key = String(id);
    const prev = transferStore.state[id] || {};
    const effectivePhase = phase || prev.phase || transferResult?.phase || null;
    transferStore.state[id] = { ...prev, active: false, phase: effectivePhase };
    transferActionResults[key] = transferResult
        ? { ...transferResult, created_at: transferResult.created_at || new Date().toISOString() }
        : null;

    // Reconcile final rendering with currently supplied matching `sync_*`
    // events; stale per-attempt `ok` / `error` cannot win by itself.
    try {
        await ensureTransferActivity(id, true, false);
    } catch (_) { /* cached evidence only; resolveRowStatus stays honest */ }

    // A settled attempt with no current failure evidence is finished, not
    // "fallido". Retire it so the panel/connection line stop claiming work.
    const activity = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
    const realFailure = Boolean(transferActionResults[key] && transferActionResults[key].error) ||
        activity.some(entry => isCurrentAttemptFailure(entry, prev.startedAt));
    transferStore.flushCompletion(key);
    if (!realFailure) {
        transferStore.state[id] = { ...transferStore.state[id], idle: true, resolvedStatus: 'completado' };
    }

    // 24.15-11 (fix 5): the compound sibling rows materialized by tick()
    // must settle with the same conclusion — settling only the anchor
    // left them rendering the stale pre-settle status (neutral/error)
    // beside a completado anchor. Mirrors the tick settle loop: clean
    // success retires siblings, real failure marks them fallido while
    // preserving each sibling's own idle flag.
    for (const siblingKey of Object.keys(transferStore.state)) {
        if (!siblingKey.startsWith(key + '|')) continue;
        const sibling = transferStore.state[siblingKey];
        if (!realFailure) {
            transferStore.state[siblingKey] = { ...sibling, active: false, idle: true, resolvedStatus: 'completado' };
        } else {
            transferStore.state[siblingKey] = { ...sibling, active: false, resolvedStatus: 'fallido' };
        }
    }

    renderTransferPanelState(transferStore.state);
    transferStore.maybeStop();
}

export async function seedTransferPollingFromRemoteProjects() {
    try {
        // 24.15-01 (D-24.15-01): the boot seed arms periodic reseeding and
        // the single timer even with zero projects, so transfers started
        // later (background autosync/pull) are discovered without a reload.
        transferStore.reseedEnabled = true;
        transferStore.ensureTimer();
        const resp = await apiRaw('/api/remote-projects');
        if (!resp.ok) return;
        const remoteProjects = await resp.json();
        const projects = Array.isArray(remoteProjects) ? remoteProjects : [];
        // 24.15-05 (G-24.15-3d): also seed hosted LOCAL projects on the
        // custodian. /api/projects is an existing gateMW endpoint (no new
        // surface); its failure keeps today's remote-only behavior.
        let localProjects = [];
        try {
            const localResp = await apiRaw('/api/projects');
            if (localResp.ok) {
                const localData = await localResp.json();
                localProjects = Array.isArray(localData) ? localData : [];
            }
        } catch (_) {
            localProjects = [];
        }
        // Merge into the name cache, locals first, deduped per row kind:
        // 24.15-11 (FE-B/FE-D) a colliding remote row (rp.id == local id)
        // is KEPT beside the local row — activity evidence arrives under
        // the remote name, so dropping it filtered success out and the
        // tick settled perfect transfers neutral. Row display still
        // prefers the local name (transferProjectName pass 1).
        const mergedProjects = [];
        const mergedKeys = new Set();
        for (const project of [...localProjects, ...projects]) {
            if (!project) continue;
            const dedupRaw = project.id ?? project.project_id;
            if (dedupRaw == null || dedupRaw === '') continue;
            const dedupKey = (project.project_id == null ? 'local:' : 'remote:') + String(dedupRaw);
            if (mergedKeys.has(dedupKey)) continue;
            mergedKeys.add(dedupKey);
            mergedProjects.push(project);
        }
        transferProjectsCache = mergedProjects;

        const knownIds = new Set();
        for (const project of mergedProjects) {
            if (!project) continue;
            const rawId = project.id ?? project.project_id;
            if (rawId == null || rawId === '') continue;
            const id = Number(rawId);
            if (!Number.isInteger(id)) continue;
            knownIds.add(String(id));
            // Direction is learned from real push/pull status; no phase or
            // transfer result is invented for an idle project.
            transferStore.startPolling(id, null);
        }

        // Reconcile orphans: a settled/failed row can only claim a project
        // that still exists. In-flight attempts are never dropped. Compound
        // keys (rpId|source|direction|session_id) claim their rpId prefix,
        // and manual explorer entries live in the local id space, so they
        // are never orphans of the remote-projects list (CR-01).
        for (const key of Object.keys(transferStore.state)) {
            const st = transferStore.state[key];
            if (!st || st.active === true || st.manual) continue;
            if (knownIds.has(String(key).split('|')[0])) continue;
            transferStore.clear(key);
        }
        renderTransferPanelState(transferStore.state);
    } catch (e) {
        console.error('Remote projects error:', e);
    }
}

// 24.15-01 (D-24.15-01): periodic rediscovery on the single store timer.
// Mirrors the boot seed's shape (same endpoint, same Number.isInteger id
// hygiene, same orphan reconciliation, same final repaint) but NEVER
// delegates to the seed: the seed calls startPolling for every id, which
// would reset per-attempt evidence and restart the 60 s start grace of
// every idle id on every cycle (polling storm). Instead:
//  - absent id (not dismissed/cleared): startPolling(id, null), like the seed;
//  - active id: skip — the normal tick cycle already polls it;
//  - idle known id: probe push/pull status WITHOUT touching the entry;
//    only a confirmed active probe calls startPolling(id, phase) (push
//    wins over pull, mirroring tick), which legitimately resets evidence
//    for the new attempt. An inactive probe touches nothing.
// Dismissed/cleared ids are skipped outright so deleted rows never
// resurrect. No new endpoint, timer or persisted state; active:false is
// never read as success or failure here (INV-12).
async function reseedTransferIdsFromRemoteProjects() {
    try {
        const resp = await apiRaw('/api/remote-projects');
        if (!resp.ok) return;
        const remoteProjects = await resp.json();
        const projects = Array.isArray(remoteProjects) ? remoteProjects : [];
        // 24.15-05 (G-24.15-3d): hosted LOCAL ids are known ids too. Same
        // merge as the boot seed (locals first, dedup per row kind since
        // 24.15-11 FE-B/FE-D) so the name cache keeps BOTH names on a
        // numeric collision; /api/projects failure = remote-only, as today.
        let localProjects = [];
        try {
            const localResp = await apiRaw('/api/projects');
            if (localResp.ok) {
                const localData = await localResp.json();
                localProjects = Array.isArray(localData) ? localData : [];
            }
        } catch (_) {
            localProjects = [];
        }
        const mergedProjects = [];
        const mergedKeys = new Set();
        for (const project of [...localProjects, ...projects]) {
            if (!project) continue;
            const dedupRaw = project.id ?? project.project_id;
            if (dedupRaw == null || dedupRaw === '') continue;
            const dedupKey = (project.project_id == null ? 'local:' : 'remote:') + String(dedupRaw);
            if (mergedKeys.has(dedupKey)) continue;
            mergedKeys.add(dedupKey);
            mergedProjects.push(project);
        }
        transferProjectsCache = mergedProjects;

        const knownIds = new Set();
        for (const project of mergedProjects) {
            if (!project) continue;
            const rawId = project.id ?? project.project_id;
            if (rawId == null || rawId === '') continue;
            const id = Number(rawId);
            if (!Number.isInteger(id)) continue;
            const key = String(id);
            knownIds.add(key);
            if (transferCleared.has(key) || transferDismissed.has(key)) continue;
            const existing = transferStore.state[key];
            if (!existing) {
                transferStore.startPolling(id, null);
                continue;
            }
            if (existing.active !== false) continue;
            const [push, pull] = await Promise.all([
                queryTransferStatus('push', id),
                queryTransferStatus('pull', id),
            ]);
            // WR-03: a concurrent tick may have settled (or replaced) this
            // entry while the probe was in flight. Only start a new attempt
            // when the entry is still the exact settled object captured
            // before the await; a stale "active" answer must not reset or
            // resurrect a just-finished transfer.
            const current = transferStore.state[key];
            if (!current || current !== existing || current.active !== false) continue;
            let activePhase = null;
            if (push.active) activePhase = 'push';
            else if (pull.active) activePhase = 'pull';
            if (activePhase) transferStore.startPolling(id, activePhase);
        }

        // Reconcile orphans exactly like the boot seed: settled rows whose
        // project no longer exists are dropped; in-flight attempts never are.
        // Compound keys claim their rpId prefix and manual entries are exempt
        // (CR-01 — this loop runs every ~10 s for the life of the page).
        for (const key of Object.keys(transferStore.state)) {
            const st = transferStore.state[key];
            if (!st || st.active === true || st.manual) continue;
            if (knownIds.has(String(key).split('|')[0])) continue;
            transferStore.clear(key);
        }
        renderTransferPanelState(transferStore.state);
    } catch (e) {
        console.error('Remote projects error:', e);
    }
}

function captureTransferPanelFocus(list, panel) {
    const active = document.activeElement || null;
    if (!active) return null;
    const dataset = active.dataset || {};
    const getAttr = typeof active.getAttribute === 'function' ? active.getAttribute.bind(active) : () => null;
    const containingRow = typeof active.closest === 'function'
        ? active.closest('.transfer-panel-row')
        : null;
    const rowId = containingRow && typeof containingRow.getAttribute === 'function'
        ? (containingRow.getAttribute('data-rp-id') || '')
        : '';
    // S4: capture the full row key too — with push+pull rows sharing one
    // rpId, rpId/index alone would restore focus into the wrong row.
    const rowKey = containingRow && typeof containingRow.getAttribute === 'function'
        ? (containingRow.getAttribute('data-row-key') || '')
        : '';
    const rowElements = list && typeof list.querySelectorAll === 'function'
        ? Array.from(list.querySelectorAll('.transfer-panel-row'))
        : [];
    return {
        element: active,
        idValue: active.id || '',
        action: getAttr('data-action') || dataset.action || '',
        op: getAttr('data-op') || dataset.op || '',
        id: getAttr('data-id') || dataset.id || '',
        rowId,
        rowKey,
        rowIndex: rowKey
            ? rowElements.findIndex(row => row.getAttribute('data-row-key') === rowKey)
            : (rowId ? rowElements.findIndex(row => row.getAttribute('data-rp-id') === rowId) : -1),
        wasInsideList: Boolean(list && typeof list.contains === 'function' && list.contains(active)),
        wasInsidePanel: Boolean(panel && typeof panel.contains === 'function' && panel.contains(active)),
    };
}

function findTransferButton(root, predicate) {
    if (!root || typeof root.querySelectorAll !== 'function') return null;
    const buttons = Array.from(root.querySelectorAll('button'));
    return buttons.find(button => !button.disabled && predicate(button)) ||
        buttons.find(predicate) ||
        null;   // never return <progress>
}

function matchingTransferButton(list, snapshot) {
    if (!snapshot || !snapshot.action || !snapshot.op || !snapshot.id) return null;
    const matches = button => {
        const data = button.dataset || {};
        const getAttr = typeof button.getAttribute === 'function' ? button.getAttribute.bind(button) : () => null;
        return (getAttr('data-action') || data.action) === snapshot.action &&
            (getAttr('data-op') || data.op) === snapshot.op &&
            (getAttr('data-id') || data.id) === snapshot.id;
    };
    // S4: prefer the button inside the snapshot's own row (full row key);
    // retry/dismiss/clear carry only rpId in data-id, so two coexisting
    // rows for one rpId would otherwise both match the first row's button.
    if (snapshot.rowKey) {
        const inOwnRow = findTransferButton(list, button => matches(button) &&
            typeof button.closest === 'function' &&
            (() => { const r = button.closest('.transfer-panel-row'); return r && r.getAttribute('data-row-key') === snapshot.rowKey; })());
        if (inOwnRow) return inOwnRow;
    }
    return findTransferButton(list, matches);
}

function sensibleTransferRowButton(row) {
    if (!row) return null;
    return findTransferButton(row, button => button.classList && button.classList.contains('transfer-panel-retry')) ||
        findTransferButton(row, button => button.classList && button.classList.contains('transfer-panel-dismiss')) ||
        findTransferButton(row, () => true);
}

function restoreTransferPanelFocus(list, toggleBtn, snapshot) {
    if (!snapshot || !snapshot.wasInsidePanel) return;
    if (document.activeElement === snapshot.element) return;   // retained node kept focus

    let target = matchingTransferButton(list, snapshot);   // restore matching replacement / control
    if (!target && snapshot.idValue === 'transfer-panel-toggle') target = toggleBtn;

    if (!target && list && typeof list.querySelectorAll === 'function') {
        const rows = Array.from(list.querySelectorAll('.transfer-panel-row'));
        const rowIndex = snapshot.rowIndex >= 0 ? snapshot.rowIndex : snapshot.rowKey
            ? rows.findIndex(row => row.getAttribute('data-row-key') === snapshot.rowKey)
            : snapshot.rowId
                ? rows.findIndex(row => row.getAttribute('data-rp-id') === snapshot.rowId)
                : -1;
        const preferredRow = rowIndex >= 0
            ? (rows[Math.min(rowIndex, rows.length - 1)] || rows[rowIndex - 1] || rows[0])
            : rows[0];
        target = sensibleTransferRowButton(preferredRow || rows[0]);
    }
    if (!target) target = toggleBtn;   // sensible panel control; NEVER `<progress>`
    if (target && target.tagName !== 'PROGRESS' && typeof target.focus === 'function') target.focus();
}

function renderTransferPanelRows(list, rows) {
    // S4: reconcile by the FULL row key (row.id — the compound store key),
    // never rpId alone. tick() materializes one compound row per live
    // direction (24.15-08); rpId-only keying collapsed a live push+pull
    // pair into one <li>, overwritten last by whichever row built last
    // (pull → persistent "↓ bajando" with the push bytes erased).
    const existing = new Map();
    for (const child of Array.from(list.children)) {
        if (!child || child.nodeType !== 1 || !child.classList || !child.classList.contains('transfer-panel-row')) {
            if (child && typeof child.remove === 'function') child.remove();
            continue;
        }
        const key = child.getAttribute('data-row-key') || child.getAttribute('data-rp-id') || '';
        if (key && !existing.has(key)) existing.set(key, child);
        else if (typeof child.remove === 'function') child.remove();
    }

    const seen = new Set();
    for (const row of rows) {
        const key = String(row.id !== undefined && row.id !== null ? row.id : row.rpId);
        seen.add(key);
        const retained = existing.get(key);
        if (retained) {
            updateTransferPanelRow(retained, row);   // keyed per row id; retain DOM + focus
        } else {
            list.appendChild(renderTransferPanelRow(row));   // rebuild only newly appearing rows
        }
    }

    for (const [key, li] of existing) {
        if (!seen.has(key) && li && typeof li.remove === 'function') li.remove();   // controls disappearing
    }
}

// 24.5-GAP: the panel is collapsed by default; the topbar button is the pill.
let transferPanelUserHidden = true;
try { transferPanelUserHidden = localStorage.getItem('transferPanelUserHidden') !== '0'; } catch (_) { /* no storage */ }

// Completed transfers explicitly removed by the user. Persisted so a reload
// cannot resurrect a row whose state was cleared. No file/data is deleted.
const transferCleared = new Set();
try {
    const stored = JSON.parse(localStorage.getItem('transferClearedIds') || '[]');
    if (Array.isArray(stored)) stored.forEach(id => {
        const key = String(id);
        transferCleared.add(key);
        transferDismissed.add(key);   // renderer only reads transferDismissed
    });
} catch (_) { /* no storage */ }

function persistTransferCleared() {
    try { localStorage.setItem('transferClearedIds', JSON.stringify([...transferCleared])); } catch (_) { /* no storage */ }
}

function transferClearCompleted(id) {
    const key = String(id);
    transferCleared.add(key);
    // 24.15-01 anti-resurrection: also dismiss in-session (the reload path
    // already copies cleared ids into transferDismissed), so the periodic
    // reseed can never resurrect this row in the same session.
    transferDismissed.add(key);
    persistTransferCleared();
    transferStore.clear(id);
    renderTransferPanelState(transferStore.state);
}

function getTransferPanelExpanded() {
    return transferPanelUserHidden !== true;
}

function setTransferPanelExpanded(next) {
    const toggle = document.getElementById('transfer-panel-toggle');
    const topbar = document.getElementById('btn-transferencias');
    if (toggle) toggle.setAttribute('aria-expanded', next ? 'true' : 'false');
    if (topbar) topbar.setAttribute('aria-expanded', next ? 'true' : 'false');
    transferPanelUserHidden = !next;
    try { localStorage.setItem('transferPanelUserHidden', next ? '1' : '0'); } catch (_) { /* no storage */ }
    renderTransferPanelState(transferStore.state);
}

function syncTransferTopbarButton(rows) {
    const btn = document.getElementById('btn-transferencias');
    const badge = document.getElementById('transfer-topbar-badge');
    const label = document.getElementById('transfer-topbar-label');
    const count = Array.isArray(rows) ? rows.length : 0;
    const activeCount = Array.isArray(rows)
        ? rows.filter(r => r && (r.status === 'subiendo' || r.status === 'bajando' || r.status === 'reintentando')).length
        : 0;
    if (badge) {
        badge.textContent = String(count);
        badge.classList.toggle('hidden', count === 0);
    }
    if (label) {
        // Compact pill: one short honest summary, never a second progress UI.
        const relevant = pickRelevantTransfer(rows || []);
        if (relevant && count === 1) {
            const pct = relevant.pct === null || relevant.pct === undefined ? NEUTRAL_SPEED : `${relevant.pct}%`;
            const arrow = relevant.direction === 'subiendo' ? '↑' : (relevant.direction === 'bajando' ? '↓' : '⇅');
            label.textContent = `${arrow} ${pct}`;
        } else if (count > 1) {
            label.textContent = `⇅ ${count}`;
        } else {
            // A dead-looking empty button is a bug: always name the control.
            label.textContent = 'Transferencias';
        }
    }
    if (btn) {
        const expanded = getTransferPanelExpanded();
        btn.setAttribute('aria-pressed', expanded ? 'true' : 'false');
        btn.setAttribute('aria-expanded', expanded ? 'true' : 'false');
        btn.setAttribute('aria-controls', 'transfer-panel-detail');
        btn.title = expanded ? 'Ocultar detalle de transferencias' : 'Mostrar detalle de transferencias';
        btn.classList.toggle('has-active-transfer', activeCount > 0);
    }
}

// 24.14-02: manual-transfer bridge. features/files/files.js (same bundle)
// dispatches 'espejo:manual-transfer' instead of touching transferStore
// directly; the store and its tick/panel render stay here until the P5
// transfer-panel move. Verbatim mutations from the former files bodies.
if (typeof document !== 'undefined') {
    document.addEventListener('espejo:manual-transfer', (ev) => {
        const d = ev && ev.detail;
        if (!d || d.id === undefined || d.id === null) return;
        const key = String(d.id);
        if (d.type === 'register') {
            if (transferStore.state[key] && transferStore.state[key].active === true) return;
            transferStore.state[key] = {
                active: true,
                idle: false,
                phase: d.phase || null,
                initial: true,
                sawActive: false,
                startedAt: Date.now(),
                bytes: 0,
                total: 0,
                manual: true,
                sourceName: d.name,
            };
            if (!transferStore.timer) transferStore.timer = setInterval(() => transferStore.tick(), 500);
        } else if (d.type === 'progress') {
            const st = transferStore.state[key];
            if (!st || !st.manual) return;
            st.bytes = d.bytes;
            st.total = d.total;
        } else if (d.type === 'finish') {
            const st = transferStore.state[key];
            if (st && st.manual) {
                st.active = false;
                st.idle = true;
                st.resolvedStatus = d.status;
            }
        } else {
            return;
        }
        renderTransferPanelState(transferStore.state);
    });
}

export function renderTransferPanelState(state) {
    if (typeof document === 'undefined') return;
    const panel = document.getElementById('transfer-panel');
    if (!panel) return;

    const sourceState = state && typeof state === 'object' ? state : {};
    const renderState = {};
    for (const [key, st] of Object.entries(sourceState)) {
        // 24.15-08 (G-24.15-4D): a tick-settled completado row retires on its
        // own (mirrors buildTransferRows); fallido rows are never filtered here.
        if (st && st.active === false && st.resolvedStatus === 'completado') continue;
        if (st && st.idle === true) {
            // No ocultar filas que lleven datos de progreso reales, una fase de
            // transferencia conocida (push/pull) o que estén activas. El
            // servidor puede marcar inactiva una transferencia antes de que el
            // usuario abra el panel, y no queremos que parezca que no hubo
            // ninguna (INV-12: ningún estado afirma éxito o fracaso sin
            // evidencia real; mantener la fila visible es la evidencia honesta).
            const hasProgress = (Number(st.bytes) || 0) > 0 || (Number(st.total) || 0) > 0;
            const hasPhase = st.phase === 'push' || st.phase === 'pull';
            const isActive = st.active === true;
            const hasAnyPhase = st.phase != null && st.phase !== '';
            if (!hasProgress && !hasPhase && !isActive && !hasAnyPhase) continue;   // boot probe sin evidencia
        }
        renderState[key] = {
            ...(st || {}),
            actionResult: transferActionResults[key] || (st && st.actionResult) || null,
        };
    }

    const rows = buildTransferRows(renderState, transferProjectsCache, transferActivityCache, transferDismissed);

    const toggleBtn = document.getElementById('transfer-panel-toggle');
    const detail = document.getElementById('transfer-panel-detail');
    const list = document.getElementById('transfer-panel-list');
    const summary = document.getElementById('transfer-panel-summary');
    const liveRegion = document.getElementById('transfer-panel-status');
    const expanded = toggleBtn ? toggleBtn.getAttribute('aria-expanded') === 'true' : false;

    // Keyed reconciliation keeps retained rows, buttons, aria state, scroll,
    // and keyboard focus intact across 500 ms ticks / status changes.
    const listScrollTop = list ? list.scrollTop : 0;
    const listScrollLeft = list ? list.scrollLeft : 0;
    const panelScrollTop = panel.scrollTop;
    const panelScrollLeft = panel.scrollLeft;
    const focusSnapshot = captureTransferPanelFocus(list, panel);

    if (typeof syncTransferTopbarButton === 'function') syncTransferTopbarButton(rows);

    if (rows.length === 0) {
        // Empty is a state, not a reason to ignore the user's toggle. Without
        // this, clicking the pill does nothing and the control looks broken.
        panel.classList.toggle('hidden', !expanded);
        panel.classList.toggle('expanded', expanded);
        if (toggleBtn) toggleBtn.setAttribute('aria-expanded', expanded ? 'true' : 'false');
        if (list) {
            const empty = document.createElement('li');
            empty.className = 'transfer-panel-empty';
            empty.textContent = 'Sin transferencias en curso ni pendientes.';
            const hint = document.createElement('small');
            hint.className = 'transfer-panel-empty-hint';
            hint.textContent = 'Aquí aparecerán las subidas y bajadas cuando sincronices un proyecto.';
            empty.appendChild(hint);
            list.replaceChildren(empty);
        }
        if (summary) summary.textContent = 'Transferencias';
        if (liveRegion) liveRegion.textContent = '';   // sin filas: sin anuncio residuo
        if (detail) detail.hidden = !expanded;
        if (list) { list.scrollTop = listScrollTop; list.scrollLeft = listScrollLeft; }
        panel.scrollTop = panelScrollTop;
        panel.scrollLeft = panelScrollLeft;
        restoreTransferPanelFocus(list, toggleBtn, focusSnapshot);
        announceTransferPanelChanges(rows, liveRegion);
        return;
    }

    panel.classList.toggle('hidden', !expanded);

    if (summary) {
        const relevant = pickRelevantTransfer(rows);
        const pctText = relevant.pct === null || relevant.pct === undefined ? NEUTRAL_SPEED : `${relevant.pct}%`;
        const speedText = relevant.speed || NEUTRAL_SPEED;
        // Compact pill keeps name, honest progress, state, and honest speed;
        // speed is `formatSpeed` output (`—`, real `0 B/s`, `< 1 B/s`, or measured rate).
        const dirLabel = relevant.direction === 'subiendo' ? '↑ Subiendo' : (relevant.direction === 'bajando' ? '↓ Bajando' : '');
        summary.textContent = [relevant.name, dirLabel, pctText, panelStatusLabel(relevant.status), speedText].filter(Boolean).join(' · ');
    }

    if (list) renderTransferPanelRows(list, rows);   // keyed per full row id, in place
    if (detail) detail.hidden = !expanded;
    if (list) { list.scrollTop = listScrollTop; list.scrollLeft = listScrollLeft; }
    panel.scrollTop = panelScrollTop;
    panel.scrollLeft = panelScrollLeft;
    restoreTransferPanelFocus(list, toggleBtn, focusSnapshot);
    announceTransferPanelChanges(rows, liveRegion);
}

transferStore.subscribe(renderTransferToastState);
transferStore.subscribe((state) => _renderConnectionBlocksState(state, { formatBytes }));
transferStore.subscribe(renderTransferPanelState);

// 23.17.1-07 (F-5): el modal legacy `#backup-modal` se retira. Su contenido
// se fusiona en la vista única «Copias» del espacio de trabajo, un diálogo
// nativo con el contrato de foco de 23.17-02 y los helpers puros de
// parking-view.js (`renderWorkspaceCopiaRow`/`getWorkspaceCopyLabel`).
export function showBackupWindow(id) {
    const modal = document.getElementById('copies-panel-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    modal.dataset.remoteId = String(id);
    bindDialogClose('copies-panel-modal', handleCopiesPanelClose);
    if (!modal.open) modal.showModal();
    loadBackupList(id);
}

function handleCopiesPanelClose() {
    const modal = document.getElementById('copies-panel-modal');
    if (!modal) return;
    const triggerId = modal.dataset.triggerId;
    if (triggerId) {
        const trigger = document.getElementById(triggerId);
        if (trigger) trigger.focus();
    }
}

export function closeBackupWindow() {
    const modal = document.getElementById('copies-panel-modal');
    if (modal && modal.open) modal.close();
}

export async function loadBackupList(id) {
    const listEl = document.getElementById('copies-list');
    const countEl = document.getElementById('copies-count');
    if (!listEl) return;
    try {
        const resp = await apiRaw(`/api/remote-projects/backups?id=${encodeURIComponent(id)}`);
        if (!resp.ok) return;
        const data = await resp.json();
        const backups = data.backups || [];
        const workspaceCopies = data.workspace_copies || [];
        const copyLabel = getWorkspaceCopyLabel({ rejected: true });
        const totalCopies = backups.length + workspaceCopies.length;
        if (countEl) countEl.textContent = totalCopies > 0 ? `(${totalCopies})` : '';
        if (!totalCopies) {
            listEl.innerHTML = renderEmptyState({ message: 'Sin copias en el espacio de trabajo.' });
            return;
        }
        // Los rechazos conservados en el workspace usan el helper canónico;
        // las copias de seguridad mantienen sus acciones reales de restaurar,
        // descargar y borrar (INV-13: ningún botón muerto).
        const workspaceRows = workspaceCopies
            .map(c => renderWorkspaceCopiaRow(c, escapeHtml, id)).join('');
        listEl.innerHTML = workspaceRows + backups.map(b => {
            const restoredBadge = b.decision === 'restored' ? '<span class="badge-ready">Restaurado</span>' : '';
            const keepBothBadge = b.decision === 'keep_both' ? '<span class="badge-conflict">local</span>' : '';
            return `<div class="incoming-item">
                    <div class="incoming-item-info">
                        <span class="incoming-item-label">${escapeHtml(b.original_path)}${b.size ? ' · ' + humanSize(b.size) : ''}${restoredBadge}${keepBothBadge} · <span class="badge badge-secondary">${escapeHtml(copyLabel)}</span></span>
                        <span style="font-size:var(--fs-sm);color:var(--text-secondary);">${escapeHtml(b.category || '')}${b.created_at ? ' · ' + new Date(b.created_at).toLocaleString() : ''}</span>
                    </div>
                    <span class="incoming-item-actions">
                        <button class="btn btn-primary btn-sm" data-action="transfer-backup-restore" data-id="${escapeHtml(b.id)}" data-project-id="${escapeHtml(id)}">Restaurar</button>
                        <button class="btn btn-secondary btn-sm" data-action="transfer-backup-download" data-id="${escapeHtml(b.id)}">Descargar</button>
                        <button class="btn btn-danger btn-sm" data-action="transfer-backup-delete" data-id="${escapeHtml(b.id)}" data-project-id="${escapeHtml(id)}">Borrar</button>
                    </span>
                </div>`;
        }).join('');
    } catch (e) { console.error('Copies render error:', e); }
}

export function humanSize(bytes) {
    if (!bytes) return '';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    let v = bytes;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return v.toFixed(v >= 10 || i === 0 ? 0 : 1) + ' ' + units[i];
}

// trackBackgroundSync follows a first transfer the server started on its own
// (22.6-B1). It never blocks on the transfer itself. The shared transferStore
// owns progress; on completion we reconcile `resolveRowStatus` before any toast.
// `active:false` alone is not success; retained/dismissed rows are not removed.
export function resolveTransferRowStatus(remoteProjectId, statusOverride = null) {
    const key = String(remoteProjectId);
    const st = statusOverride || transferStore.state[remoteProjectId] || transferStore.state[key] || { active: false, phase: null };
    // A retired/terminal row must never produce a failure toast.
    if (st && st.idle === true) return { status: 'neutral', cause: '' };
    const activity = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
    const actionResult = transferActionResults[key] || (st && st.actionResult) || null;
    try {
        return resolveRowStatus(st, activity, actionResult);
    } catch (_) {
        return { status: 'fallido', cause: transferFailureCause(st, actionResult) };
    }
}

export async function trackBackgroundSync(remoteProjectId) {
    if (!remoteProjectId) return;
    // startPolling resets per-attempt `ok` / `error`, matching sync_* cache and
    // loaded flag before polling; retained rows do not leak an earlier attempt.
    // No ad-hoc refresh loop: `Promise.race`, `loadRemoteProjects()`, and the
    // old per-refresh timeout are replaced by `transferStore.onCompleteOnce`.
    transferStore.startPolling(remoteProjectId, 'pull');
    transferStore.onCompleteOnce(remoteProjectId, () => {
        // Dismissed rows are hidden UI-only; never print success/failure for them.
        if (transferDismissed.has(String(remoteProjectId))) return;
        const resolved = resolveTransferRowStatus(remoteProjectId);
        if (resolved.status === 'completado') {
            // Only real matching success / current ack, not inactive, prints success.
            try { showSyncCompletedToast('pull', remoteProjectId); } catch (e) { /* best effort */ }
            return;
        }
        if (resolved.status === 'fallido') {
            const cause = resolved.cause || 'No se pudo completar la transferencia.';
            try { showToast('La sincronización no se pudo completar: ' + cause, 'error'); } catch (e) { /* best effort */ }
        }
        // `reintentando`, `neutral`, inactive-only, and disappeared ids must not
        // print success or a stale "continues in background" message.
    });
}

// removeRemoteProject stays in the shell until its domain move (24.14-05).

// Replace alert with toast for better UX
export function onCancel() {
    // Called from conflict modal cancel button - just close the modal
    const overlay = document.querySelector('.conflict-modal-overlay');
    if (overlay) {
        overlay.remove();
    }
}


let transferActionsStarted = false;

function transferActionEl(ev) {
    const t = ev && ev.target;
    return t && t.closest ? t.closest('[data-action]') : null;
}

function transferIntDataset(el, key) {
    const n = parseInt(el && el.dataset ? el.dataset[key] : '', 10);
    return Number.isInteger(n) && n > 0 ? n : undefined;
}

export function initTransferActions() {
    if (transferActionsStarted) return;
    transferActionsStarted = true;
    delegateActions(new Map([
            ["act_109", function invoke_closeBackupWindow_109(ev) {
                const _this = ev && ev.target;
                closeBackupWindow();
            }],
            ["act_137", function invoke_transferPanelTopbar_137() {
                setTransferPanelExpanded(!getTransferPanelExpanded());
            }],
            ["act_136", function invoke_transferPanel_136(ev) {
                const _this = ev && ev.target;
                const btn = _this && _this.closest ? _this.closest('[data-action="act_136"]') : null;
                if (!btn) return;

                const op = btn.dataset.op || 'toggle';
                const rawId = btn.dataset.id;
                let id = null;
                if (rawId != null && rawId !== '' && /^\d+$/.test(String(rawId))) {
                    const parsedId = Number.parseInt(String(rawId), 10);
                    if (Number.isInteger(parsedId)) id = parsedId;
                }

                if (op === 'cancel') {
                    // `data-id` puede ser una clave compuesta (id|source|direction|session_id);
                    // cancelTransfer la resuelve contra transferStore.state.
                    if (rawId == null || rawId === '') return;
                    cancelTransfer(rawId);
                    return;
                }

                if (op === 'toggle') {
                    const expanded = btn.getAttribute('aria-expanded') === 'true';
                    setTransferPanelExpanded(!expanded);
                    return;
                }

                if (op === 'retry') {
                    if (id === null) return;   // data-id must be numeric before use
                    const phase = transferStore.state[id] && transferStore.state[id].phase;
                    if (phase === 'pull') pullRemoteChanges(id);
                    else if (phase === 'push') pushRemoteChanges(id);
                    // Unknown direction cannot silently retry the wrong transfer.
                    return;
                }

                if (op === 'clear') {
                    if (id === null) return;   // data-id must be numeric before use
                    transferClearCompleted(id);
                    return;
                }

                if (op === 'dismiss') {
                    if (id === null) return;   // data-id must be numeric before use
                    transferDismissed.add(String(id));
                    renderTransferPanelState(transferStore.state);
                    return;
                }
            }],
        ['transfer-backup-restore', (ev) => {
            const el = transferActionEl(ev);
            if (!el) return;
            const backupId = transferIntDataset(el, 'id');
            const projectId = transferIntDataset(el, 'projectId');
            if (backupId && projectId) restoreBackup(backupId, projectId);
        }],
        // SC3 (INV-07/08/12): resend a preserved Copia as a NEW change. The
        // preserved bytes are first restored into the workspace through the
        // existing restore endpoint (pathguard-validated, row kept), and
        // only on its ack the normal push runs — no success toast of our
        // own before both acks; pushRemoteChanges owns the parked toast.
        ['transfer-copia-resend', async (ev) => {
            const el = transferActionEl(ev);
            if (!el) return;
            const backupId = transferIntDataset(el, 'id');
            const projectId = transferIntDataset(el, 'projectId');
            if (!backupId || !projectId) return;
            const path = (el.dataset && el.dataset.path) || '';
            if (!await ConfirmationModal.show(`Reenviar esta copia como cambio nuevo? Se restaurará «${path}» en tu espacio de trabajo. Tu versión conservada no se borra.`)) return;
            try {
                const resp = await apiRaw('/api/remote-projects/backups/restore', {
                    method: 'POST',
                    body: JSON.stringify({ id: backupId }),
                });
                if (!resp.ok) {
                    const err = await resp.json().catch(() => ({}));
                    showToast('Error al restaurar: ' + (err.error || resp.status), 'error');
                    return;
                }
            } catch (e) {
                showToast('Error de conexión: ' + e.message, 'error');
                return;
            }
            await pushRemoteChanges(projectId);
            await loadBackupList(projectId);
        }],
        ['transfer-backup-download', (ev) => {
            const el = transferActionEl(ev);
            if (!el) return;
            const backupId = transferIntDataset(el, 'id');
            if (backupId) downloadBackup(backupId);
        }],
        ['transfer-backup-delete', (ev) => {
            const el = transferActionEl(ev);
            if (!el) return;
            const backupId = transferIntDataset(el, 'id');
            const projectId = transferIntDataset(el, 'projectId');
            if (backupId && projectId) deleteBackup(backupId, projectId);
        }],
    ]));
}
