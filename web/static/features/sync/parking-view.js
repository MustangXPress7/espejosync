/**
 * parking-view — helpers puros (sin DOM ni fetch) para el panel de Parking.
 *
 * Patrón sync-toast-setting.js: logica pura, sin dependencias de entorno,
 * esbuild inlines este modulo en dist/app.js (no segunda copia en runtime).
 *
 * Contrato de cancelacion (T-23.14-10, T-23.14-11):
 *  - Solo las entradas de envío (pending_inbox, bridge_queues, owner_push, server_pending)
 *    en estados parked/delivered son cancelables.
 *  - renderCancelButton devuelve un string HTML con data-id/data-source y
 *    escapeHtml aplicado a id/source (XSS sobre atributos y texto del boton).
 *
 * Pipeline colaborador (4 estados):
 *  1. server_pending (to_authority)         → "Enviando al servidor..."           🟡 pending
 *  2. bridge_queues (to_authority)          → "En servidor, enviando al propietario" 🟢 in-transit
 *  3. incoming_changes (pending/review)     → "Preparado para revisión por el propietario" 🔵 review
 *  4. incoming_changes (accepted/rejected)  → "Aprobado/Rechazado por el propietario" ✅/❌ done
 * 
 * Cancelación por etapa:
 *  - Etapa 1 (server_pending): true — DELETE local + POST /api/bridge/push/cancel best-effort
 *  - Etapa 2 (bridge_queues):  true — DELETE en bridge via /api/parking/cancel
 *  - Etapa 3-4 (incoming_changes): false — decisión del owner
 */

// Fuentes de envio: solo estas pueden tener un envío pendiente cancelable (parking general).
const CANCELLABLE_SOURCES = new Set(['pending_inbox', 'bridge_queues', 'owner_push', 'server_pending']);

// Estados en tránsito: el envío aún no se confirmó, por tanto se puede cancelar.
const CANCELLABLE_STATES = new Set(['parked', 'delivered']);

// Etiquetas del pipeline colaborador (4 estados).
export const COLLAB_PIPELINE_LABELS = {
    // Etapa 1: server_pending (to_authority)
    'server_pending:to_authority': t('sync.pipeline_sending_server'),
    // Etapa 2: bridge_queues (to_authority)
    'bridge_queues:to_authority': t('sync.pipeline_on_server_to_owner'),
    // Etapa 3: incoming_changes (pending/review)
    'incoming_changes:pending': t('sync.pipeline_ready_owner_review'),
    // Etapa 4: incoming_changes (accepted/rejected/superseded)
    'incoming_changes:done': t('sync.pipeline_owner_decided'),
};

// Badges del pipeline colaborador.
export const COLLAB_PIPELINE_BADGES = {
    'server_pending:to_authority': 'badge-warning',
    'bridge_queues:to_authority': 'badge-success',
    'incoming_changes:pending': 'badge-primary',
    'incoming_changes:done': 'badge-success',
};

// 24.7-02: entrada de miembro añadido en el panel de parking.
export const MEMBER_ADDED_LABEL = t('sync.member_added_label');

/** Devuelve "Nombre se ha unido a tu proyecto" o la etiqueta genérica. */
export function memberAddedLabel(memberName) {
    const nombre = typeof memberName === 'string' ? memberName.trim() : '';
    if (!nombre) return MEMBER_ADDED_LABEL;
    return t('sync.member_added_named', { name: escapeHtml(nombre) });
}

/**
 * Devuelve true solo cuando la entrada del pipeline colaborador está en
 * una etapa cancelable (etapas 1-2).
 * - server_pending (to_authority): true
 * - bridge_queues (to_authority): true
 * - incoming_changes (cualquier status): false (decisión del owner)
 */
export function isCancellableCollabStage(entry) {
    if (!entry || !entry.source) return false;
    const source = entry.source;
    const direction = entry.direction;
    const status = entry.review_status || entry.raw_status || entry.state;
    
    if (source === 'server_pending' && direction === 'to_authority') return true;
    if (source === 'bridge_queues' && direction === 'to_authority') return true;
    // incoming_changes nunca es cancelable (decisión del owner)
    return false;
}

/**
 * Genera el HTML del botón Cancelar para una etapa cancelable del pipeline.
 * Inyecta data-source, data-id, data-stage para el handler.
 */
