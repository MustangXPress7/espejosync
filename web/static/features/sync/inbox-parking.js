// D-24.9-01/08 (tracer, wave 1): the cohesive inbox/parking block moved out of
// app.js. Pure helpers stay pure; DOM/fetch-aware functions take an explicit
// dependency bag at call time so this module never imports app.js (no cycle).
// esbuild inlines it into app.js's bundle, so window.* / data-action contracts
// are unchanged. No new endpoint, queue, renderer, poller or event system.
//
// 24.14-05 (D-24.14-06): the scoped chain (renderPendingInboxEntries,
// renderParkingEntry, fetchPendingShipmentSource, loadPendingShipments,
// refreshPendingState, refreshInboxBadge) lost its bag and imports its owners
// directly. loadPendingInboxPanel/startInboxPolling/openPendingPanel and the
// pending-shares renderers keep their bag until P6.

// Shared helpers are re-exported so the single store / pending-invites source
// of truth is reused instead of duplicated (D-24.9-13, INV-18).
import { bindDialogClose } from '../ui/app-modals.js';
import { serverMode as serverModeState, lastContactsCache } from '../shell/app-state.js';
import { acceptShareDirect, showAcceptShareModal, rejectShareDirect, rejectShare } from './sync-actions.js';
import { pendingShareCardHtml, bindShareCardActions } from '../network/share-card.js';
import { partitionPendingShares } from './pending-invites.js';
import { apiRaw } from '../../core/api.js';
import { escapeHtml } from '../../lib/escape.js';
import { shortContactDID } from '../../ui/render-helpers.js';
import {
    getParkingStateLabel,
    getParkingSourceLabel,
    getParkingSourceBadge,
    renderCancelButton,
    isCancellableParkingEntry,
} from './parking-view.js';
import { cancelParkingEntry } from './transfer-actions.js';
import { loadDashboard } from '../projects/projects-dashboard.js';
import { showToast } from '../../ui/toast.js';
import { t, getLocale } from '../../lib/i18n.js';

export { pendingShareCardHtml, bindShareCardActions, partitionPendingShares };

// Module-local guards: exactly one poller per session, as before the move.
let inboxPanelLoading = false;
let inboxPollingStarted = false;
let parkingPollingStarted = false;

// --- Global inbox panel (server mode) ----------------------------------------

export function inboxEntryValue(entry, names) {
    if (!entry) return undefined;
    for (let i = 0; i < names.length; i++) {
        const value = entry[names[i]];
        if (value !== undefined && value !== null) return value;
    }
    return undefined;
}

export function formatInboxTimestamp(value) {
    if (!value) return '---';
    const d = new Date(value);
    if (Number.isNaN(d.getTime())) return String(value);
    return d.toLocaleString(getLocale());
}

export function renderPendingInboxEntries(entries, targetId = 'pending-inbox-list') {
    const listEl = document.getElementById(targetId);
    if (!listEl) return;
    if (!Array.isArray(entries) || entries.length === 0) {
        listEl.innerHTML = `<div class="text-muted text-xs" style="padding:var(--space-2) 0;">${escapeHtml(t('sync.no_pending_requests'))}</div>`;
        return;
    }
    const rows = entries.map(entry => {
        // El backend serializa InboxEntry sin tags JSON: ID/ProjectID/Kind/...
        // (se aceptan también variantes snake_case por si el contrato cambia).
        const id = inboxEntryValue(entry, ['ID', 'id']);
        const projectId = inboxEntryValue(entry, ['ProjectID', 'project_id']);
        const kind = inboxEntryValue(entry, ['Kind', 'kind']);
        const status = inboxEntryValue(entry, ['Status', 'status']);
        const attempts = inboxEntryValue(entry, ['Attempts', 'attempts']);
        const createdAt = formatInboxTimestamp(inboxEntryValue(entry, ['CreatedAt', 'created_at']));
        return `<tr>
            <td>${escapeHtml(String(id !== undefined ? id : '---'))}</td>
            <td>${escapeHtml(String(projectId !== undefined ? projectId : '---'))}</td>
            <td>${escapeHtml(String(kind !== undefined ? kind : '---'))}</td>
            <td>${escapeHtml(String(status !== undefined ? status : 'queued'))}</td>
            <td>${escapeHtml(String(attempts !== undefined ? attempts : 0))}</td>
            <td>${escapeHtml(createdAt)}</td>
        </tr>`;
    }).join('');
    listEl.innerHTML = `<div class="table-wrap"><table class="table">
        <thead><tr><th>ID</th><th>${escapeHtml(t('common.project'))}</th><th>${escapeHtml(t('common.type'))}</th><th>${escapeHtml(t('common.state'))}</th><th>${escapeHtml(t('common.attempts'))}</th><th>${escapeHtml(t('common.created'))}</th></tr></thead>
        <tbody>${rows}</tbody>
    </table></div>`;
}

