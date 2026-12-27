import { t, translateError, getLocale } from '../../lib/i18n.js';
/**
 * Global transfer panel helpers (24.5-01 + 24.5-02).
 *
 * Pure logic for the fixed per-transfer progress panel. No bundle imports;
 * rendering lives in app.js. esbuild inlines this module into dist/app.js.
 *
 * One row per remote project (`rpId`); names come from `project_name` on
 * `/api/remote-projects`, never from absolute filesystem paths.
 */

// 25.4-01 (D-12, INV-18): internal status codes map to canonical i18n keys,
// never to hardcoded Spanish labels. One resolver feeds panel rows, aria
// labels, live announcements and the topbar pill.
export const STATUS_LABELS = {
    subiendo: 'transfer.status.subiendo',
    bajando: 'transfer.status.bajando',
    reintentando: 'transfer.status.reintentando',
    iniciando: 'transfer.status.iniciando',
    completado: 'transfer.status.completado',
    fallido: 'transfer.status.fallido',
    // Estados terminales o sin bytes en vuelo: nunca se renderizan como
    // transferencia activa (subiendo/bajando). `parked`/`applied` no son
    // `completado`/`fallido` y no se confunden con ellos (INV-12).
    parked: 'transfer.status.parked',
    applied: 'transfer.status.applied',
    rejected: 'transfer.status.rejected',
    expired: 'transfer.status.expired',
    dismissed: 'transfer.status.dismissed',
    idle: 'transfer.status.idle',
    neutral: 'transfer.status.neutral',
};

/** Single i18n-backed visible label for any internal transfer status code. */
export function transferStatusLabel(status) {
    return t(STATUS_LABELS[status] || STATUS_LABELS.neutral);
}

export const NEUTRAL_SPEED = '—';

const PUSH_PHASE = 'push';
const PULL_PHASE = 'pull';

function fallbackCause() { return t('transfer.could_not_complete'); }
const CAUSE_MAX_LENGTH = 120;

// UI-only dismissals. Nothing here touches transfer state, activity, parking,
// files, or server data; dismissed rows are simply filtered out of output.
export const dismissed = new Set();

function toFiniteNumber(value) {
    const n = Number(value);
    return Number.isFinite(n) && n > 0 ? n : 0;
}

// A row never shows an absolute path: if one arrives, only the final component
// survives. Backend `project_name` wins; no raw path is ever published.
// Markup-looking names are data, not HTML; only path shape triggers shortening.
function safeProjectName(raw, rpId) {
    let name = typeof raw === 'string' ? raw.trim() : '';
    const fallback = t('transfer.project_fallback', { id: rpId });
    if (!name) return fallback;

    const driveMatch = name.match(/[a-zA-Z]:[\\/]/);
    let pathStart = -1;
    if (driveMatch && typeof driveMatch.index === 'number') pathStart = driveMatch.index;

    const uncIndex = name.indexOf('\\\\');
    if (pathStart < 0 && uncIndex >= 0) pathStart = uncIndex;
    if (pathStart < 0 && name.startsWith('/')) pathStart = 0;
    if (pathStart < 0) return name;   // inert markup-only or ordinary project name

    let rest = name.slice(pathStart);
    // Tolerate markup wrappers around an absolute path; never treat `</b>` as
    // a path separator when it only closes inert text.
    rest = rest.replace(/\s*<\/[a-zA-Z][a-zA-Z0-9:-]*>\s*$/, '');
    let trimmed = rest.trim();

    if (/^[a-zA-Z]:[\\/]$/.test(trimmed)) return fallback;   // drive root: no final component
    if (trimmed === '/' || trimmed === '\\') return fallback;   // filesystem root
    if (trimmed === '\\\\') return fallback;   // UNC root

    let trimmedRest = trimmed.replace(/[\\/]+$/, '');
    if (!trimmedRest || /^[a-zA-Z]:$/.test(trimmedRest)) return fallback;

    const lastSeparator = Math.max(trimmedRest.lastIndexOf('/'), trimmedRest.lastIndexOf('\\'));
    let last = lastSeparator >= 0 ? trimmedRest.slice(lastSeparator + 1) : trimmedRest;
    last = last.trim().replace(/\s*<\/[a-zA-Z][a-zA-Z0-9:-]*>\s*$/, '').trim();
    if (!last) {
        // `\\server\share\` / `C:\folder\` ends at the last component before a
        // trailing separator; recover it from the untrimmed rest.
        const withoutTrailing = rest.trim();
        const sep = Math.max(withoutTrailing.lastIndexOf('/'), withoutTrailing.lastIndexOf('\\'));
        last = (sep >= 0 ? withoutTrailing.slice(0, sep) : withoutTrailing).trim();
        const previousSep = Math.max(last.lastIndexOf('/'), last.lastIndexOf('\\'));
        last = previousSep >= 0 ? last.slice(previousSep + 1) : last;
    }
    last = last.trim();
    return last || fallback;
}