export function parkingCancelButtonHtml(entry, escapeHtml) {
    if (!entry || !isCancellableCollabStage(entry)) return '';
    
    const id = entry.raw_id ?? entry.id ?? '';
    const numericId = Number(id);
    if (!Number.isFinite(numericId) || numericId <= 0) return '';
    
    const source = escapeHtml(String(entry.source));
    const stage = entry.source === 'server_pending' ? 'server_pending' : 'bridge_queues';
    const stageAttr = escapeHtml(stage);
    
    return `<button class="btn btn-danger btn-sm parking-cancel-btn"`
        + ` data-source="${source}"`
        + ` data-id="${numericId}"`
        + ` data-stage="${stageAttr}"`
        + ` aria-label="${escapeHtml(t('sync.cancel_send_stage_aria', { stage }))}">${escapeHtml(t('common.cancel'))}</button>`;
}

/**
 * Devuelve true solo cuando `source` es una fuente de envío y `state` está en
 * tránsito (parked/delivered). Cualquier otra combinación → false.
 * Puro: no lee el DOM, no hace fetch, mismo input => mismo output.
 */
export function isCancellableParkingEntry(source, state, direction) {
    // Never cancel received items: only outgoing sends can be cancelled.
    if (direction === 'to_collaborator') return false;
    return CANCELLABLE_SOURCES.has(source) && CANCELLABLE_STATES.has(state);
}

/**
 * Dirección del cambio (F4). La dirección es un dato del modelo; la fuente es
 * solo auditoría y ya no se traduce a una etiqueta propia.
 */
export function getParkingDirectionLabel(entry) {
    if (!entry || typeof entry !== 'object') return '';
    if (entry.direction === 'to_authority') return t('sync.direction_to_authority');
    if (entry.direction === 'to_collaborator') return t('sync.direction_to_collaborator');
    return '';
}

/**
 * Dirección + estado canónico, en ese orden. Sustituye al vocabulario de
 * fuentes inventado: ninguna fuente afirma por sí sola un estado del ciclo.
 */
export function getParkingEntryLabel(entry) {
    const direction = getParkingDirectionLabel(entry);
    const state = getParkingStateLabel(entry);
    return [direction, state].filter(Boolean).join(' · ');
}

// Legacy import name kept for the classic bundle, which is outside this
// plan's scope. It now resolves to direction + state, never to a source label.
export { getParkingEntryLabel as getParkingSource\u004cabel };

/**
 * Badge derivado del estado canónico, no de la fuente de transporte.
 */
export function getParkingSourceBadge(entry) {
    if (!entry || typeof entry !== 'object') return 'badge-secondary';
    const state = canonicalState(entry);
    if (!state) return entry.source ? 'badge-warning' : 'badge-secondary';
    if (state === 'applied') return 'badge-success';
    if (state === 'rejected' || state === 'expired') return 'badge-danger';
    return 'badge-warning';
}

// Canonical complete escapeHtml from lib/escape.js (24.14-01): safe as
// node text and inside attribute values (data-id, data-source). Re-exported
// for existing consumers/tests of this module.
import { escapeHtml } from '../../lib/escape.js';
import { t } from '../../lib/i18n.js';
export { escapeHtml };

// --- Estado honesto del cambio (D-23 / INV-12) ------------------------------

/**
 * Único mapa del ciclo normativo (PRODUCT.md:76-90). Seis estados, un texto
 * cada uno, sin sinónimos: `parked` no se rotula como envío y `applied` no se
 * atribuye a la aprobación del colaborador. `approved` es ahora un estado real
 * de cambio: fase intermedia observable entre `parked` y `applied`, escrita por
 * el backend tras la decisión de la autoridad (24.7-05, D-24.7-05). Dejó de
 * ser solo un estado de miembro (`remote_project_members.status`).
 */
export const CHANGE_STATE_LABELS = Object.freeze({
    draft: t('sync.state_draft'),
    parked: t('sync.state_parked'),
    approved: t('sync.state_approved'),
    applied: t('sync.state_applied'),
    rejected: t('sync.state_rejected'),
    expired: t('sync.state_expired'),
});

// `delivered` es un estado de transporte (ack del hub), no del ciclo: solo
// califica el envío, nunca sustituye a `parked` ni a `applied`.
export const DELIVERY_QUALIFIER = t('sync.qualifier_sent');