export async function loadPendingInboxPanel() {
    if (inboxPanelLoading) return;
    inboxPanelLoading = true;
    const listEl = document.getElementById('pending-inbox-list');
    try {
        const resp = await apiRaw('/api/sync/inbox?all=1');
        if (!resp || !resp.ok) throw new Error('HTTP ' + (resp ? resp.status : 'sin respuesta'));
        const entries = await resp.json().catch(() => null);
        renderPendingInboxEntries(entries, 'pending-inbox-list');
    } catch (e) {
        console.warn('[loadPendingInboxPanel]', e);
        if (listEl) {
            listEl.innerHTML = `<div class="text-muted text-xs" style="padding:var(--space-2) 0;">${escapeHtml(t('sync.pending_requests_load_error'))}</div>`;
        }
    } finally {
        inboxPanelLoading = false;
        // El badge va con el panel: mismo fetch del inbox, misma frescura.
        refreshInboxBadge().catch(() => {});
    }
}

export function startInboxPolling() {
    if (inboxPollingStarted) return;
    inboxPollingStarted = true;
    try {
        setInterval(() => {
            loadPendingInboxPanel().catch(() => {});
            refreshInboxBadge().catch(() => {});
        }, 30000);
    } catch (e) {
        inboxPollingStarted = false;
        console.warn('[startInboxPolling]', e);
    }
}

// --- Parking / Pendientes ----------------------------------------------------

export function formatParkingTime(value) {
    if (!value) return '';
    const d = new Date(value);
    if (Number.isNaN(d.getTime())) return value;
    return d.toLocaleString(getLocale(), { dateStyle: 'short', timeStyle: 'short' });
}

// 23.18: las clases diferidas firmadas por la autoridad pasan por el mismo
// renderizador de la cola `parking`. Solo se normaliza la etiqueta: no hay
// segundo renderizador, diálogo, botón de decisión ni estado nuevo (INV-18).
export const DEFERRED_PARKING_KIND_LABELS = Object.freeze({
    project_invite: 'project_invite',
    contact_request: 'contact_request',
    hosted_copy_revoked: 'hosted_copy_revoked',
    member_added: 'member_added',
});

export function normalizeParkingKind(kind) {
    if (!kind) return 'cambio';
    const labelKey = {project_invite:'sync.kind_project_invite',contact_request:'sync.kind_contact_request',hosted_copy_revoked:'sync.kind_hosted_copy_revoked',member_added:'sync.kind_member_added'}[String(kind)];
    const label = labelKey ? t(labelKey) : null;
    return label || String(kind);
}