function findProject(rpKey, projects) {
    const list = Array.isArray(projects) ? projects : [];
    // 24.15-05 (G-24.15-3d): two passes. Pass 1 matches LOCAL rows
    // (project_id == null, the /api/projects shape) by id, so a remote row
    // whose rp.id or project_id numerically collides with a local id can
    // never shadow the local project. Pass 2 is the legacy OR id/project_id,
    // unchanged for genuinely remote ids with no local claimant.
    for (const p of list) {
        if (!p) continue;
        if (p.project_id == null && String(p.id) === rpKey) return p;
    }
    for (const p of list) {
        if (!p) continue;
        if (String(p.id) === rpKey) return p;
        if (p.project_id != null && String(p.project_id) === rpKey) return p;
    }
    return null;
}

function projectNameFor(rpKey, projects) {
    const p = findProject(rpKey, projects);
    if (!p) return t('transfer.project_fallback', { id: rpKey });
    return safeProjectName(p.project_name || p.name, rpKey);
}

function idIsDismissed(rpKey, rpId, dismissedSet) {
    if (!dismissedSet) return false;
    const has = typeof dismissedSet.has === 'function' ? dismissedSet.has.bind(dismissedSet) : null;
    if (!has) return false;
    return has(rpKey) || has(rpId) || has(String(rpKey));
}

function result(status, cause = '') {
    return { status, cause: typeof cause === 'string' ? cause : String(cause || '') };
}

function activityList(activity) {
    return Array.isArray(activity) ? activity.filter(Boolean) : [];
}

function activityType(entry) {
    const raw = entry?.action ?? entry?.type ?? '';
    return typeof raw === 'string' ? raw : String(raw || '');
}

function detailsText(entryOrDetails) {
    const raw = typeof entryOrDetails === 'object' && entryOrDetails !== null
        ? (entryOrDetails.details ?? entryOrDetails.detail ?? entryOrDetails.message ?? '')
        : entryOrDetails;
    if (raw == null) return '';
    if (typeof raw === 'string') return raw;
    if (typeof raw === 'number' || typeof raw === 'boolean') return String(raw);
    return '';
}

function createdAtMs(entry) {
    const raw = entry?.created_at ?? entry?.createdAt ?? entry?.created ?? entry?.timestamp ?? '';
    if (raw == null || raw === '') return 0;
    if (typeof raw === 'number') return Number.isFinite(raw) ? raw : 0;
    if (typeof raw === 'object' && typeof raw.getTime === 'function') {
        const value = raw.getTime();
        return Number.isFinite(value) ? value : 0;
    }
    const ms = Date.parse(String(raw));
    return Number.isFinite(ms) ? ms : 0;
}

function latestMatching(activity, types) {
    let best = null;
    let bestAt = -1;
    for (const entry of activityList(activity)) {
        if (!types.includes(activityType(entry))) continue;
        const at = createdAtMs(entry);
        if (!best || at >= bestAt) {
            best = entry;
            bestAt = at;
        }
    }
    return best;
}

function errorText(value) {
    if (!value) return '';
    if (value === true) return '';
    if (typeof value === 'string') return value;
    if (value instanceof Error) return value.message || '';
    if (typeof value === 'object') {
        const raw = value.message ?? value.error ?? value.details ?? value.cause ?? '';
        if (typeof raw === 'string') return raw;
        if (raw instanceof Error) return raw.message || '';
        return '';
    }
    return String(value);
}

function actionResultError(actionResult) {
    if (!actionResult || typeof actionResult !== 'object' || !actionResult.error) return '';
    if (actionResult.error === true) {
        return errorText(actionResult.message || actionResult.cause || actionResult.details || actionResult.errorMessage || '');
    }
    return errorText(actionResult.error);
}

function hasPositiveAck(actionResult, numeric2xxMeansCompletion = false) {
    if (actionResult === true) return true;
    if (!actionResult || typeof actionResult !== 'object') return false;
    if (actionResult.error) return false;
    if (actionResult.ok === true) return true;
    if (actionResult.success === true) return true;
    if (actionResult.ack === true) return true;
    if (actionResult.acknowledged === true) return true;
    if (!numeric2xxMeansCompletion) return false;

    const httpStatus = Number(
        actionResult.status ??
        actionResult.statusCode ??
        actionResult.httpStatus ??
        actionResult.responseStatus ??
        0,
    );
    return Number.isFinite(httpStatus) && httpStatus >= 200 && httpStatus < 300;
}

function resultAtMs(actionResult) {
    if (!actionResult || typeof actionResult !== 'object') return null;
    const at = createdAtMs(actionResult);
    return at > 0 ? at : null;
}

function successTypes(phase) {
    const names = phaseNames(phase);
    return names ? names.success : [];
}

function latestFailure(activity, phase) {
    if (phase) {
        const names = phaseNames(phase);
        if (!names) return null;
        return latestMatching(activity, [names.failed]);
    }
    return latestMatching(activity, ['sync_push_failed', 'sync_pull_failed']);
}

function latestSuccessAtMs(activity, phase) {
    let best = null;
    for (const type of successTypes(phase)) {
        const entry = latestMatching(activity, [type]);
        if (!entry) continue;
        const at = createdAtMs(entry);
        if (best === null || at > best) best = at;
    }
    return best;
}