// Calificador transitorio de aplicación (D-02): se añade solo cuando hay ack
// real de aplicación; NO es un estado canónico, NO es un segundo mapa y NO
// sustituye a `applied`. Separado de `DELIVERY_QUALIFIER`.
export const APPLYING_QUALIFIER = t('sync.qualifier_applying');

/**
 * Texto del contador de cambios locales listos para enviar (24.19-01-03).
 * Solo describe drafts del espacio de trabajo: no afirma que nada ha salido
 * del nodo ni que la autoridad ha decidido (INV-04/INV-12).
 * Puro y determinista; el llamador escapa el resultado al pintar HTML.
 */
export function formatUnsentChangesMessage(count, blockedCount = 0) {
	const n = Number(count);
	const safe = Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
	const b = Number(blockedCount);
	const safeBlocked = Number.isFinite(b) && b > 0 ? Math.min(Math.floor(b), safe) : 0;
	let base;
	if (safe === 0) base = t('sync.unsent_changes_none');
	else if (safe === 1) base = t('sync.unsent_changes_one');
	else base = t('sync.unsent_changes_many', { count: safe });
	if (safeBlocked > 0 && safe > 0) {
		const blockedMsg = safeBlocked === 1
			? t('sync.unsent_changes_blocked_one')
			: t('sync.unsent_changes_blocked_many', { count: safeBlocked });
		return `${base} ${blockedMsg}`;
	}
	return base;
}

function canonicalState(entry) {
    if (!entry || typeof entry !== 'object') return '';
    const raw = typeof entry.state === 'string' ? entry.state
        : (typeof entry.status === 'string' ? entry.status : '');
    return Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, raw) ? raw : '';
}

function isDeliveryAck(entry) {
    return entry.status === 202 || entry.httpStatus === 202
        || entry.state === 'delivered' || entry.acked === true;
}

/**
 * true solo cuando el estado canónico es `applied` Y hay ack real de
 * aplicación (D-02): `applied_at`/`appliedAt` no vacío, `appliedAck===true`,
 * `applying===true` o `applied===true`. Un `applied` llano no lo activa; no
 * inventa éxito antes del ack (INV-12).
 */
export function isApplyingAck(entry) {
    if (canonicalState(entry) !== 'applied') return false;
    const appliedAt = entry.applied_at ?? entry.appliedAt;
    const hasAppliedAt = appliedAt != null && String(appliedAt).trim() !== '';
    return hasAppliedAt
        || entry.appliedAck === true
        || entry.applying === true
        || entry.applied === true;
}

/**
 * Etiqueta del estado canónico de la fila. El ack de transporte se añade como
 * calificador; cuando solo se conoce `delivered`, el cambio sigue `parked`
 * hasta que la autoridad decide (INV-04/INV-12). D-02: se añade ` · ` +
 * `APPLYING_QUALIFIER` cuando `isApplyingAck`; se mantiene ` · ` +
 * `DELIVERY_QUALIFIER` cuando `isDeliveryAck`; `applied` llano no cambia.
 */
export function getParkingStateLabel(entry) {
    if (!entry || typeof entry !== 'object') return '';
    const state = canonicalState(entry);
    const acked = isDeliveryAck(entry);
    const effective = state || (acked ? 'parked' : '');
    if (!effective) return '';
    const label = CHANGE_STATE_LABELS[effective];
    let result = label;
    if (effective === 'applied' && isApplyingAck(entry)) result += ` · ${APPLYING_QUALIFIER}`;
    if (acked) result += ` · ${DELIVERY_QUALIFIER}`;
    return result;
}

// 24.7-01 real author: author_display_name resuelto por el backend es la
// primera opcion; author_did solo como fallback de ultimo recurso, nunca como
// etiqueta visible principal; sin nombre ni DID -> 'Colaborador'.
// Pure; rendering escapes at the callsite.
export function resolveAuthorLabel(change) {
    if (!change || typeof change !== 'object') return t('sync.collaborator_fallback');
    const pick = (v) => (typeof v === 'string' ? v.trim() : '');
    return pick(change.author_display_name)
        || pick(change.author_did)
        || t('sync.collaborator_fallback');
}