export function renderParkingEntry(e, options = {}) {
    const project = e.project_name || t('projects.remote_project_fallback', { id: e.project_id });
    const sourceLabel = getParkingSourceLabel(e);
    const sourceBadge = getParkingSourceBadge(e);
    const kind = normalizeParkingKind(e.kind);
    const path = e.path ? ' · ' + escapeHtml(e.path) : '';
    const origin = e.origin ? ' · ' + escapeHtml(e.origin) : '';
    const attempts = e.attempts ? ' · ' + e.attempts + ' intento(s)' : '';
    // E19: el destino ya viene en /api/parking (dest_did / recipient). Solo se
    // acorta para mostrarlo; no se inventa ningún destinatario ni ruta nueva.
    const dest = e.dest_did || e.recipient || '';
    const destText = dest ? ' · ' + escapeHtml(t('sync.for_recipient', { name: shortContactDID(String(dest)) })) : '';
    // 23.14-05/11: las filas cancelables (fuente de envío + parked/delivered)
    // muestran el botón Cancelar; el resto sigue siendo de solo lectura.
    // The custodian panel passes allowCancel:false: it is a read-only view,
    // so no action control is ever rendered for the custodian (INV-01/02).
    const cancel = options.allowCancel !== false
        && isCancellableParkingEntry(e.source, e.state, e.direction)
        ? renderCancelButton(e)
        : '';
    // Panel de parking: filas en tránsito (parked/delivered). Las filas no
    // cancelables no traen botones de decisión (review/reject/accept).
    return `<div class="parking-row">
        <div class="parking-row-main">
            <div class="parking-row-title">${escapeHtml(project)} · ${escapeHtml(kind)}${path}</div>
            <div class="parking-row-meta">${escapeHtml(sourceLabel)}${origin}${destText}${attempts} · ${escapeHtml(formatParkingTime(e.created_at))}</div>
        </div>
        <div class="parking-side">
            <span class="badge ${sourceBadge}">${escapeHtml(getParkingStateLabel(e))}</span>
            ${cancel}
        </div>
    </div>`;
}

// E19: resumen simbólico dentro de la ventana Pendientes ya existente. Cuenta
// las filas ya fusionadas de los dos buzones existentes; ni endpoint ni modal
// nuevos, y ningún estado inventado.
export function setPendingShipmentsSummary(entries) {
    const panel = document.getElementById('pending-panel-modal');
    if (!panel) return;
    const toolbarText = panel.querySelector('.alerts-panel-toolbar p');
    if (!toolbarText) return;
    let summary = document.getElementById('pending-shipments-summary');
    if (!summary) {
        summary = document.createElement('span');
        summary.id = 'pending-shipments-summary';
        summary.className = 'text-secondary text-xs';
        toolbarText.appendChild(summary);
    }
    const rows = Array.isArray(entries) ? entries : [];
    // Inbox rows serialize the project id as ProjectID; parking uses project_id.
    // Both must collapse to the same project so the count stays honest.
    const projects = new Set(rows.map(e => {
        if (!e) return null;
        const projectId = e.project_id !== undefined ? e.project_id : e.ProjectID;
        return e.project_name || e.ProjectName || (projectId !== undefined ? t('projects.remote_project_fallback', { id: projectId }) : null);
    }).filter(Boolean));
    summary.textContent = rows.length
        ? ` · ${t('sync.pending_shipments_summary', { count: rows.length, projects: projects.size })}`
        : '';
}

// E19 (owner decision): in server/custodian mode the Pendientes window reads
// every existing parking source, not only the narrow queued-inbox one. Both
// endpoints below already exist and are read-only: no new endpoint, dialog or
// decision button is introduced (INV-18).
export async function fetchPendingShipmentSource(url) {
    const resp = await apiRaw(url);
    if (!resp || !resp.ok) throw new Error('HTTP ' + (resp ? resp.status : 'sin respuesta'));
    const data = await resp.json().catch(() => ({}));
    return Array.isArray(data) ? data : (Array.isArray(data && data.entries) ? data.entries : []);
}