function hasContradictingFailure(activity, phase, evidenceAtMs) {
    const failed = latestFailure(activity, phase);
    if (!failed) return false;
    const failedAt = createdAtMs(failed);
    // With no explicit evidence timestamp, conservatively reject a matching
    // failure rather than invent a false `completado`. Production results are
    // stamped at settle time; pure callers can provide `created_at`.
    const evidenceAt = evidenceAtMs ?? -1;
    return failedAt > evidenceAt;
}

const KNOWN_ABBREVIATIONS = new Set([
    'etc', 'ej', 'p.ej', 'pej', 'p', 'sr', 'sra', 'srta', 'dr', 'dra',
    'vs', 'cf', 'i.e', 'e.g', 'pag', 'p\u00e1g', 'n\u00fam', 'num', 'art', 'vol',
    'cap', 'fig', 'tel', 'aprox', 'no', 'sig', 'ant', 'izq', 'der',
]);

function tokenBeforePeriod(text, index) {
    const before = text.slice(0, index);
    const match = before.match(/([\p{L}\p{N}_.-]+)$/u);
    return match ? match[1].toLowerCase() : '';
}

function canEndSentence(text, index, punctuation) {
    const next = text[index + 1];
    if (next !== undefined && !/\s/.test(next)) return false;   // whitespace or end only
    if (punctuation !== '.') return true;

    const token = tokenBeforePeriod(text, index);
    if (KNOWN_ABBREVIATIONS.has(token)) return false;
    if (KNOWN_ABBREVIATIONS.has(token.replace(/^\.+/, ''))) return false;
    if (KNOWN_ABBREVIATIONS.has(token.replace(/\.+$/, ''))) return false;
    return true;
}

function firstSentenceBoundary(text) {
    for (let i = 0; i < text.length; i++) {
        const punctuation = text[i];
        if (punctuation !== '.' && punctuation !== '!' && punctuation !== '?') continue;
        if (!canEndSentence(text, i, punctuation)) continue;
        return i + 1;
    }
    return -1;
}

function shortCause(raw, fallback = undefined) {
    const fallbackValue = () => (fallback !== undefined ? fallback : fallbackCause());
    let text = typeof raw === 'string' ? raw : detailsText(raw);
    if (!text && raw && typeof raw === 'object') text = errorText(raw);
    if (!text || !text.trim()) return fallbackValue();

    let phrase = text.replace(/\s+/g, ' ').trim();
    phrase = phrase.replace(
        /^(Descarga de cambios fallida|Descarga de cambios fallido|Env\u00edo de cambios fallido|Env\u00edo de cambios fallida|Descarga fallida|Env\u00edo fallido|Error al actualizar|Error al enviar|Error de conexi\u00f3n)\s*:\s*/i,
        '',
    );
    phrase = phrase.trim();
    if (!phrase) return fallbackValue();

    const boundary = firstSentenceBoundary(phrase);
    if (boundary > 0) phrase = phrase.slice(0, boundary).trim();
    if (!phrase) return fallbackValue();

    if (phrase.length > CAUSE_MAX_LENGTH) {
        let clipped = phrase.slice(0, CAUSE_MAX_LENGTH - 1);
        const lastSpace = clipped.lastIndexOf(' ');
        if (lastSpace > 40) clipped = clipped.slice(0, lastSpace);
        phrase = clipped.trimEnd() + '\u2026';
    }
    return phrase || fallbackValue();
}

function phaseNames(phase) {
    if (phase === PUSH_PHASE) {
        return {
            started: 'sync_push_started',
            failed: 'sync_push_failed',
            success: ['sync_push_received', 'sync_push_success', 'sync_push_completed'],
        };
    }
    if (phase === PULL_PHASE) {
        return {
            started: 'sync_pull_started',
            failed: 'sync_pull_failed',
            // 24.15-05 (G-24.15-3b): a background pull's durable success is
            // sync_completed (written with the project name as path by
            // logPullSyncEvents), so it must count as pull success here.
            success: ['sync_pull_received', 'sync_pull_success', 'sync_pull_completed', 'sync_completed'],
        };
    }
    return null;
}

function hasStartedSuccessEvidence(activity, phase) {
    const names = phaseNames(phase);
    if (!names) return false;
    const started = latestMatching(activity, [names.started]);
    const success = latestMatching(activity, names.success);
    if (!started || !success) return false;
    return createdAtMs(success) > createdAtMs(started);
}

function reintentandoEvidence(activity, phase) {
    const names = phaseNames(phase);
    if (!names) return null;
    const started = latestMatching(activity, [names.started]);
    const failed = latestMatching(activity, [names.failed]);
    if (!started || !failed) return null;
    if (!(createdAtMs(started) > createdAtMs(failed))) return null;
    return { started, failed, cause: shortCause(detailsText(failed)) };
}