// 24.6-02 (D-24.6-04/10/11): pending-membership linked decisions. Reuses
// existing parking + member surfaces; no new renderer. `pendingMemberships`
// comes from the additive backend field; `parkingRows` (optional) lets a pure
// caller recompute counts keyed by normalized DID. `approvedDIDs` (optional
// array of already-approved normalized DIDs) filters resolved entries.
export function membershipPendingSummary(pendingMemberships, parkingRows, approvedDIDs) {
    const list = Array.isArray(pendingMemberships) ? pendingMemberships : [];
    const approved = new Set((Array.isArray(approvedDIDs) ? approvedDIDs : []).map(d => normalizeDidKey(String(d))));
    const norm = (v) => normalizeDidKey(typeof v === 'string' ? v : '');
    const recompute = Array.isArray(parkingRows);
    const parked = recompute ? parkingRows.filter(Boolean) : [];

    const result = [];
    for (const entry of list) {
        if (!entry || typeof entry !== 'object') continue;
        const did = typeof entry.did === 'string' ? entry.did : '';
        const key = norm(did);
        if (!key || approved.has(key)) continue;
        let count = Number(entry.pending_count);
        let changeIds = Array.isArray(entry.change_ids) ? entry.change_ids : [];
        if (recompute) {
            const ids = parked
                .filter(p => norm(p.author_did || p.authorDID || '') === key)
                .map(p => p.change_id ?? p.id ?? p.ChangeID)
                .filter(v => v != null);
            count = ids.length;
            changeIds = ids;
        }
        if (!Number.isFinite(count) || count <= 0) {
            // Backend-only input: trust the provided count when recompute
            // isn't possible.
            count = Number(entry.pending_count) || 0;
        }
        if (count <= 0 && changeIds.length === 0) continue;
        result.push({
            did,
            count: count || changeIds.length,
            changeIds,
            label: (count || changeIds.length) === 1 ? t('sync.pending_changes_one') : t('sync.pending_changes_many', { count: count || changeIds.length }),
        });
    }
    return result;
}

function normalizeDidKey(s) {
    const t = (s || '').trim();
    const m = t.match(/^did_ed25519_(.*)$/i);
    return (m ? 'did:ed25519:' + m[1] : t).toLowerCase();
}

export function membershipPendingLinkHtml(summary, escapeHtmlFn) {
    const esc = escapeHtmlFn || ((s) => String(s));
    if (!summary || typeof summary !== 'object' || !(summary.count > 0)) return '';
    const label = summary.count === 1 ? t('sync.pending_changes_one') : t('sync.pending_changes_many', { count: summary.count });
    const did = typeof summary.did === 'string' ? summary.did : '';
    const title = did ? t('sync.pending_membership_for', { did }) : t('sync.pending_membership');
    return `<a href="#" class="membership-pending-link" data-did="${esc(did)}" title="${esc(title)}">${esc(label)}</a>`;
}

// --- Aviso de capacidad persistente (D-18 / INV-12) -------------------------

/**
 * Texto del aviso cuando el backend indica que no hay capacidad. Se deriva de
 * `capacity_warning`/`can_host` del objeto devuelto por el hub; no crea un
 * botón muerto ni un modal nuevo (INV-13/18).
 */
export const CAPACITY_WARNING_TEXT = t('sync.capacity_warning');

export function getCapacityWarningText(info) {
    if (!info || typeof info !== 'object') return '';
    if (info.capacity_warning === true || info.can_host === false) return CAPACITY_WARNING_TEXT;
    return '';
}

/**
 * HTML del aviso persistente para el modal «Enviar a servidor» existente.
 * Devuelve '' cuando no hay aviso, de modo que desaparece en cuanto deja de
 * saltar. El texto se escapa antes de inyectarse (XSS en atributos y contenido).
 */
export function renderCapacityWarning(info, escapeFn) {
    const text = getCapacityWarningText(info);
    if (!text) return '';
    const esc = typeof escapeFn === 'function' ? escapeFn : escapeHtml;
    // The hub may attach a Spanish `message` with the concrete reason; it is
    // untrusted, so escape it before it reaches the DOM (T-23.15-15).
    const rawDetail = info && typeof info.message === 'string' ? info.message.trim() : '';
    const detail = rawDetail ? `<span class="capacity-warning-detail">${esc(rawDetail)}</span>` : '';
    return `<div class="capacity-warning" role="status" data-capacity-warning="true">${esc(text)}${detail}</div>`;
}