// The inbox endpoint serializes db.InboxEntry with Go field names
// (ID/ProjectID/Status/...). Fold it into the canonical /api/parking row shape
// so the single renderer and the single summary builder work on one vocabulary.
// "inbox:<id>" and "pending_inbox" are the names the parking projection
// already uses; no new source or state label is invented.
export function normalizeInboxShipment(entry) {
    if (!entry || typeof entry !== 'object') return null;
    const id = inboxEntryValue(entry, ['ID', 'id', 'raw_id']);
    const projectId = inboxEntryValue(entry, ['ProjectID', 'project_id']);
    return {
        id: id !== undefined && id !== null ? 'inbox:' + id : undefined,
        raw_id: id,
        source: 'pending_inbox',
        direction: 'to_authority',
        state: inboxEntryValue(entry, ['Status', 'status', 'state']),
        project_id: projectId,
        kind: inboxEntryValue(entry, ['Kind', 'kind']),
        attempts: inboxEntryValue(entry, ['Attempts', 'attempts']),
        created_at: inboxEntryValue(entry, ['CreatedAt', 'created_at']),
        dest_did: inboxEntryValue(entry, ['DestDID', 'dest_did']),
        origin: inboxEntryValue(entry, ['Actor', 'MemberDID', 'OriginDID', 'origin']),
    };
}

// Stable identity of one parking row: source + id. raw_id is only a fallback
// for rows lacking a namespaced display id.
export function pendingShipmentKey(entry) {
    if (!entry || typeof entry !== 'object') return null;
    const source = entry.source !== undefined && entry.source !== null ? String(entry.source) : '';
    const id = entry.id !== undefined && entry.id !== null ? String(entry.id)
        : (entry.raw_id !== undefined && entry.raw_id !== null ? String(entry.raw_id) : '');
    return source || id ? source + '\u0000' + id : null;
}

export function dedupePendingShipments(entries) {
    const seen = new Set();
    const merged = [];
    for (const entry of entries) {
        const key = pendingShipmentKey(entry);
        if (key !== null && seen.has(key)) continue;
        if (key !== null) seen.add(key);
        merged.push(entry);
    }
    return merged;
}

export async function loadPendingShipments() {
    const list = document.getElementById('pending-shipments-list');
    if (!list) return;
    const serverMode = document.body.dataset.serverMode === 'on';
    try {
        let entries;
        if (serverMode) {
            // Each source settles independently: one failure must never blank
            // the other. A non-2xx only warns on the console, never shows a
            // success toast (INV-12).
            const [inbox, parking] = await Promise.allSettled([
                fetchPendingShipmentSource('/api/sync/inbox?all=1'),
                fetchPendingShipmentSource('/api/parking?view=pending'),
            ]);
            if (inbox.status === 'rejected') console.warn('[loadPendingShipments] inbox', inbox.reason);
            if (parking.status === 'rejected') console.warn('[loadPendingShipments] parking', parking.reason);
            if (inbox.status === 'rejected' && parking.status === 'rejected') {
                throw new Error('both pending sources failed');
            }
            const merged = [];
            if (inbox.status === 'fulfilled') {
                for (const row of inbox.value) {
                    const normalized = normalizeInboxShipment(row);
                    if (normalized) merged.push(normalized);
                }
            }
            if (parking.status === 'fulfilled') merged.push(...parking.value);
            entries = dedupePendingShipments(merged);
        } else {
            // Client mode keeps the existing single parking read unchanged.
            entries = await fetchPendingShipmentSource('/api/parking?view=pending');
        }
        const badge = document.getElementById('parking-badge');
        if (badge) {
            badge.textContent = String(entries.length);
            badge.classList.toggle('hidden', entries.length === 0);
        }
        setPendingShipmentsSummary(entries);
        if (!entries.length) {
            list.innerHTML = `<div class="empty-state"><span>${escapeHtml(t('sync.no_pending_shipments'))}</span></div>`;
            return;
        }
        // One renderer for both modes; the custodian view stays read-only.
        list.innerHTML = serverMode
            ? entries.map(e => renderParkingEntry(e, { allowCancel: false })).join('')
            : entries.map(e => renderParkingEntry(e, {})).join('');
        if (!serverMode) {
            // 23.14-05: cablear botones Cancelar de las filas recién renderizadas.
            list.querySelectorAll('.parking-cancel-btn').forEach(btn => {
                btn.addEventListener('click', () => {
                    cancelParkingEntry(btn.dataset.id, btn.dataset.source);
                });
            });
        }
    } catch (e) {
        console.warn('[loadPendingShipments]', e);
        setPendingShipmentsSummary([]);
        list.innerHTML = `<div class="empty-state"><span>${escapeHtml(t('sync.pending_shipments_load_error'))}</span><button class="btn btn-secondary btn-sm" data-action="act_128">${escapeHtml(t('common.retry'))}</button></div>`;
    }
}