function failedEvidence(activity, phase) {
    const names = phaseNames(phase);
    if (!names) return null;
    const failed = latestMatching(activity, [names.failed]);
    if (!failed) return null;
    const started = latestMatching(activity, [names.started]);
    const startedAt = started ? createdAtMs(started) : -1;
    const failedAt = createdAtMs(failed);
    if (started && startedAt > failedAt) return null;
    // A success after the failure is checked separately; this function only
    // supplies the durable failure cause when no later started/success exists.
    const success = latestMatching(activity, names.success);
    if (success && createdAtMs(success) > failedAt) return null;
    return { failed, cause: shortCause(detailsText(failed)) };
}

function activityForRp(activity, rpKey, projectName) {
    if (!activity) return [];
    const key = String(rpKey);
    if (Array.isArray(activity)) {
        const list = activity.filter(Boolean);
        if (list.length === 0) return [];

        const explicitlyScoped = list.filter(entry => hasExplicitRpMatch(entry, key));
        if (explicitlyScoped.length > 0) return explicitlyScoped;
        const hasScopeFields = list.some(entry => hasAnyScopeField(entry));
        if (!hasScopeFields) return list;   // caller passed an already-scoped slice
        if (!projectName) return [];
        return list.filter(entry => {
            if (typeof entry.path === 'string' && entry.path.length > 0) return entry.path === projectName;
            if (typeof entry.project_name === 'string' && entry.project_name.length > 0) return entry.project_name === projectName;
            return false;
        });
    }
    if (typeof activity === 'object') {
        const scoped = activity[key] ?? activity[rpKey];
        return Array.isArray(scoped) ? scoped.filter(Boolean) : [];
    }
    return [];
}

function hasExplicitRpMatch(entry, key) {
    const fields = ['rpID', 'rpId', 'rp_id', 'remote_project_id', 'project_id', 'remoteProjectId'];
    for (const field of fields) {
        const value = entry?.[field];
        if (value != null && String(value) === key) return true;
    }
    return false;
}

function hasAnyScopeField(entry) {
    if (!entry) return false;
    const fields = ['rpID', 'rpId', 'rp_id', 'remote_project_id', 'project_id', 'remoteProjectId'];
    for (const field of fields) {
        if (entry[field] != null) return true;
    }
    return Boolean(entry.path || entry.project_name);
}

/**
 * Resolve the honest status key for a transfer.
 *
 * Returns `{ status, cause }`. `cause` is a short Spanish explanation for
 * `fallido` / `reintentando`, derived from durable `details`, `actionResult`,
 * or an honest generic fallback; it is never a full technical dump.
 *
 * `status.active===true` + `phase==='push'|'pull'` → `subiendo`/`bajando`;
 * `status.active===false` → `completado` ONLY with currently supplied matching
 * success evidence not contradicted by newer `*_failed`, `reintentando` when a
 * matching `*_started` is strictly later than `*_failed`, `fallido` otherwise.
 * `actionResult` is per-attempt evidence: current matching `sync_*` events can
 * clear stale `error` / `ok`, and `actionResult.error` renders `fallido` only
 * when no newer/current matching evidence says otherwise. Phases outside
 * `push|pull` are `neutral`. An `active:false` payload with no explicit
 * unsupported phase is evaluated honestly instead of assumed success.
 */