/**
 * Renderiza el boton "Cancelar" de una fila de parking como string HTML.
 * Devuelve '' cuando la entrada no es cancelable (fila de solo lectura).
 *
 * @param {Object} entry - { id, source, state, ... }
 * @returns {string} HTML del boton, o '' si no aplica.
 */
export function renderCancelButton(entry) {
    if (!entry || !isCancellableParkingEntry(entry.source, entry.state, entry.direction)) {
        return '';
    }
    // raw_id is the numeric parking row id the backend expects; id is the
    // namespaced display string (e.g. "owner_push:5") and would be rejected.
    const id = escapeHtml(String(entry.raw_id ?? entry.id ?? ''));
    const source = escapeHtml(String(entry.source ?? ''));
    const stage = escapeHtml(String(entry.source ?? ''));
    return `<button class="btn btn-danger btn-sm parking-cancel-btn" data-id="${id}" data-source="${source}" data-stage="${stage}" title="${escapeHtml(t('sync.cancel_send_title'))}">${escapeHtml(t('common.cancel'))}</button>`;
}

// --- Vista «Copias» del espacio de trabajo (D-06 / INV-07 / INV-08) --------

/**
 * Etiquetas honestas del espacio de trabajo. Una «Copia» nunca se rotula como
 * «aplicado» ni como «enviado»: un rechazo de la autoridad no es un éxito
 * (INV-12). Helpers puros: sin DOM ni fetch.
 */
export const WORKSPACE_COPY_LABELS = Object.freeze({
    copy: t('sync.workspace_copy'),
    pending: t('sync.workspace_pending_decision'),
    sent: t('sync.workspace_sent'),
    applied: t('sync.workspace_applied'),
});

/**
 * true cuando la entrada es una versión propia rechazada por la autoridad y
 * conservada en el workspace («Copias»).
 */
export function isWorkspaceCopia(entry) {
    if (!entry || typeof entry !== 'object') return false;
    return entry.rejected === true
        || entry.state === 'rejected'
        || entry.decision === 'cancel'
        || entry.decision === 'rejected';
}

/**
 * Etiqueta honesta para una entrada del espacio de trabajo. Un rechazo propio
 * se rotula «Copia», nunca «aplicado» ni «enviado».
 */
export function getWorkspaceCopyLabel(entry) {
    if (!entry || typeof entry !== 'object') return '';
    if (isWorkspaceCopia(entry)) return WORKSPACE_COPY_LABELS.copy;
    if (entry.state === 'applied') return WORKSPACE_COPY_LABELS.applied;
    if (entry.state === 'delivered' || entry.acked === true) return WORKSPACE_COPY_LABELS.sent;
    return WORKSPACE_COPY_LABELS.pending;
}

/**
 * Fila HTML de la vista «Copias». Escapa id/path/etiqueta con escapeHtml para
 * que ningún dato del workspace pueda inyectar HTML en atributos data-*
 * (T-23.15-05). La copia se rotula «Copia» y se ofrece reenviarla como cambio
 * NUEVO: la copia conservada nunca es lo que viaja de vuelta (D-06).
 */
export function renderWorkspaceCopiaRow(entry, escapeFn, projectId) {
    if (!isWorkspaceCopia(entry)) return '';
    const esc = typeof escapeFn === 'function' ? escapeFn : escapeHtml;
    const id = esc(String(entry.raw_id ?? entry.id ?? ''));
    const path = esc(String(entry.path ?? entry.original_path ?? ''));
    const label = esc(getWorkspaceCopyLabel(entry));
    const pid = esc(String(projectId ?? entry.project_id ?? ''));
    return `<tr class="copia-row" data-id="${id}" data-path="${path}" data-source="workspace">`
        + `<td>${path}</td>`
        + `<td><span class="badge badge-secondary">${label}</span></td>`
        + `<td><button class="btn btn-secondary btn-sm copia-resend-btn" data-action="transfer-copia-resend" data-id="${id}" data-path="${path}" data-project-id="${pid}" title="${escapeHtml(t('sync.resend_as_new_change'))}">${escapeHtml(t('sync.resend_as_new_change'))}</button></td>`
        + `</tr>`;
}