// 24.14-07: parking cleanup binding, moved verbatim from app.js boot. The
// server can clear already-delivered rows from the Pendientes panel; rows
// still `parked` are never touched. dataset.bound guard preserved.
export function bindParkingCleanup() {
    const parkingCleanup = document.getElementById('parking-cleanup-btn');
    if (parkingCleanup && !parkingCleanup.dataset.bound) {
        parkingCleanup.dataset.bound = '1';
        parkingCleanup.addEventListener('click', async () => {
            try {
                const resp = await apiRaw('/api/parking/ack-fulfilled', { method: 'POST', body: '{}' });
                if (resp.ok) {
                    const data = await resp.json().catch(() => ({}));
                    showToast(t('sync.cleaned_delivered_entries', { count: data.acked || 0 }), 'success');
                } else {
                    showToast(t('sync.clean_delivered_entries_error'), 'error');
                }
            } catch (e) {
                showToast(t('sync.clean_delivered_entries_error'), 'error');
            }
            await loadPendingShipments();
        });
    }
}

// Alias histórico: las decisiones de parking, push y pull recargan la cola con
// este nombre. Ahora la cola vive en la ventana Pendientes.
export async function loadParkingInTransitPanel() {
    return loadPendingShipments();
}

// EXTRA2: nada de esperar al poll de 30s/10s. Tras un envío confirmado se
// refrescan de una vez el badge/panel de Pendientes y la tarjeta del proyecto
// (chip `has-changes`), que es el toggle que el usuario veía quedarse.
export async function refreshPendingState() {
    try { await loadPendingShipments(); } catch (e) { /* best effort */ }
    // Always repaint the dashboard card: a send can confirm while a different
    // tab is active, and the stale chip must not wait for the next poll.
    try { await loadDashboard(); } catch (e) { /* best effort */ }
}

export function startParkingInTransitPolling() {
    if (parkingPollingStarted) return;
    parkingPollingStarted = true;
    try {
        setInterval(() => { loadPendingShipments().catch(() => {}); }, 30000);
    } catch (e) {
        parkingPollingStarted = false;
        console.warn('[startParkingInTransitPolling]', e);
    }
}

// Abre la ventana flotante de envíos pendientes (mismo patrón que Alertas).
// Las filas no llevan botón de "marcar como visto": se van solas cuando el
// backend deja de devolverlas (entrega confirmada o caducidad).
export function openPendingPanel() {
    const panel = document.getElementById('pending-panel-modal');
    if (!panel) return;
    panel.dataset.triggerId = 'btn-pendientes';
    panel.classList.remove('hidden');
    bindDialogClose('pending-panel-modal', handlePendingPanelClose);
    if (!panel.open) panel.showModal();
    loadPendingShipments();
    startParkingInTransitPolling();
    const closeBtn = panel.querySelector('button[data-action="act_127"]');
    if (closeBtn) closeBtn.focus();
}

export function closePendingPanel() {
    const panel = document.getElementById('pending-panel-modal');
    if (panel && panel.open) panel.close();
}

export function handlePendingPanelClose() {
    const panel = document.getElementById('pending-panel-modal');
    if (!panel) return;
    panel.classList.add('hidden');
    const triggerId = panel.dataset.triggerId;
    if (triggerId) {
        const trigger = document.getElementById(triggerId);
        if (trigger) trigger.focus();
    }
}

// Compatibilidad: el botón usaba openParkingPanel() antes de 23.14-09.
export function openParkingPanel() {
    openPendingPanel();
}