export function resolveRowStatus(status, activity, actionResult) {
    if (status === 'subiendo') return result('subiendo');
    if (status === 'bajando') return result('bajando');
    if (status === 'reintentando') {
        return result('reintentando', shortCause(actionResultError(actionResult)));
    }
    if (status === 'completado') return result('completado');
    if (status === 'fallido') return result('fallido', shortCause(actionResultError(actionResult)));
    if (status === 'neutral') return result('neutral');
    // Estados terminales o sin bytes en vuelo: se devuelven tal cual, nunca
    // colapsan a `subiendo`/`bajando` ni se inventan como activo (INV-12).
    if (status === 'iniciando') return result('iniciando');
    if (status === 'parked') return result('parked');
    if (status === 'applied') return result('applied');
    if (status === 'rejected') return result('rejected');
    if (status === 'expired') return result('expired');
    if (status === 'dismissed') return result('dismissed');
    if (status === 'idle') return result('idle');

    const st = status && typeof status === 'object' ? status : { phase: status };
    const phase = st.phase;
    const phaseSupported = phase === PUSH_PHASE || phase === PULL_PHASE;
    const phaseExplicitlyUnsupported = phase != null && phase !== '' && !phaseSupported;
    const relevantActivity = activityList(activity);

    // Un estado explícito en el payload (iniciando/parked/applied/rejected/expired/dismissed/idle)
    // se respeta tal cual: nunca se reinterpreta como subiendo/bajando ni se cuenta como bytes en vuelo (INV-12).
    const TERMINAL_STATUSES = new Set([
        'iniciando', 'parked', 'applied', 'rejected', 'expired', 'dismissed', 'idle',
    ]);
    if (typeof st.status === 'string' && TERMINAL_STATUSES.has(st.status)) return result(st.status);

    if (phaseExplicitlyUnsupported) return result('neutral');

    if (st.active === true) {
        if (!phaseSupported) return result('neutral');
        const retry = reintentandoEvidence(relevantActivity, phase);
        if (retry) return result('reintentando', retry.cause);
        const failed = failedEvidence(relevantActivity, phase);
        if (failed) return result('fallido', failed.cause);
        // An `active` current attempt can clear stale per-attempt error/ok.
        return result(phase === PUSH_PHASE ? 'subiendo' : 'bajando');
    }

    if (st.active === false) {
        const phaseForEvidence = phaseSupported ? phase : null;
        // 24.15-05 (G-24.15-3b, T-24.15-10): tick() persists its post-refresh
        // conclusion in resolvedStatus for EVERY settled row and the render
        // consumes it as the single terminal source — before any fallback
        // could re-derive "fallido" from thinner evidence. Only the four
        // values tick() itself writes are honored; anything else is ignored
        // and the evidence flow below decides.
        if (st.resolvedStatus === 'completado' || st.resolvedStatus === 'fallido' ||
            st.resolvedStatus === 'neutral' || st.resolvedStatus === 'reintentando') {
            if (st.resolvedStatus === 'fallido') {
                return result('fallido', transferFailureCause(st, actionResult));
            }
            if (st.resolvedStatus === 'reintentando') {
                const retry = phaseForEvidence ? reintentandoEvidence(relevantActivity, phaseForEvidence) : null;
                return result('reintentando', retry ? retry.cause : shortCause(actionResultError(actionResult), ''));
            }
            return result(st.resolvedStatus);
        }
        const resultPositiveAck = hasPositiveAck(
            actionResult,
            Boolean(actionResult && typeof actionResult === 'object' && actionResult.numeric2xxMeansCompletion === true),
        );
        const ackAtMs = resultAtMs(actionResult);
        const successAtMs = phaseForEvidence ? latestSuccessAtMs(relevantActivity, phaseForEvidence) : null;

        // Explicit current success wins over a stale `error` / `ok`, but only
        // when matching `*_failed` evidence is not newer than success evidence.
        if (resultPositiveAck && !hasContradictingFailure(relevantActivity, phaseForEvidence, ackAtMs)) {
            return result('completado');
        }
        // *_received (and sync_completed / sync_push_completed) are sufficient
        // success evidence on their own — no started→success pair is required.
        // A newer *_failed still contradicts them, and unknown ordering falls
        // through to the honest failure handling below instead of inventing
        // a success (INV-12). The started pair stays as an additional path.
        const anySuccess = latestSuccessAnyPhase(relevantActivity);
        if (anySuccess) {
            const anyFailure = latestFailureAnyPhase(relevantActivity);
            if (!anyFailure) return result('completado');
            const successAt = createdAtMs(anySuccess);
            const failedAt = createdAtMs(anyFailure.failed);
            if (successAt > 0 && failedAt > 0 && successAt > failedAt) return result('completado');
        }
        if (phaseForEvidence && hasStartedSuccessEvidence(relevantActivity, phaseForEvidence)) {
            if (!hasContradictingFailure(relevantActivity, phaseForEvidence, successAtMs)) {
                return result('completado');
            }
        }
        if (phaseForEvidence) {
            const retry = reintentandoEvidence(relevantActivity, phaseForEvidence);
            if (retry) return result('reintentando', retry.cause);
            const failed = failedEvidence(relevantActivity, phaseForEvidence);
            if (failed) return result('fallido', failed.cause);
        } else {
            const failed = latestFailureAnyPhase(relevantActivity);
            if (failed) {
                // WR-06: with no known phase, a success event newer than the
                // latest failure wins over the failure claim; when the
                // ordering is unknown (either timestamp unparseable), the
                // honest state is neutral, never fallido (INV-12).
                const success = latestSuccessAnyPhase(relevantActivity);
                if (success) {
                    const failedAt = createdAtMs(failed.failed);
                    const successAt = createdAtMs(success);
                    if (failedAt > 0 && successAt > 0) {
                        if (successAt > failedAt) return result('completado');
                    } else {
                        return result('neutral');
                    }
                }
                return result('fallido', failed.cause);
            }
        }
        return result('fallido', transferFailureCause(st, actionResult));
    }

    if (actionResult && actionResult.error && st.active !== false) {
        return result('fallido', transferFailureCause(st, actionResult));
    }
    return result('neutral');
}

function actionResultCause(actionResult) {
    if (!actionResult || typeof actionResult !== 'object') return fallbackCause();
    const raw = actionResultError(actionResult) ||
        actionResult.message ||
        actionResult.cause ||
        actionResult.details ||
        actionResult.errorMessage ||
        '';
    return shortCause(raw);
}

// The real status payload is the first source of an honest cause. Rendering
// that payload must not collapse to the generic fallback just because an
// action result was absent or stale (the "no se pudo completar" symptom).
function statusPayloadCause(status) {
    if (!status || typeof status !== 'object') return '';
    const raw = status.cause ?? status.error ?? status.message ?? status.reason ??
        status.detail ?? status.details ?? '';
    if (typeof raw === 'boolean' || typeof raw === 'number') return '';
    return shortCause(raw, '');
}

export function transferFailureCause(status, actionResult) {
    return shortCause(statusPayloadCause(status) || actionResultCause(actionResult));
}

