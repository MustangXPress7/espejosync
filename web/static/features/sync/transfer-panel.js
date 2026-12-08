/**
 * Global transfer panel helpers (24.5-01).
 *
 * Pure logic for the fixed per-transfer progress panel. No bundle imports;
 * rendering lives in app.js. esbuild inlines this module into dist/app.js.
 *
 * One row per remote project (`rpId`); names come from `project_name` on
 * `/api/remote-projects`, never from absolute filesystem paths.
 */

export const STATUS_LABELS = {
    subiendo: 'subiendo',
    bajando: 'bajando',
    reintentando: 'reintentando',
    completado: 'completado',
    fallido: 'fallido',
    neutral: 'sin estado',
};

export const NEUTRAL_SPEED = '—';

const PUSH_PHASE = 'push';
const PULL_PHASE = 'pull';

function toFiniteNumber(value) {
    const n = Number(value);
    return Number.isFinite(n) && n > 0 ? n : 0;
}

// A row never shows an absolute path: if one arrives, only the final component
// survives. Backend `project_name` wins; no raw path is ever published.
function safeProjectName(raw, rpId) {
    let name = typeof raw === 'string' ? raw.trim() : '';
    if (!name) return 'Proyecto ' + rpId;
    const hasSeparator = name.includes('/') || name.includes('\\');
    const hasMarkup = name.includes('<') || name.includes('>');
    if (hasSeparator && !hasMarkup) {
        const parts = name.split(/[\\/]/);
        const last = parts[parts.length - 1] || '';
        name = last.trim() || 'Proyecto ' + rpId;
    }
    return name;
}

function findProject(rpKey, projects) {
    const list = Array.isArray(projects) ? projects : [];
    for (const p of list) {
        if (!p) continue;
        if (String(p.id) === rpKey) return p;
        if (p.project_id != null && String(p.project_id) === rpKey) return p;
    }
    return null;
}

function projectNameFor(rpKey, projects) {
    const p = findProject(rpKey, projects);
    if (!p) return 'Proyecto ' + rpKey;
    return safeProjectName(p.project_name || p.name, rpKey);
}

function idIsDismissed(rpKey, rpId, dismissed) {
    if (!dismissed) return false;
    const has = typeof dismissed.has === 'function' ? dismissed.has.bind(dismissed) : null;
    if (!has) return false;
    return has(rpKey) || has(rpId) || has(String(rpKey));
}

/**
 * Resolve the honest status key for a transfer.
 *
 * `status` is the transfer status payload (or a current status key). `activity`
 * carries durable sync activity (used by later phases); `actionResult` carries
 * the per-row action outcome (used by later phases). Phases outside
 * `push|pull` are neutral — never `subiendo`/`bajando`.
 */
export function resolveRowStatus(status, activity, actionResult) {
    void activity;
    void actionResult;
    const phase = status && typeof status === 'object' ? status.phase : status;
    if (status && typeof status === 'object' && status.active === false) return 'neutral';
    if (phase === PUSH_PHASE || status === 'subiendo') return 'subiendo';
    if (phase === PULL_PHASE || status === 'bajando') return 'bajando';
    return 'neutral';
}

/**
 * Build one row per `rpId` in `state`.
 *
 * `state`: `{ [rpId]: transferStatusPayload }`
 * `projects`: rows from `/api/remote-projects` (`id`, `project_name`)
 * `activity`: durable sync activity entries (failure/cause source; phase 02)
 * `dismissed`: set of `rpId`s whose visible status was dismissed (phase 02)
 *
 * Returns `{ rpId, name, direction, bytes, total, pct, speed, status, cause }`.
 * `pct` is `null` when `total <= 0` (indeterminate); never invented.
 */
export function buildTransferRows(state, projects, activity, dismissed) {
    const source = state && typeof state === 'object' ? state : {};
    const rows = [];
    for (const [rpKey, st] of Object.entries(source)) {
        if (!st || st.active === false) continue;
        if (idIsDismissed(rpKey, /^\d+$/.test(rpKey) ? Number(rpKey) : rpKey, dismissed)) continue;

        const rpId = /^\d+$/.test(rpKey) ? Number(rpKey) : rpKey;
        const phase = st.phase;
        let direction = 'neutral';
        if (phase === PUSH_PHASE) direction = 'subiendo';
        else if (phase === PULL_PHASE) direction = 'bajando';

        const bytes = toFiniteNumber(st.bytes);
        const total = toFiniteNumber(st.total);
        const pct = total > 0 ? Math.max(0, Math.min(100, Math.round(bytes * 100 / total))) : null;

        rows.push({
            rpId,
            name: projectNameFor(rpKey, projects),
            direction,
            bytes,
            total,
            pct,
            speed: NEUTRAL_SPEED,
            status: resolveRowStatus(st, activity, null),
            cause: '',
        });
    }
    return rows;
}

/**
 * Honest transfer speed. Implemented in phase 24.5-03; neutral `—` until a
 * reliable sample exists. `bytesDelta` / `msDelta` are byte/ms deltas.
 */
export function formatSpeed(bytesDelta, msDelta) {
    void bytesDelta;
    void msDelta;
    return NEUTRAL_SPEED;
}

// Test-only reset hook.
export function _resetTransferPanelForTests() {
    // No module-level mutable state in phase 01; later phases reset samples.
}
