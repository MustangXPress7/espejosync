/**
 * 23.17.1 (bug 3): render del panel de alertas desde la MISMA fuente que el
 * badge — `/api/activity`. El bus de toasts es efímero y se pierde al recargar,
 * así que no puede explicar el contador de no leídas que sí viene del backend.
 * 
 * Módulo puro (sin DOM ni fetch): app.js compone el HTML con estas funciones y
 * los tests las cubren sin arrancar la SPA. Todo el texto visible va escapado
 * y en español; el código y las rutas se conservan tal cual.
 */
import { escapeText, escapeAttr } from '../../lib/escape.js';
import { renderEmptyState } from '../../ui/render-helpers.js';
import { getParkingStateLabel } from './parking-view.js';
import { t, getLocale } from '../../lib/i18n.js';

/** Etiqueta legible de una acción del log de actividad. */
function humanizeActivityAction(action) {
    const words = String(action)
        .split(/[_\-.]+/)
        .filter(Boolean)
        .map((part) => part.toLowerCase());
    if (words.length === 0) return '';
    const text = words.join(' ');
    return text.charAt(0).toUpperCase() + text.slice(1);
}

/** Etiqueta legible de una acción del log de actividad. */
export function activityActionLabel(action) {
    const key = {
        upload: 'sync.action_upload',
        delete: 'sync.action_delete',
        mkdir: 'sync.action_mkdir',
        move: 'sync.action_move',
        download: 'sync.action_download',
        sync_push_started: 'sync.action_sync_push_started',
        sync_push_received: 'sync.action_sync_push_received',
        sync_push_failed: 'sync.action_sync_push_failed',
        sync_pull_started: 'sync.action_sync_pull_started',
        sync_pull_received: 'sync.action_sync_pull_received',
        sync_pull_failed: 'sync.action_sync_pull_failed',
        sync_push_skipped: 'sync.action_sync_push_skipped',
        auto_sync_applied: 'sync.action_auto_sync_applied',
        changes_published: 'sync.action_changes_published',
        sync_completed: 'sync.action_sync_completed',
        exclusion_created: 'sync.action_exclusion_created',
        exclusion_reverted: 'sync.action_exclusion_reverted',
        permanent_refusal: 'sync.action_permanent_refusal',
        accepted: 'sync.action_accepted',
        rejected: 'sync.action_rejected',
        contact_request_accepted: 'sync.contact_request_accepted',
        member_revoked: 'projects.member_revoked',
        // 25.6-25: acciones de bloqueo/envío forzado del backend que antes
        // caían al fallback "Notificación: Project locked" (texto en inglés).
        project_locked: 'sync.action_project_locked',
        project_unlocked: 'sync.action_project_unlocked',
        project_force_sync: 'sync.action_project_force_sync',
        force_push: 'sync.action_force_push',
        // 24.6-02 membership resolution trace
        membership_included: 'sync.action_membership_included',
        membership_excluded: 'sync.action_membership_excluded',
    }[action];
    if (key) return t(key);
    const raw = String(action || '').trim();
    if (!raw) return t('sync.activity_fallback');
    const readable = humanizeActivityAction(raw);
    if (!readable) return t('sync.activity_fallback');
    return t('sync.unknown_activity', { type: readable });
}

/** Nombre visible del actor: el backend ya resuelve display_name. */
export function activityActorName(activity) {
    const a = activity || {};
    return String(a.display_name || a.username || t('sync.someone'));
}

function activityTime(iso) {
    const dt = new Date(iso);
    if (Number.isNaN(dt.getTime())) return '—';
    return dt.toLocaleTimeString(getLocale());
}

/**
 * Fila del panel. `is_new` solo cambia la clase (sin inventar estado):
 * una entrada no leída se marca, pero muestra el mismo texto.
 */
export function activityAlertHtml(activity) {
    const a = activity || {};
    const actor = escapeText(activityActorName(a));
    const action = escapeText(activityActionLabel(a.action));
    const path = a.path ? ' ' + escapeText(String(a.path)) : '';
    const when = escapeText(activityTime(a.created_at));
    const cls = a.is_new ? 'activity-item activity-item-new' : 'activity-item';
    return `<div class="${cls}" data-activity-id="${escapeAttr(String(a.id || 0))}">` + `<div class="activity-body"><div class="activity-text">${actor} ${action}${path}</div>` + `<div class="activity-meta">${when}</div></div></div>`;
}

/**
 * 261215-u5o (PRODUCT deferred-delivery #4): one expired parked row as an
 * alert row. Canonical parking state label only (single state renderer),
 * escaped target when present, no buttons and no decision actions: expiry
 * is a retention outcome, not a decision the authority can still take.
 */