function latestFailureAnyPhase(activity) {
    const failed = latestMatching(activity, ['sync_push_failed', 'sync_pull_failed']);
    if (!failed) return null;
    return { failed, cause: shortCause(detailsText(failed)) };
}

function latestSuccessAnyPhase(activity) {
    return latestMatching(activity, [
        'sync_push_received', 'sync_push_success', 'sync_push_completed',
        'sync_pull_received', 'sync_pull_success', 'sync_pull_completed',
        'sync_completed',
    ]);
}

/**
 * Build one row per `rpId` in `state`.
 *
 * `state`: `{ [rpId]: transferStatusPayload }`
 * `projects`: rows from `/api/remote-projects` (`id`, `project_name`)
 * `activity`: durable sync activity entries (failure/cause source; phase 02);
 *   either scoped per rpId, or a flat `/api/activity` slice filtered per row.
 * `dismissedSet`: set of `rpId`s whose visible status was dismissed (phase 02)
 *
 * Returns `{ rpId, name, direction, bytes, total, pct, speed, status, cause }`.
 * `pct` is `null` when `total <= 0` (indeterminate); never invented.
 */
export function buildTransferRows(state, projects, activity, dismissedSet) {
    const source = state && typeof state === 'object' ? state : {};
    const rows = [];
    const hidden = dismissedSet === undefined ? dismissed : dismissedSet;
    // 24.15-08 (G-24.15-4D): tick() materializes one compound entry per live
    // direction and keeps the plain numeric entry only as the polling/settle
    // anchor (flagged `anchor:true`). Precompute which rpIds have compound
    // rows and which have any live entry, so the anchor itself never paints
    // a duplicate bar and a direction that just went inactive does not paint
    // a stale row while its sibling is still live.
    const rpIdsWithCompound = new Set();
    const rpIdsWithActive = new Set();
    for (const [k, v] of Object.entries(source)) {
        if (!v || typeof v !== 'object') continue;
        const p = parseTransferStoreKey(k);
        if (k.includes('|')) rpIdsWithCompound.add(p.rpId);
        if (v.active === true) rpIdsWithActive.add(p.rpId);
    }
    for (const [rpKey, st] of Object.entries(source)) {
        if (!st) continue;
        if (idIsDismissed(rpKey, /^\d+$/.test(rpKey) ? Number(rpKey) : rpKey, hidden)) continue;

        const parsed = parseTransferStoreKey(rpKey);
        // The numeric anchor is polling/settle bookkeeping once per-direction
        // compound entries exist for this rpId; it must not render alongside them.
        if (!rpKey.includes('|') && st.anchor === true && rpIdsWithCompound.has(parsed.rpId)) continue;
        const rpId = /^\d+$/.test(parsed.rpId) ? Number(parsed.rpId) : parsed.rpId;
        const src = parsed.source || st.source || '';
        const dirRaw = parsed.direction || st.direction || '';
        const sessionID = parsed.session_id || st.session_id || '';

        // Fase o dirección explícita. `subiendo`/`bajando` son las únicas
        // fases con bytes en vuelo; `iniciando` no es aún una barra activa.
        let phase = st.phase;
        if (!phase && dirRaw === 'upload') phase = PUSH_PHASE;
        else if (!phase && dirRaw === 'download') phase = PULL_PHASE;
        // 24.15-05 (G-24.15-3e): an explicit direction (store key or
        // st.direction, both folded into dirRaw above) wins over a residual
        // st.phase from an earlier attempt; the phase only decides the
        // direction when no explicit direction exists.
        if (dirRaw === 'push' || dirRaw === 'upload') phase = PUSH_PHASE;
        else if (dirRaw === 'pull' || dirRaw === 'download') phase = PULL_PHASE;
        let direction = 'neutral';
        if (phase === PUSH_PHASE) direction = 'subiendo';
        else if (phase === PULL_PHASE) direction = 'bajando';

        const bytes = toFiniteNumber(st.bytes);
        const total = toFiniteNumber(st.total);
        const pct = total > 0 ? Math.max(0, Math.min(100, Math.round(bytes * 100 / total))) : null;
        const name = st.project_name || projectNameFor(parsed.rpId, projects) || '';
        const scopedActivity = activityForRp(activity, parsed.rpId, name);
        const actionResult = st.actionResult || st.action_result || null;
        const resolved = resolveRowStatus(st, scopedActivity, actionResult);
        // 24.15-08 (G-24.15-4D): a row tick() already settled as completado
        // and marked inactive retires automatically — no manual dismiss.
        // The retirement requires that persisted conclusion; bytes==total by
        // appearance alone never retires a row. Completed rows without a
        // persisted tick conclusion keep today's dismissable rendering, and
        // fallido rows always persist until the user dismisses them (INV-12).
        if (st.active === false && st.resolvedStatus === 'completado') continue;
        // A compound sibling that went inactive while another direction of
        // the same rpId is still live is stale bookkeeping, not a second
        // terminal row — unless it carries real failure/retry evidence.
        if (rpKey.includes('|') && st.active !== true && rpIdsWithActive.has(parsed.rpId) &&
            resolved.status !== 'fallido' && resolved.status !== 'reintentando') continue;
        const renderedStatus = resolved.status;
        const renderedCause = resolved.cause;
        const isActive = st.active === true;

        // Estados que nunca implican bytes en vuelo, aunque `active` sea true:
        // parked/applied/rejected/expired/completado/fallido/dismissed/idle.
        const NON_BYTE_STATUSES = new Set([
            'parked', 'applied', 'rejected', 'expired', 'completado', 'fallido', 'dismissed', 'idle',
        ]);
        // Una fila con estado terminal o sin bytes no es una transferencia
        // activa de bytes aunque `active` sea true.
        const activeByteTransfer = isActive && phaseSupported(phase) && !NON_BYTE_STATUSES.has(renderedStatus);

        // 24.15-05 (G-24.15-3b): an idle seeded probe settled by tick()
        // (idle:true, no real attempt, no phase, no progress) paints no row.
        // Mirrors the render filter in transfer-panel-actions.js so the row
        // builder and the render agree; a settled real transfer keeps its
        // phase/progress and stays visible.
        if (st.idle === true && st.active !== true && !phase && !(bytes > 0) && !(total > 0)) continue;

        rows.push({
            id: rpKey,
            rpId,
            name,
            source: src,
            direction,   // 'subiendo' | 'bajando' | 'neutral'; dirección cruda en session metadata no se inventa
            session_id: sessionID,
            transport: st.transport || '',
            project_name: name,
            origin: st.origin || '',
            destination: st.destination || '',
            server: st.server || '',
            kind: st.kind || '',
            staged: Boolean(st.staged),
            parked: Boolean(st.parked),
            real_ack: Boolean(st.real_ack),
            bytes,
            total,
            pct,
            speed: activeByteTransfer ? sampleTransferSpeed(rpKey, st) : NEUTRAL_SPEED,
            status: renderedStatus,
            cause: renderedCause,
            phase: phaseSupported(phase) ? phase : null,
            active: isActive,
        });
    }
    return rows;
}