// --- Pending shares in Conexiones / Proyectos --------------------------------

// Last /api/contacts payload, for share→contact matching. Refreshed by
// loadContacts on every paint (injected from app.js at call time).

// 22.10-03 (F-14, ASSUMPTION-P03-F14): share→contact correlation is
// (from_name, project_name) only. from_url is transport-fragile and must
// NEVER be a match key. Contacts carry the sender's display name because
// both accept paths store the share from_name as the contact display_name.
export function matchShareToContact(share, contacts) {
    const norm = v => (v || '').trim().toLowerCase();
    const sender = norm(share && share.from_name);
    if (!sender) return null;
    return (contacts || []).find(c => norm(c.display_name) === sender) || null;
}

// 22.10-03 (F-13/F-14, D-09/D-10/D-12) + F-UAT-02 amendment (owner UAT
// 2026-10-13): reactive render-from-store into the Conexiones DASHBOARD
// column (dash-peers) — NOT contacts-list. The owner wants invitations in
// Conexiones; the Configuración>Contactos tab stays contacts-only
// (list + delete). Also supports server mode dashboard.
// Runs on every store publication AND after the column
// repaints (loadDashboard calls it after bindConnectionsCards, since
// painting cards wipes injected nodes). Previously injected nodes are
// removed first, so re-render is idempotent with no hash.
export function renderPendingSharesInConexiones(pending) {
    // Conexiones hosts the contact handshake only (B2). Project admission is a
    // connection plus the authority's grant, never a second project invite.
    // Outgoing rows are this node's own waiting state and are not actionable.
    const pend = partitionPendingShares(pending).contactRequests;
    const serverMode = serverModeState;
        // Try normal dashboard column first
    const colEl = document.getElementById('dash-peers');
    if (colEl && !colEl.closest('#dashboard-server-mode')?.classList.contains('hidden') && serverMode) {
        // In server mode, normal columns might be hidden; also try server dashboard
    }

    // Remove from both possible locations
    document.querySelectorAll('.contact-pending-share, .conexiones-pending-entry').forEach(el => el.remove());

    if (pend.length === 0) return;

    // Try to insert into visible location
    if (serverMode) {
        // In server mode, insert into server dashboard connections column
        // D-04: mix as normal member-row entries, not as a titled block at top
        const srvContacts = document.getElementById('servidor-contacts');
        if (srvContacts) {
            pend.forEach(s => {
                const c = matchShareToContact(s, lastContactsCache);
                const row = document.createElement('div');
                row.className = 'dash-card connection-card contact-pending-share';
                row.dataset.shareId = s.id || 0;
                row.innerHTML = pendingShareCardHtml(s, !c);
                srvContacts.appendChild(row);
            });
            // Bind actions after all rows are added
            bindShareCardActions(srvContacts,
                (id, projectName, fromName) => {
                    if (projectName === 'Contacto') {
                        acceptShareDirect(id, '');
                    } else {
                        showAcceptShareModal(id, projectName, fromName);
                    }
                },
                (id) => rejectShareDirect(id));
            return;
        }
        const srvDash = document.getElementById('dashboard-server-mode');
        if (srvDash && !srvDash.classList.contains('hidden')) {
            const srvContacts2 = document.getElementById('servidor-contacts');
            if (srvContacts2) {
                pend.forEach(s => {
                    const c = matchShareToContact(s, lastContactsCache);
                    const row = document.createElement('div');
                    row.className = 'dash-card connection-card contact-pending-share';
                    row.dataset.shareId = s.id || 0;
                    row.innerHTML = pendingShareCardHtml(s, !c);
                    srvContacts2.appendChild(row);
                });
                bindShareCardActions(srvContacts2,
                    (id, projectName, fromName) => {
                        if (projectName === 'Contacto') {
                            acceptShareDirect(id, '');
                        } else {
                            showAcceptShareModal(id, projectName, fromName);
                        }
                    },
                    (id) => rejectShareDirect(id));
                return;
            }
        }
    }

    if (colEl) {
        // Normal dashboard: mix as connection-card-shaped rows (D-04)
        pend.forEach(s => {
            const c = matchShareToContact(s, lastContactsCache);
            const card = document.createElement('div');
            card.className = 'dash-card connection-card contact-pending-share';
            card.dataset.shareId = s.id || 0;
            // pendingShareCardHtml already branches on contact requests
            // (project_id=0 / "Contacto") and omits the "Carpeta remota: /"
            // line, so every surface renders the same card contract.
            card.innerHTML = pendingShareCardHtml(s, !c);
            colEl.appendChild(card);
        });
        bindShareCardActions(colEl,
            (id, projectName, fromName) => {
                if (projectName === 'Contacto') {
                    acceptShareDirect(id, '');
                } else {
                    showAcceptShareModal(id, projectName, fromName);
                }
            },
            (id) => rejectShare(id));
        return;
    }

    // Fallback: try server contacts area
    const srvContacts3 = document.getElementById('servidor-contacts');
    if (srvContacts3) {
        pend.forEach(s => {
            const c = matchShareToContact(s, lastContactsCache);
            const row = document.createElement('div');
            row.className = 'dash-card connection-card contact-pending-share';
            row.dataset.shareId = s.id || 0;
            row.innerHTML = pendingShareCardHtml(s, !c);
            srvContacts3.appendChild(row);
        });
        bindShareCardActions(srvContacts3,
            (id, projectName, fromName) => {
                if (projectName === 'Contacto') {
                    acceptShareDirect(id, '');
                } else {
                    showAcceptShareModal(id, projectName, fromName);
                }
            },
            (id) => rejectShareDirect(id));
    }
}