export function expiredParkingAlertHtml(entry) {
    const e = entry || {};
    const label = escapeText(getParkingStateLabel(e) || t('sync.state_expired'));
    const target = e.target_path || e.path || e.name || '';
    const targetHtml = target ? ' ' + escapeText(String(target)) : '';
    const when = escapeText(activityTime(e.created_at));
    return `<div class="activity-item" data-expired-parking="true"><div class="activity-body"><div class="activity-text">${label}${targetHtml}</div><div class="activity-meta">${when}</div></div></div>`;
}

// 24.6-02 pure helper: pending-membership notice reusing `activityAlertHtml`
// + `escapeText`; no new container, modal or panel. `summary` carries did +
// count + optional link target.
export function membershipNoticeHtml(summary) {
    const s = summary || {};
    const count = Number(s.count ?? s.pending_count) || 0;
    if (count <= 0) return '';
    const label = count === 1 ? t('sync.pending_changes_one') : t('sync.pending_changes_many', { count });
    // 24.7-01: nombre de contacto resuelto si el backend lo provee; solo DID ->
    // 'Contacto desconocido'; nunca el DID crudo como texto visible.
    const nombre = typeof s.nombre === 'string' ? s.nombre.trim() : '';
    const did = typeof s.did === 'string' ? s.did : '';
    const who = nombre ? ` ${escapeText(t('sync.for_contact_name', { name: nombre }))}` : did ? ` ${escapeText(t('sync.for_unknown_contact'))}` : '';
    return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(label)}${who}</div></div></div>`;
}

/** Texto del pie del panel: recuento de lo que realmente se está mostrando. */
export function alertsPageInfoLabel(visible, total) {
    const v = Number(visible) || 0;
    const totalN = Number(total) || 0;
    return v === totalN
        ? t('sync.alerts_recent_count', { count: v })
        : t('sync.alerts_recent_of', { visible: v, total: totalN });
}

/** 24.7-02: notificación de miembro añadido para el propietario.
 *  Texto en español: "Nombre se ha unido a tu proyecto". El nombre se escapa
 *  antes de inyectarse (XSS). Devuelve '' sin nombre. */
export function memberAddedHtml(memberName) {
    const nombre = typeof memberName === 'string' ? memberName.trim() : '';
    if (!nombre) return '';
    return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(t('sync.member_added_named_plain', { name: nombre }))}</div></div></div>`;
}

/** 24.17-05 (bug 3): los vídeos del dominio (decenas de GB) no se previsualizan en la app.
 *  Se reconocen por extensión y, cuando el tamaño viene en el manifiesto, por
 *  superar el umbral de archivo grande. Tamaño desconocido cuenta como grande:
 *  en este producto un vídeo nunca es un archivo pequeño.
 */
const VIDEO_EXTENSIONS = new Set([
    'mp4', 'mov', 'mkv', 'avi', 'mxf', 'wmv', 'flv', 'webm', 'm4v',
    'ts', 'mts', 'm2ts', '3gp', 'ogv', 'mpg', 'mpeg',
]);
const LARGE_FILE_BYTES = 512 * 1024 * 1024;

export function isLargeVideoChange(change) {
    const c = change || {};
    const path = String(c.path || c.target_path || '');
    const dot = path.lastIndexOf('.');
    if (dot < 0 || dot === path.length - 1) return false;
    if (!VIDEO_EXTENSIONS.has(path.slice(dot + 1).toLowerCase())) return false;
    const size = Number(c.size);
    return !Number.isFinite(size) || size <= 0 || size >= LARGE_FILE_BYTES;
}

/** Indicación honesta para vídeo: se dice qué pasará si se acepta y se invita a
 *  abrir el archivo con la app del sistema para decidir. No promete inclusión
 *  automática ni afirma una vista previa que no existe (INV-12).
 */
export function videoInclusionNoteHtml(change) {
    if (!isLargeVideoChange(change)) return '';
    return '<p class="scd-note" data-video-inclusion="true">'
        + escapeText(t('sync.large_video_note'))
        + '</p>';
}

/**
 * 25.4-01 (D-05 / INV-18): estados tranquilos delegados al helper canónico.
 * Se elimina el markup ad hoc `<div class="empty-state">` de este módulo;
 * la firma se conserva porque `ui-misc-actions.js` importa esta función.
 * INV-12/13: nunca un panel roto ni un botón de reintento muerto.
 */
export function alertsEmptyHtml(scoped, firstPage) {
    if (scoped) {
        return renderEmptyState({
            message: t('sync.no_contact_activity'),
            hint: t('sync.contact_activity_hint'),
        });
    }
    if (!firstPage) {
        return renderEmptyState({ message: t('sync.no_more_alerts') });
    }
    return renderEmptyState({
        message: t('sync.no_alerts'),
        hint: t('sync.alerts_hint'),
    });
}