function phaseSupported(phase) {
    return phase === PUSH_PHASE || phase === PULL_PHASE;
}

/**
 * Parse a transferStore key into its components.
 *
 * Legacy keys are a plain `rpId` (String). Compound keys (24.9-03) are
 * `rpId|source|direction|session_id` so one row per transfer coexists with
 * the legacy rpId row; bytes are never summed across rows.
 */
function parseTransferStoreKey(key) {
    const parts = String(key).split('|');
    return {
        rpId: parts[0],
        source: parts[1] || '',
        direction: parts[2] || '',
        session_id: parts[3] || '',
    };
}

export function sourceDisplayLabel(source) {
    const labels = {
        server_push: t('transfer.source_server'),
        bridge: t('transfer.source_bridge'),
        sync: t('transfer.source_sync'),
        inbox: t('transfer.source_inbox'),
        upload: t('transfer.source_upload'),
        download: t('transfer.source_download'),
    };
    return labels[source] || source;
}

/**
 * Honest transfer speed for one remote project.
 *
 * `current` / `previous` are samples shaped like the real transfer status:
 * `{ bytes, updatedMs, phase, started }`. `updatedMs` is milliseconds derived
 * from the payload's real `updated` timestamp; `started` and `phase` come from
 * the payload. `nowMs` is accepted for callers but never read: no `Date.now()`
 * and no invented clock. Rate = byte delta / elapsed seconds.
 *
 * Neutral `—` unless two reliable samples prove a rate:
 * - a sample is missing;
 * - `dt <= 0`;
 * - `bytes` went backwards (`delta < 0`, e.g. resume from a `.part` offset);
 * - `phase` or `started` changed;
 * - any input is not finite.
 *
 * `delta === 0` with `dt > 0` is REAL 0 B/s, not `—`. Negative speed is never
 * returned. `delta < 0`, `phase`, and `started` changes reset the window in
 * `sampleTransferSpeed`; byte regression on resume (`progressWriter.sent:start`)
 * starts a fresh window at the lower byte count.
 */
export function formatSpeed(current, previous, nowMs) {
    void nowMs;   // pure helper: timestamps come from the real payload samples
    if (!current || !previous || typeof current !== 'object' || typeof previous !== 'object') {
        return NEUTRAL_SPEED;
    }

    const currentBytes = finiteNumberOrNull(current.bytes);
    const previousBytes = finiteNumberOrNull(previous.bytes);
    if (currentBytes === null || previousBytes === null) return NEUTRAL_SPEED;

    const currentUpdatedMs = sampleUpdatedMs(current);
    const previousUpdatedMs = sampleUpdatedMs(previous);
    if (currentUpdatedMs === null || previousUpdatedMs === null) return NEUTRAL_SPEED;

    const dtMs = currentUpdatedMs - previousUpdatedMs;
    const deltaBytes = currentBytes - previousBytes;
    if (!Number.isFinite(dtMs) || !Number.isFinite(deltaBytes)) return NEUTRAL_SPEED;
    if (dtMs <= 0 || deltaBytes < 0) return NEUTRAL_SPEED;
    if (samplePhase(current) !== samplePhase(previous)) return NEUTRAL_SPEED;
    if (sampleStarted(current) !== sampleStarted(previous)) return NEUTRAL_SPEED;

    const rateBytesPerSecond = deltaBytes / (dtMs / 1000);
    if (!Number.isFinite(rateBytesPerSecond) || rateBytesPerSecond < 0) return NEUTRAL_SPEED;
    return formatSpeedBytes(rateBytesPerSecond) + '/s';
}