// La grant de proyecto de la autoridad (INV-10) LLEGA como incoming_shares
// con project_id>0. El commit 23.17.1-04 retiró por error este renderer junto
// con el panel legacy /api/invites/*: el share se almacenaba pero el
// colaborador no tenía ningún sitio donde verlo y aceptarlo. Se restaura SOLO
// este renderer (sin panel legacy, sin «Recibir proyecto por token»): usa el
// mismo store y los mismos handlers que ya existen.
export function renderPendingProjectShares(pending) {
    document.querySelectorAll('.pending-project-share').forEach(el => el.remove());
    const incoming = partitionPendingShares(pending).incomingProjects;
    if (incoming.length === 0) return;
    const serverMode = serverModeState;
    
    const targetId = serverMode ? 'servidor-projects' : 'dash-projects';
    const colEl = document.getElementById(targetId) || document.getElementById(serverMode ? 'dash-projects' : 'servidor-projects');
    if (!colEl) return;

    const heading = document.createElement('div');
    heading.className = 'dash-column-group-title pending-project-share';
    heading.textContent = t('sync.project_invitations');
    colEl.prepend(heading);

    let anchor = heading;
    incoming.forEach(s => {
        const card = document.createElement('div');
        card.className = 'dash-card connection-card pending-project-share';
        card.dataset.shareId = s.id || 0;
        card.innerHTML = pendingShareCardHtml(s, false);
        anchor.after(card);
        anchor = card;
    });

    bindShareCardActions(colEl,
        (id, projectName, fromName) => showAcceptShareModal(id, projectName, fromName),
        (id) => (serverMode ? rejectShareDirect(id) : rejectShare(id)));
}

// Single home of the inbox badge: this module is the only owner of the count
// fetch and the #inbox-pending-badge paint (moved verbatim from app.js).
export async function refreshInboxBadge() {
    try {
        const resp = await apiRaw('/api/sync/inbox?count=1');
        if (resp && resp.ok) {
            const data = await resp.json();
            const badge = document.getElementById('inbox-pending-badge');
            if (badge) {
                const n = (data && typeof data.count === 'number') ? data.count : 0;
                badge.textContent = n > 0 ? ('Inbox ' + n) : '';
                badge.classList.toggle('hidden', n === 0);
            }
        }
    } catch (e) { /* best effort */ }
}
