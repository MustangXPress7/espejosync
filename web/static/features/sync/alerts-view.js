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
import { getParkingStateLabel } from './parking-view.js';

/** Etiqueta legible de una acción del log de actividad. */
export function activityActionLabel(action) {
    const labels = {
        upload: 'subió archivos en',
        delete: 'eliminó',
        mkdir: 'creó carpeta en',
        move: 'movió',
        download: 'descargó de',
        sync_push_started: 'empezó a enviar cambios en',
        sync_push_received: 'recibió cambios en',
        sync_push_failed: 'no pudo enviar cambios en',
        sync_pull_started: 'empezó a actualizar',
        sync_pull_received: 'sirvió cambios de',
        sync_pull_failed: 'no pudo actualizar',
        sync_push_skipped: 'omitió un cambio excluido en',
        auto_sync_applied: 'aplicó automáticamente (auto-sync) en',
        changes_published: 'publicó nuevos cambios en',
        sync_completed: 'completó la sincronización de',
        exclusion_created: 'rechazó definitivamente en',
        exclusion_reverted: 'reintegró en',
        permanent_refusal: 'rechazó definitivamente en revisión',
        accepted: 'aceptó un cambio en',
        rejected: 'rechazó un cambio en',
        // 24.6-02 membership resolution trace
        membership_included: 'incluyó a un miembro en',
        membership_excluded: 'no incluyó a un miembro en',
    };
    return labels[action] || String(action || 'actividad');
}

/** Nombre visible del actor: el backend ya resuelve display_name. */
export function activityActorName(activity) {
    const a = activity || {};
    return String(a.display_name || a.username || 'alguien');
}

function activityTime(iso) {
    const t = new Date(iso);
    if (Number.isNaN(t.getTime())) return '—';
    return t.toLocaleTimeString('es-ES');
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
    return `<div class="${cls}" data-activity-id="${escapeAttr(String(a.id || 0))}">`
        + `<div class="activity-body"><div class="activity-text">${actor} ${action}${path}</div>`
        + `<div class="activity-meta">${when}</div></div></div>`;
}

/**
 * 261215-u5o (PRODUCT deferred-delivery #4): one expired parked row as an
 * alert row. Canonical parking state label only (single state renderer),
 * escaped target when present, no buttons and no decision actions: expiry
 * is a retention outcome, not a decision the authority can still take.
 */
export function expiredParkingAlertHtml(entry) {
    const e = entry || {};
    const label = escapeText(getParkingStateLabel(e) || 'Retirado por la política de retención sin decisión');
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
    const label = count === 1 ? `${count} cambio pendiente` : `${count} cambios pendientes`;
    // 24.7-01: nombre de contacto resuelto si el backend lo provee; solo DID ->
    // 'Contacto desconocido'; nunca el DID crudo como texto visible.
    const nombre = typeof s.nombre === 'string' ? s.nombre.trim() : '';
    const did = typeof s.did === 'string' ? s.did : '';
    const who = nombre ? ` para ${escapeText(nombre)}` : did ? ' para Contacto desconocido' : '';
    return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(label)}${who}</div></div></div>`;
}

/** 24.7-02: notificación de miembro añadido para el propietario.
 * Texto en español: "Nombre se ha unido a tu proyecto". El nombre se escapa
 * antes de inyectarse (XSS). Devuelve '' sin nombre. */
export function memberAddedHtml(memberName) {
    const nombre = typeof memberName === 'string' ? memberName.trim() : '';
    if (!nombre) return '';
    return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(nombre)} se ha unido a tu proyecto</div></div></div>`;
}

/** Texto del pie del panel: recuento de lo que realmente se está mostrando. */
export function alertsPageInfoLabel(visible, total) {
    const v = Number(visible) || 0;
    const t = Number(total) || 0;
    return v === t
        ? `${v} alerta(s) reciente(s)`
        : `${v} de ${t} alerta(s) reciente(s)`;
}

/**
 * D-06: los vídeos del dominio (decenas de GB) no se previsualizan en la app.
 * Se reconocen por extensión y, cuando el tamaño viene en el manifiesto, por
 * superar el umbral de archivo grande. Tamaño desconocido cuenta como grande:
 * en este producto un vídeo nunca es un archivo pequeño.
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

/**
 * Indicación honesta para vídeo: se dice qué pasará si se acepta y se invita a
 * abrir el archivo con la app del sistema para decidir. No promete inclusión
 * automática ni afirma una vista previa que no existe (INV-12).
 */
export function videoInclusionNoteHtml(change) {
    if (!isLargeVideoChange(change)) return '';
    return '<p class="scd-note" data-video-inclusion="true">'
        + 'Vídeo grande: sin vista previa en la app. Si lo aceptas, el cambio se incluirá en el proyecto; '
        + 'ábrelo con la aplicación del sistema para decidir.'
        + '</p>';
}

/** Estados tranquilos, en español llano (INV-12/13: nunca un panel roto). */
export function alertsEmptyHtml(scoped, firstPage) {
    if (scoped) {
        return '<div class="empty-state"><span>Sin actividad de este contacto</span>'
            + '<span class="text-secondary text-xs">La actividad aparecerá aquí cuando comparta o sincronice cambios.</span></div>';
    }
    if (!firstPage) {
        return '<div class="empty-state"><span>No hay más alertas</span></div>';
    }
    return '<div class="empty-state"><span>No hay alertas</span>'
        + '<span class="text-secondary text-xs">Cuando haya actividad en tus proyectos, aparecerán aquí.</span></div>';
}