// Last real sample per rpId. In-memory only; no persistence, no transfer
// mutation, no server contact. Reset hooks clear it for tests.
const speedSamples = new Map();

/**
 * Feed one real status payload for `rpId` through `formatSpeed`, keeping a
 * short per-transfer window. Returns `NEUTRAL_SPEED` until two valid samples
 * with `dt > 0`, no byte regression, and unchanged `phase` / `started` exist.
 */
export function sampleTransferSpeed(rpId, currentStatus) {
    const key = String(rpId);
    const current = speedSampleFromStatus(currentStatus);
    if (!current) { speedSamples.delete(key); return NEUTRAL_SPEED; }

    const previous = speedSamples.get(key) || null;

    if (previous &&
        current.updatedMs === previous.updatedMs &&
        current.bytes === previous.bytes &&
        current.phase === previous.phase &&
        current.started === previous.started) {
        // Re-render with no new backend sample: do not invent a `dt===0` drop
        // or a `0`; keep the last rate that `formatSpeed` actually produced.
        return previous.speed || NEUTRAL_SPEED;
    }

    // On byte regression, phase/started changes, or timestamp reset, the
    // current real sample becomes the first point of a fresh window. `dt===0`
    // does not invent a rate; it simply has no second valid sample yet.
    const resetConditions = Boolean(previous && (
        current.updatedMs - previous.updatedMs < 0 ||
        current.bytes - previous.bytes < 0 ||
        current.phase !== previous.phase ||
        current.started !== previous.started
    ));
    if (resetConditions) speedSamples.delete(key);

    const speed = formatSpeed(current, previous, undefined);

    // `dt===0`, `delta===0`, or another invalid short-window sample does not
    // invent a rate; current real bytes/time can seed a later contiguous window.
    speedSamples.set(key, { ...current, speed });
    return speed;
}

function speedSampleFromStatus(status) {
    if (!status || typeof status !== 'object') return null;
    const bytes = finiteNumberOrNull(status.bytes);
    const updatedMs = sampleUpdatedMs(status);
    if (bytes === null || updatedMs === null) return null;
    return {
        bytes,
        updatedMs,
        phase: samplePhase(status),
        started: sampleStarted(status),
        speed: NEUTRAL_SPEED,
    };
}

function finiteNumberOrNull(value) {
    if (value == null || value === '') return null;
    const n = Number(value);
    return Number.isFinite(n) ? n : null;
}

function sampleUpdatedMs(sample) {
    if (!sample || typeof sample !== 'object') return null;

    const explicit = sample.updatedMs ?? sample.updated_ms ?? sample.updatedAtMs ?? sample.updated_at_ms;
    if (explicit != null && explicit !== '') {
        const explicitNumber = Number(explicit);
        if (Number.isFinite(explicitNumber)) return explicitNumber;
    }

    const raw = sample.updatedMs ?? sample.updated ?? sample.updated_at ?? sample.updatedAt;
    if (raw == null || raw === '') return null;
    if (typeof raw === 'number') return Number.isFinite(raw) ? raw : null;

    const text = String(raw).trim();
    if (!text) return null;
    if (/^[+-]?(?:\d+|\d*\.\d+)$/.test(text)) {
        const numeric = Number(text);
        return Number.isFinite(numeric) ? numeric : null;
    }
    const parsed = Date.parse(text);
    return Number.isFinite(parsed) ? parsed : null;
}

function samplePhase(sample) {
    return sample && sample.phase != null ? String(sample.phase) : '';
}

function sampleStarted(sample) {
    if (!sample || typeof sample !== 'object') return '';
    const raw = sample.started ?? sample.started_at ?? sample.startedAt ?? sample.startedMs ?? '';
    if (raw == null || raw === '') return '';
    return String(raw);
}

function formatSpeedBytes(bytesPerSecond) {
    if (bytesPerSecond === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = Math.floor(Math.log(bytesPerSecond) / Math.log(k));
    if (!Number.isFinite(i)) i = 0;
    i = Math.max(0, Math.min(i, sizes.length - 1));
    const scaled = bytesPerSecond / Math.pow(k, i);
    const value = parseFloat(scaled.toFixed(2));
    // A proven positive rate must never round down to the real `0 B/s`.
    // `< 1 B/s` is honest here; `0 B/s` is reserved for measured zero throughput.
    if (value === 0 && scaled > 0) return '< 1 B';
    return value + ' ' + sizes[i];
}

// Test-only reset hook.
export function _resetTransferPanelForTests() {
    dismissed.clear();
    speedSamples.clear();
}
