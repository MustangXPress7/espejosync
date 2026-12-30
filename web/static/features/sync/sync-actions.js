// 24.14-06 (D-24.14-06, etapa 1a): sync/conflicto/relocate/shares viven
// aqui con registro propio (delegateActions). Los cuerpos se mueven verbatim
// desde app.js: mismos endpoints/payloads, mismos textos de toast tras ack.
import { delegateActions } from '../../core/actions.js';
import { apiRaw } from '../../core/api.js';
import { showToast } from '../../ui/toast.js';
import { escapeHtml } from '../../lib/escape.js';
import { trapFocus, releaseFocusTrap, closeModal } from '../../ui/modal-dropdown.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { renderEmptyState } from '../../ui/render-helpers.js';
import { currentProject, serverMode as serverModeState } from '../shell/app-state.js';
import { tabStates } from '../ui/app-tabs.js';
import { loadDashboard, loadRemoteProjects, loadMembersSidebar, isOwnedByMe, markBrowsePath, refreshBrowseSuggestions,browsePickerState, updateActivityBadge } from '../projects/projects-dashboard.js';
import { loadContacts } from '../users/users-contacts.js';
import { humanSize, trackBackgroundSync, transferStore, renderTransferPanelState } from './transfer-panel-actions.js';
import { pendingSharesStore } from './shares-store.js';
import { outgoingStatusChanges } from './pending-invites.js';
import { refreshPendingState } from './inbox-parking.js';
import { setupServerPathPicker } from '../server/server-connections.js';
import { CLOSE_GUARD_MESSAGE, requestAppClose } from './close-guard.js';
import { RemotePurgeModal } from '../ui/app-modals.js';
import { loadServerDashboard } from '../server/server-dashboard.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';

function actionEl(ev){const t=ev&&ev.target;return t&&t.closest?t.closest('[data-action]'):null;}

export function initSyncActions(){
  delegateActions(new Map([
    ['act_73', () => acceptShare()],
    ['act_111', () => confirmRelocate()],
    ['act_134', () => changeProjectLocation()],
    ['sync-conflict-close', (ev) => { const el=actionEl(ev); const d=el&&el.closest?el.closest('[role=dialog]'):null; if(d){releaseFocusTrap(d); d.remove();} }],
  ]));
  // Transitional bridge (24.14-04): network-polling still asks for incoming
  // shares through document CustomEvent; answered here until P6 moves the poller.
  document.addEventListener('espejo:load-incoming-shares', () => { loadIncomingShares().catch(() => {}); });
}


export function showConflictModal(changeId, projectId, path, size, hash) {
    const overlay = document.createElement('div');
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-labelledby', 'conflict-modal-title');
    overlay.className = 'conflict-modal-overlay';
    overlay.innerHTML = `
        <div class="conflict-modal-box">
            <div class="conflict-modal-header">
                <h3 id="conflict-modal-title">⚠ ${t('sync.conflict_title')}</h3>
                <button class="btn btn-secondary btn-icon" data-action="sync-conflict-close" aria-label="${t('common.close')}" title="${t('common.close')}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>
            </div>
            <p class="conflict-modal-description">El archivo local <strong>${path}</strong> (${humanSize(size)}) ha sido modificado y difiere de la versión entrante.</p>
            <p class="conflict-modal-hash">Hash local ≠ Hash entrante (${hash.substring(0, 16)}...)</p>
            
            <!-- Tabs -->
            <div class="conflict-tab-bar" role="tablist" aria-label="${t('sync.conflict_resolution_aria')}">
                <button class="conflict-tab-btn active" role="tab" aria-selected="true" aria-controls="conflict-tab-resolve" id="tab-resolve" data-tab="resolve">${t("sync.conflict_resolve")}</button>
                <button class="conflict-tab-btn" role="tab" aria-selected="false" aria-controls="conflict-tab-diff" id="tab-diff" data-tab="diff">${t("sync.conflict_diff")}</button>
            </div>
            
            <!-- Resolver tab -->
            <div class="conflict-tab-content active" role="tabpanel" aria-labelledby="tab-resolve" id="conflict-tab-resolve" data-tab="resolve">
                <div class="conflict-actions">
                    <button class="btn btn-secondary btn-sm" data-testid="conflict-cancel-btn" data-action="cancel" data-change-id="${changeId}" data-project-id="${projectId}">${t("common.cancel")}</button>
                    <button class="btn btn-warning btn-sm" data-testid="conflict-keep-both-btn" data-action="keep_both" data-change-id="${changeId}" data-project-id="${projectId}">${t("sync.conflict_keep_both")}</button>
                    <button class="btn btn-primary btn-sm" data-testid="conflict-overwrite-btn" data-action="overwrite" data-change-id="${changeId}" data-project-id="${projectId}">${t("sync.conflict_overwrite")}</button>
                </div>
            </div>
            
            <!-- Diff tab -->
            <div class="conflict-tab-content" role="tabpanel" aria-labelledby="tab-diff" id="conflict-tab-diff" data-tab="diff">
                <div id="conflict-diff-${changeId}" class="conflict-diff-container">
                    <p class="conflict-diff-placeholder">${t("sync.conflict_loading_diff")}</p>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(overlay);
    trapFocus(overlay);
    
    // Tab switching
    overlay.querySelectorAll('.conflict-tab-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            overlay.querySelectorAll('.conflict-tab-btn').forEach(b => {
                b.classList.remove('active');
                b.setAttribute('aria-selected', 'false');
            });
            btn.classList.add('active');
            btn.setAttribute('aria-selected', 'true');
            
            const tab = btn.dataset.tab;
            overlay.querySelectorAll('.conflict-tab-content').forEach(c => {
                c.classList.toggle('active', c.dataset.tab === tab);
            });
            
            if (tab === 'diff') {
                loadConflictDiff(changeId, projectId);
            }
        });
    });
    
    // Close on overlay click
    overlay.addEventListener('click', (e) => {
        if (e.target === overlay) overlay.remove();
    });
}

// normalizeDiffPayload accepts either the nested shape the Go handlers actually
// return ({"change_id","path","category","diff":{"is_text","diff":...}}) or a
// flat one. The JS used to read data.is_text / data.diff at the top level while
// every handler nested them, so the Diff tab always fell through to
// "Error cargando diff: unknown". Normalizing here keeps one renderer for both
// the collaborator (incoming/diff) and owner (sync/pending-diff) endpoints.
function normalizeDiffPayload(data) {
    if (!data) return null;
    const inner = (data.diff && typeof data.diff === 'object') ? data.diff : data;
    // The metadata table names the other side "remote" in incoming/diff and
    // "incoming" in sync/pending-diff.
    const other = inner.incoming || inner.remote || null;
    return { inner, other };
}

function renderDiffInto(container, data) {
    const norm = normalizeDiffPayload(data);
    if (!norm) {
        container.innerHTML = renderEmptyState({ message: t('sync.conflict_diff_error'), hint: t('sync.conflict_diff_no_content') });
        return;
    }
    const inner = norm.inner;
    if (inner.is_text && Array.isArray(inner.diff)) {
        container.innerHTML = '<div class="diff-container">' +
            inner.diff.map(line => {
                const cls = line.type === 'delete' ? 'diff-line delete' : (line.type === 'insert' ? 'diff-line insert' : 'diff-line');
                const prefix = line.type === 'delete' ? '−' : (line.type === 'insert' ? '+' : ' ');
                return `<div class="${cls}"><span class="diff-line-prefix">${prefix}</span>${escapeHtml(line.value)}</div>`;
            }).join('') + '</div>';
        return;
    }
    const l = inner.local;
    const o = norm.other;
    if (l && o) {
        container.innerHTML = `
            <table class="diff-meta-table">
                <thead><tr><th>Propiedad</th><th>Local</th><th>Entrante</th></tr></thead>
                <tbody>
                    <tr><td>Existe</td><td>${l.exists ? 'Sí' : 'No'}</td><td>${o.exists === false ? 'No' : 'Sí'}</td></tr>
                    <tr><td>Tamaño</td><td>${l.exists ? humanSize(l.size) : 'N/A'}</td><td>${o.size != null ? humanSize(o.size) : 'N/A'}</td></tr>
                    <tr><td>Hash (SHA-256)</td><td style="font-family:monospace;font-size:var(--fs-xs);">${l.hash || 'N/A'}</td><td style="font-family:monospace;font-size:var(--fs-xs);">${o.hash || 'N/A'}</td></tr>
                    <tr><td>Acción</td><td>—</td><td>${escapeHtml(o.action || '')}</td></tr>
                </tbody>
            </table>
        `;
        return;
    }
    container.innerHTML = renderEmptyState({ message: t('sync.conflict_diff_error'), hint: t('sync.conflict_diff_unknown') });
}

async function loadConflictDiff(changeId, projectId) {
    const container = document.getElementById(`conflict-diff-${changeId}`);
    if (!container) return;

    try {
        const resp = await apiRaw(`/api/remote-projects/incoming/diff?id=${changeId}`);
        if (!resp.ok) throw new Error('Failed to load diff');
        renderDiffInto(container, await resp.json());
    } catch (e) {
        container.innerHTML = renderEmptyState({ message: t('sync.conflict_diff_error'), hint: e.message || t('sync.conflict_diff_unexpected'), action: { variant: 'outline', text: t('common.retry') } });
        // The retry target is not a global handler: bind it locally instead of
        // interpolating ids into an inline onclick (T-23.1-13).
        const retryBtn = container.querySelector('.empty-state-action button');
        if (retryBtn) retryBtn.onclick = () => loadConflictDiff(changeId, projectId);
    }
}

// loadPendingDiff feeds the owner-side modal. Same renderer as the
// collaborator side: the endpoints deliberately share the response shape.
async function loadPendingDiff(changeId, containerId) {
    const container = document.getElementById(containerId);
    if (!container) return;
    try {
        const resp = await apiRaw(`/api/sync/pending-diff?change_id=${changeId}`);
        if (!resp.ok) throw new Error(t('sync.conflict_diff_load_failed'));
        renderDiffInto(container, await resp.json());
    } catch (e) {
        container.innerHTML = renderEmptyState({ message: t('sync.conflict_diff_error'), hint: e.message || t('sync.conflict_diff_unexpected'), action: { variant: 'outline', text: t('common.retry') } });
        const retryBtn = container.querySelector('.empty-state-action button');
        if (retryBtn) retryBtn.onclick = () => loadPendingDiff(changeId, containerId);
    }
}

export async function resolveConflict(changeId, projectId, resolution, btn) {
    // La clase del overlay es `conflict-modal-overlay`; `.conflict-modal` no
    // existe y closest() devolvía null -> TypeError al leer .parentElement.
    const overlay = btn.closest('.conflict-modal-overlay');
    const originalText = btn.textContent;
    btn.textContent = 'Procesando...';
    btn.disabled = true;
    
    try {
        const resp = await apiRaw('/api/remote-projects/incoming/decide', {
            method: 'POST',
            body: JSON.stringify({ 
                id: changeId, 
                decision: 'accept',
                conflict_resolution: resolution 
            }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || t('sync.conflict_resolved'), 'success');
            releaseFocusTrap(overlay);
            overlay.remove();
            await loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(t('sync.conflict_error_prefix', { message: translateError(err.error || String(resp.status)) }), 'error');
        }
    } catch (e) { 
        showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); 
    } finally {
        btn.textContent = originalText;
        btn.disabled = false;
    }
}

// showOwnerConflictModal is the owner-side counterpart of showConflictModal.
// The collaborator modal handles changes arriving FROM the owner; this one
// handles a collaborator's push sitting in the owner's own pending list, where
// the owner can keep their local version immediately instead of applying the
// collaborator's bytes and waiting out the 24h revert window.
export function showOwnerConflictModal(changeId, projectId, path) {
    const safePath = escapeHtml(path);
    const overlay = document.createElement('div');
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-labelledby', 'owner-conflict-title');
    overlay.className = 'conflict-modal-overlay';
    overlay.innerHTML = `
        <div class="conflict-modal-box">
            <div class="conflict-modal-header">
                <h3 id="owner-conflict-title">⚠ ${t("sync.owner_conflict_title")}</h3>
                <button class="btn btn-secondary btn-icon" data-action="sync-conflict-close" aria-label="${t('common.close')}" title="${t('common.close')}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>
            </div>
            <p class="conflict-modal-description">
                Editaste <strong>${safePath}</strong> sin marcar el proyecto, y otra persona subió otra versión del mismo archivo.
                Elige qué versión conservar. <em>Mantener la mía</em> no espera la ventana de revisión.
            </p>

            <div class="conflict-tab-bar" role="tablist" aria-label="${t('sync.conflict_resolution_aria')}">
                <button class="conflict-tab-btn active" role="tab" aria-selected="true" aria-controls="owner-conflict-tab-merged" id="owner-tab-merged" data-otab="merged">${t("sync.owner_merge_manual")}</button>
                <button class="conflict-tab-btn" role="tab" aria-selected="false" aria-controls="owner-conflict-tab-diff" id="owner-tab-diff" data-otab="diff">Diff</button>
            </div>

            <div class="conflict-tab-content active" role="tabpanel" aria-labelledby="owner-tab-merged" id="owner-conflict-tab-merged" data-otab="merged">
                <label for="owner-merge-${changeId}" style="display:block;margin-bottom:var(--space-2);font-size:var(--fs-sm);color:var(--text-secondary);">
                    ${t("sync.owner_merge_label")}
                </label>
                <textarea id="owner-merge-${changeId}" rows="12" spellcheck="false"
                    class="form-control form-textarea form-control-mono"
                    aria-label="Contenido fusionado"></textarea>
                <p class="conflict-diff-placeholder" style="margin-top:var(--space-2);">
                    ${t("sync.owner_merge_hint")}
                </p>
                <div class="conflict-actions" style="margin-top:var(--space-3);">
                    <button class="btn btn-secondary btn-sm" data-action="cancel">Cancelar</button>
                    <button class="btn btn-secondary btn-sm" data-testid="owner-resolve-mine-btn" data-action="mine" data-change-id="${changeId}" data-project-id="${projectId}">${t("sync.owner_keep_mine")}</button>
                    <button class="btn btn-warning btn-sm" data-testid="owner-resolve-theirs-btn" data-action="theirs" data-change-id="${changeId}" data-project-id="${projectId}">${t("sync.owner_accept_theirs")}</button>
                    <button class="btn btn-primary btn-sm" data-testid="owner-resolve-merged-btn" data-action="merged" data-change-id="${changeId}" data-project-id="${projectId}">${t("sync.owner_save_merge")}</button>
                </div>
            </div>

            <div class="conflict-tab-content" role="tabpanel" aria-labelledby="owner-tab-diff" id="owner-conflict-tab-diff" data-otab="diff">
                <div id="owner-diff-${changeId}" class="conflict-diff-container">
                    <p class="conflict-diff-placeholder">${t("sync.conflict_loading_diff")}</p>
                </div>
            </div>
        </div>
    `;
    document.body.appendChild(overlay);
    trapFocus(overlay);

    // The merge textarea starts from the owner's local file so a merge is a real
    // starting point rather than an empty box.
    apiRaw(`/api/sync/pending-diff?change_id=${changeId}`).then(r => r.json()).then(data => {
        const ta = overlay.querySelector(`#owner-merge-${changeId}`);
        if (!ta) return;
        // Seed the editor with the owner's current bytes so a merge starts from a
        // real file rather than an empty box. Absent for metadata diffs.
        if (data && typeof data.local_content === 'string' && data.local_content) {
            ta.value = data.local_content;
        }
    }).catch(() => {});

    overlay.querySelectorAll('.conflict-tab-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            overlay.querySelectorAll('.conflict-tab-btn').forEach(b => {
                b.classList.remove('active');
                b.setAttribute('aria-selected', 'false');
            });
            btn.classList.add('active');
            btn.setAttribute('aria-selected', 'true');

            const tab = btn.dataset.otab;
            overlay.querySelectorAll('.conflict-tab-content').forEach(c => {
                c.classList.toggle('active', c.dataset.otab === tab);
            });

            if (tab === 'diff') {
                loadPendingDiff(changeId, `owner-diff-${changeId}`);
            }
        });
    });

    overlay.addEventListener('click', (e) => {
        if (e.target === overlay) overlay.remove();
    });
}

export async function resolveOwnerConflict(changeId, projectId, resolution, btn) {
    const overlay = btn.closest('.conflict-modal-overlay');
    const originalText = btn.textContent;
    btn.textContent = 'Procesando...';
    btn.disabled = true;

    const payload = { project_id: projectId, change_id: changeId, resolution };
    if (resolution === 'merged') {
        const ta = document.getElementById(`owner-merge-${changeId}`);
        payload.merged_content = ta ? ta.value : '';
    }

    try {
        const resp = await apiRaw('/api/sync/resolve', {
            method: 'POST',
            body: JSON.stringify(payload),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || t('sync.conflict_resolved'), 'success');
            if (overlay) overlay.remove();
            // 22.11-05 (D-07): Pendientes ya no existe — el sentenciador es la
            // superficie de refresco. Solo se repinta si su modal esta abierto
            // para este proyecto (re-init recarga la matriz).
            const changesModal = document.getElementById('changes-modal');
            if (changesModal && changesModal.classList.contains('active')
                && currentProject && currentProject.id === projectId) {
                const role = isOwnedByMe(currentProject) ? 'owner' : 'collaborator';
                // 24.14-06 Task 2: re-init cross-bundle via DOM event; the
                // changes receiver runs initChanges only (no re-open, no
                // focus re-trap), mirroring the former window call.
                document.dispatchEvent(new CustomEvent('espejo:reload-changes', { detail: { projectId: currentProject.id, role } }));
            }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(t('sync.conflict_error_prefix', { message: translateError(err.error || String(resp.status)) }), 'error');
            btn.textContent = originalText;
            btn.disabled = false;
        }
    } catch (e) {
        showToast(t('error.connection_detail', { message: translateError(e) }), 'error');
        btn.textContent = originalText;
        btn.disabled = false;
    }
}

export async function decideAllIncoming(id, decision) {
        const verb = decision === 'accept' ? t('sync.accept_all') : t('sync.reject_all');
    const note = decision === 'accept'
        ? t('sync.accept_all_note_accept')
        : t('sync.accept_all_note_reject');
    if (!await ConfirmationModal.show(t('sync.decide_all_confirm', { verb, note }))) return;
    try {
        const resp = await apiRaw('/api/remote-projects/incoming/decide-all', {
            method: 'POST',
            body: JSON.stringify({ remote_project_id: id, decision }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || t('sync.bulk_action_done'), 'success');
            // EXTRA2: la decisión retira filas del parking; repintar ya.
            await refreshPendingState();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(t('sync.conflict_error_prefix', { message: translateError(err.error || String(resp.status)) }), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
    // 22.12-03 (D-11): sin panel Entrantes que repintar; solo el repaint
    // habitual (el sentenciador recarga su matriz al abrirse y tras cada
    // accion propia via executeAction).
    await loadRemoteProjects();
}

export async function decideIncoming(id, decision = 'accept') {
    try {
        const resp = await apiRaw('/api/remote-projects/incoming/decide', {
            method: 'POST',
            body: JSON.stringify({ id, decision }),
        });
        if (resp.ok) {
            const data = await resp.json();
            // INV-12: solo afirmamos "aplicado" cuando el cambio realmente se
            // aplico en el arbol canonico (count > 0), no ante cualquier 2xx.
            // Si el backend indica que el cambio sigue parked (sin aplicar),
            // el toast refleja ese estado honesto en vez de "aplicado".
            const applied = decision === 'accept' && data && data.count > 0;
            if (applied) {
                showToast(data.message || t('sync.change_accepted'), 'success');
            } else if (decision === 'accept') {
                showToast(data.message || t('sync.change_accepted_pending'), 'info');
            } else {
                showToast(data.message || t('sync.change_rejected'), 'success');
            }
            await loadRemoteProjects();
            // EXTRA2: el cambio deja de estar pendiente en cuanto se decide.
            await refreshPendingState();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(t('sync.conflict_error_prefix', { message: translateError(err.error || String(resp.status)) }), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
}

export async function downloadIncoming(changeId, projectId) {
    try {
        const resp = await apiRaw('/api/remote-projects/incoming/download', {
            method: 'POST',
            body: JSON.stringify({ id: changeId, project_id: projectId }),
        });
        if (resp.ok) {
            const data = await resp.json();
            // INV-12: solo afirmamos "Descarga completada" cuando hay confirmación
            // real de que la descarga concluyó (ack de bytes recibidos), no ante
            // cualquier 2xx. Sin confirmación, toast honesto de pendiente.
            if (data && data.downloaded === true) {
                showToast(data.message || t('sync.download_done'), 'success');
            } else {
                showToast(data.message || t('sync.download_pending'), 'info');
            }
            await loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(t('sync.conflict_error_prefix', { message: translateError(err.error || String(resp.status)) }), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
}


// 18-03 (D-18-12): relative locale "last checked" text for chip tooltips.
// Parses an RFC3339 string, diffs against Date.now(), formats with plain
// arithmetic (no Intl.RelativeTimeFormat per the repo's vanilla state).

// 22.11-05 (D-11): rustic-but-safe relocation with mandatory close. Both
// own and remote projects go paste path -> warning modal (mandatory
// app-close copy) -> PUT with the relocate flag -> app close -> manual move
// by the user -> reopen. Offered from the tab toolbar and the Mas menu.
export async function changeRemoteLocation(id) {
    let current = '';
    for (const tid of Object.keys(tabStates || {})) {
        const st = tabStates[tid];
        if (st && st.remoteProject && st.remoteProject.id === id) {
            current = st.remoteProject.local_path || '';
            break;
        }
    }
    openRelocateModal('remote', id, current);
}

export async function changeProjectLocation() {
    if (!currentProject) return;
    openRelocateModal('own', currentProject.id, currentProject.storage_path || '');
}

let relocateTarget = null; // {kind:'own'|'remote', id}

export function openRelocateModal(kind, id, currentPath) {
    relocateTarget = { kind, id };
    const modal = document.getElementById('relocate-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    const input = document.getElementById('relocate-path');
    input.value = currentPath || '';
    const currentEl = document.getElementById('relocate-current');
    if (currentEl) currentEl.textContent = currentPath || t('sync.no_location_assigned');
    // The destination does not exist yet (manual move after close), so the
    // mark stays informational and the save rides the relocate flag.
    setupServerPathPicker('relocate-path', 'relocate-path-list', 'relocate-path-mark', { allowMissing: true });
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); trapFocus(modal); }
    refreshBrowseSuggestions('relocate-path', 'relocate-path-list', 'relocate-path-mark');
    input.focus();
    input.select();
}

export function confirmRelocate() {
    const input = document.getElementById('relocate-path');
    const location = input ? input.value.trim() : '';
    if (!location) { showToast(t('sync.relocate_paste_path'), 'warning'); return; }
    showRelocationWarning(location);
}

// Mandatory app-close warning (UI-SPEC copywriting contract, verbatim copy
// for the close line): delete-with-preview tone — what will happen, and the
// manual move the user must do with the app closed.
function showRelocationWarning(location) {
    const name = currentProject && relocateTarget && relocateTarget.kind === 'own'
        ? currentProject.name
        : 'el proyecto';
    const overlay = document.createElement('div');
    overlay.className = 'modal active';
    overlay.id = 'relocation-warning-modal';
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-labelledby', 'reloc-warn-title');
    overlay.innerHTML = `
        <div class="modal-content">
            <h3 id="reloc-warn-title">Cambiar ubicación del proyecto</h3>
            <p class="text-secondary text-sm">Se apuntará ${escapeHtml(name)} a <code class="font-mono text-xs">${escapeHtml(location)}</code>. <strong>No se mueve ningún fichero</strong>: solo cambia la ruta servida.</p>
            <p class="text-secondary text-sm"><strong>La app se va a cerrar. Mueve la carpeta a mano a la nueva ruta y vuelve a abrir EspejoSync.</strong></p>
            <div class="modal-actions">
                <button type="button" class="btn btn-secondary" data-action="cancel">Cancelar</button>
                <button type="button" class="btn btn-danger" data-action="confirm">Guardar y cerrar la app</button>
            </div>
        </div>`;
    document.body.appendChild(overlay);

    const onKey = (e) => {
        if (e.key === 'Escape') { e.preventDefault(); closeRelocationWarning(overlay); }
    };
    document.addEventListener('keydown', onKey);

    overlay.querySelector('[data-action="cancel"]').onclick = () => closeRelocationWarning(overlay);
    overlay.querySelector('[data-action="confirm"]').onclick = async () => {
        document.removeEventListener('keydown', onKey);
        overlay.remove();
        releaseFocusTrap(overlay);
        await doRelocate(location);
    };
    trapFocus(overlay);
    overlay.querySelector('[data-action="cancel"]').focus();
}

function closeRelocationWarning(overlay) {
    if (!overlay) return;
    document.body.contains(overlay) && overlay.remove();
    releaseFocusTrap(overlay);
}

export async function doRelocate(location) {
    if (!relocateTarget) return;
    const { kind, id } = relocateTarget;
    try {
        const url = kind === 'own' ? '/api/projects/location' : '/api/remote-projects';
        const body = kind === 'own'
            ? { project_id: id, location, relocate: true }
            : { id, local_path: location, relocate: true };
        const resp = await apiRaw(url, { method: 'PUT', body: JSON.stringify(body) });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            // UI-SPEC rejection copy surfaces verbatim; the relocate modal
            // stays open so the path can be corrected.
            showToast(err.error || 'Error: ' + resp.status, 'error');
            return;
        }
        closeModal('relocate-modal');
        if (kind === 'own' && currentProject && currentProject.id === id) {
            const data = await resp.json().catch(() => ({}));
            if (data.storage_path) currentProject.storage_path = data.storage_path;
        }
        // Guardia de cierre: nunca se cierra con transferencias activas sin
        // confirmación, ni siquiera en el flujo de relocación. Cuando no hay
        // transferencias activas no hay segundo aviso (la advertencia de
        // relocación ya se mostró).
        const mayClose = await requestAppClose(CLOSE_GUARD_MESSAGE);
        if (!mayClose) return;   // el usuario canceló: la app no se cierra
        // Fire-and-forget: the server answers 200 first and exits right
        // after, so the fetch racing the shutdown may reject — either way
        // the app is closing as warned.
        try {
            await apiRaw('/api/app/close', { method: 'POST', body: '{}' });
        } catch (e) { /* the shutdown won the race; that is the point */ }
        showToast(t('sync.relocate_saved_closing'), 'info');
    } catch (e) { showToast(t('error.connection'), 'error'); }
}

// pullNewRemoteProject / pullNewRemoteProjectById were removed in 22.6-B1.
// Both re-listed the remote projects and matched on server_url+project_id (or
// took an id the accept response never carried) to fire the first pull from
// the browser. A miss there was silent: the project was registered but stayed
// empty until the user pressed "Actualizar". The server now starts the
// transfer and returns the id — see trackBackgroundSync.


// removeRemoteProject drops the remote project AND the state that only existed
// to serve it (22.6-B2). Before this, removing one left the inbox, the
// half-downloaded staging area and the orphan backup rows behind, which is what
// the user saw as "se queda contenido y carpetas raras".
export async function removeRemoteProject(id) {
    let preview = null;
    try {
        const resp = await apiRaw(`/api/remote-projects?inspect=${id}`);
        if (resp.ok) preview = await resp.json();
    } catch (e) { /* preview is a nicety; never block the removal on it */ }

    const scope = await RemotePurgeModal.show(
        preview?.project_name, preview?.local_path, preview?.rows);
    if (!scope) return;

    try {
        const resp = await apiRaw(`/api/remote-projects?id=${id}&scope=${scope}`, { method: 'DELETE' });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error ? translateError(err.error) : t('sync.remote_remove_error'), 'error');
            return;
        }
        const data = await resp.json().catch(() => ({}));
        if (data.quarantined_to) {
            showToast(t('sync.remote_removed_quarantined', { path: data.quarantined_to }), 'success');
        } else {
            showToast(t('sync.remote_removed'), 'success');
        }
        await loadRemoteProjects();
    } catch (e) { showToast(t('sync.remote_remove_error'), 'error'); }
}

// closeCreatedProject / matchCreatedProject / reconcileCreatedProject live
// with the projects domain in projects-dashboard.js since 24.14-03.

// reconcileCreatedProject is called on local timeout/abort/network/malformed
// error. It shows `Está tardando; verificando…`, fetches GET /api/projects,
// matches exactly one project, and only then confirms creation. Honest error
// otherwise: `No se pudo confirmar; revisa si se creó` when the server answered
// but nothing matches, `Error de conexión` only when the server is unreachable.



// 22.11-05 (D-11): changeProjectLocation now opens the rustic relocation
// modal (defined next to changeRemoteLocation above); the native-picker live
// re-point is gone.

// 22.8-05 R8: pre-PUT confirm dialog with the "cambiar ubicacion" avisos. The
// three warnings the PLAN requires: empty folder (aviso, no bloqueo), folder
// with files (advertencia, no bloqueo), and the migration-with-app-off case
// (documented in the fixed text below). The PUT only happens on Confirm.
// This function is also the seam the e2e drives for the empty-vs-populated
// branches: Playwright cannot drive the native picker towards an empty folder
// (webkitdirectory yields no name there), so the empty branch is covered by
// calling this exact dialog with fileCount=0.
// 22.11-05 (D-11): the live re-point (showLocationChangeConfirm +
// applyProjectLocation) is replaced by the rustic relocation flow above:
// paste path -> mandatory app-close warning -> PUT with relocate flag ->
// app close -> manual move -> reopen.



// EXTRA3: estado de bloqueo compartido por el dashboard y la pestaña del
// proyecto. Sin él, la etiqueta "Bloqueado" se quedaba con el texto previo tras
// cada repintado (INV-13: el rótulo debía mentir menos que el botón).




// 23.4: sendToServer — body in server-share.js (24.11-03), called
// directly since 24.14-06. pollForServerAcceptAndSync lives
// only in the module: its only caller (confirmSendToServer) moved with it
// (INV-18).
let lastIncomingSharesPayload = null;

export async function loadIncomingShares() {
    try {
        const resp = await apiRaw('/api/network/shares');
        if (!resp.ok) return;
        const shares = await resp.json();
        const all = Array.isArray(shares) ? shares : [];
        const answered = outgoingStatusChanges(lastIncomingSharesPayload || [], all);
        lastIncomingSharesPayload = all;
        const pending = all.filter(s => (s.status || 'pending') === 'pending');
        if (!pendingSharesStore.primed) {
            // Baseline: mark seen silently — D-11 toasts only real arrivals.
            pending.forEach(s => pendingSharesStore.seenIds.add(s.id));
            pendingSharesStore.primed = true;
        } else {
            // D-11: badge increment plus toast on each new arrival. The badge
            // re-drive from the activity list (plan 05 single source) wins on
            // the next poll; this bump is the arrival signal only.
            const fresh = pending.filter(s => !pendingSharesStore.seenIds.has(s.id));
            fresh.forEach(s => {
                pendingSharesStore.seenIds.add(s.id);
                // showToast sinks raw into innerHTML: escape the names here.
                // 24.14-07: this module lives in the app bundle, so the arrival
                // toast calls the imported showToast directly (the former
                // window ride died with the espejo:toast bridge in P7).
                const label = s.direction === 'out' ? t('sync.request_sent_label') : t('sync.new_invite_label');
                showToast(`${label}: ${s.project_name || t('transfer.project_fallback', { id: '' }).trim()} — ${s.from_name || ''}`, 'info');
            });
            if (fresh.length > 0) {
                const badge = document.getElementById('activity-badge');
                const cur = badge ? (parseInt(badge.textContent, 10) || 0) : 0;
                updateActivityBadge(cur + fresh.length);
            }
        }
        const published = pendingSharesStore.setShares(pending);

        if (answered.length > 0) {
            answered.forEach(a => {
                const accepted = a.status === 'accepted';
                showToast(
                    accepted ? t('sync.contact_request_accepted') : t('sync.contact_request_rejected'),
                    accepted ? 'success' : 'info',
                );
            });
            // Repaint the agenda without a full page reload.
            try { await loadContacts(); } catch (e) { /* repaint is best-effort */ }
        }
        // A published change that involves outgoing contact requests must also
        // repaint the contact cards (the "Solicitud enviada" line) and the
        // Proyectos column. The nested loadDashboard -> loadIncomingShares call
        // sees the payload already advanced above, so it publishes nothing and
        // cannot recurse.
        if (published && (answered.length > 0 || all.some(s => s.direction === 'out'))) {
            try { await loadDashboard(); } catch (e) { /* repaint is best-effort */ }
        }
    } catch (e) { /* the poll loop tolerates; the next tick retries */ }
}

// D-09: Accept queue for sequential processing of multiple pending invites
const acceptQueue = {
    queue: [],
    processing: false,
    
    enqueue(shareId, projectName) {
        return new Promise((resolve, reject) => {
            this.queue.push({ shareId, projectName, resolve, reject });
            this.process();
        });
    },
    
    async process() {
        if (this.processing || this.queue.length === 0) return;
        this.processing = true;
        
        while (this.queue.length > 0) {
            const { shareId, projectName, resolve, reject } = this.queue.shift();
            try {
                await acceptShareDirect(shareId, projectName);
                resolve();
            } catch (e) {
                reject(e);
            }
        }
        
        this.processing = false;
    }
};

export function showAcceptShareModal(id, projectName, fromName) {
    // In server mode, accept directly using server data folder (via queue for D-09)
    if (serverModeState) {
        acceptQueue.enqueue(id, projectName);
        return;
    }
    document.getElementById('accept-share-title').textContent = t('sync.accept_shared_title');
    document.getElementById('accept-share-msg').textContent = t('sync.accept_shared_msg', { project: projectName || t('common.project'), from: fromName || t('sync.other_instance') });
    document.getElementById('accept-share-local').value = '';
    document.getElementById('accept-share-modal').dataset.shareId = id;
    // 22.11-05 (D-09/D-10/D-12 rollout): server-validated text+datalist
    // field (no Examinar button). The server rejects missing folders
    // fail-closed on accept.
    setupServerPathPicker('accept-share-local', 'accept-share-local-list', 'accept-share-local-mark');
    markBrowsePath('accept-share-local-mark', null, false);
    const acceptModal = document.getElementById('accept-share-modal');
    const acceptTrigger = document.activeElement;
    if (acceptTrigger && acceptTrigger.id && acceptModal) {
        const ac = acceptModal.querySelector('.modal-content');
        if (ac) ac.dataset.triggerId = acceptTrigger.id;
    }
    if (acceptModal instanceof HTMLDialogElement && typeof acceptModal.showModal === 'function') { if (!acceptModal.open) acceptModal.showModal(); } else { acceptModal.classList.add('active'); trapFocus(acceptModal); }
}

export async function acceptShareDirect(shareId, projectName) {
    const isContactRequest = !projectName || projectName === 'Contacto';
    // A contact handshake is mode-independent: either side can accept it. A
    // project invitation in a client instance needs its folder chosen, so it
    // goes through the existing folder modal instead of the server data dir.
    if (!isContactRequest && !serverModeState) {
        showAcceptShareModal(shareId, projectName, '');
        return;
    }

    try {
        // Get server data folder
        let dataFolder = '';
        try {
            const dfResp = await apiRaw('/api/server/data-folder');
            if (dfResp.ok) {
                const df = await dfResp.json();
                dataFolder = df.path || '';
            }
        } catch (e) {}

        let localPath = '';
        if (!isContactRequest) {
            const safeName = (projectName || t('common.project')).replace(/[<>:"/\\|?*]/g, '_').trim() || t('common.project');
            localPath = dataFolder ? (dataFolder.replace(/[\/\\]+$/, '') + '/' + safeName) : safeName;
            localPath = localPath.replace(/\\/g, '/');
            showToast(t('sync.accepting_invite_server'), 'info');
        } else {
            showToast(t('sync.accepting_contact'), 'info');
        }

        
        const resp = await apiRaw('/api/network/shares/accept', {
            method: 'POST',
            body: JSON.stringify({ share_id: shareId, local_path: localPath }),
        });
        if (resp.ok) {
            const data = await resp.json();
            // 22.10-01 tracer (D-06): one warning toast per warn-only entry
            for (const w of (data.warnings || [])) { showToast(w, 'warning'); }
            showToast(data.message || t('sync.project_added'), 'success');
            await loadIncomingShares();  // D-07: remove accepted invite immediately
            await loadRemoteProjects();
            await loadContacts();
            try { await loadServerDashboard(); } catch (e) {}
            // Repaint the Proyectos column so the new card appears in place.
            try { await loadDashboard(); } catch (e) {}
            if (!isContactRequest) {
                try {
                    const remoteId = await resolveRemoteIdByProject(data.project_id, localPath);
                    pollAcceptPullProgress(remoteId, data.project_name); // D-05: transferStore pull pastilla
                } catch (e) {}
            } else {
                showToast(t('sync.contact_accepted'), 'success');
                try { await loadContacts(); } catch (e) { /* best effort */ }
            }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status) + (err.detail ? '\n' + err.detail : ''), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
}

export async function rejectShareDirect(shareId) {
    // Direct reject for server mode contact requests — no modal, direct API call
    if (!serverModeState) {
        showToast(t('sync.server_only_action'), 'error');
        return;
    }

    try {
        const resp = await apiRaw('/api/network/shares/reject', {
            method: 'POST',
            body: JSON.stringify({ share_id: shareId }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || t('sync.contact_rejected'), 'success');
            await loadIncomingShares();
            try { await loadServerDashboard(); } catch (e) {}
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status) + (err.detail ? '\n' + err.detail : ''), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
}

export async function acceptShare() {
    const modal = document.getElementById('accept-share-modal');
    const shareId = parseInt(modal.dataset.shareId);
    const localPath = document.getElementById('accept-share-local').value.trim();
    if (!localPath) { showToast(t('sync.local_folder_required'), 'warning'); return; }
    try {
        const resp = await apiRaw('/api/network/shares/accept', {
            method: 'POST',
            body: JSON.stringify({ share_id: shareId, local_path: localPath }),
        });
        if (resp.ok) {
            const data = await resp.json();
            closeModal('accept-share-modal');
            // 22.10-01 tracer (D-06): one warning toast per warn-only entry
            // carried through from the owner, before the success toast.
            for (const w of (data.warnings || [])) { showToast(w, 'warning'); }
            showToast(data.message || t('sync.project_added'), 'success');
            await loadIncomingShares();
            await loadRemoteProjects();
            // 22.10-03 (E1): the new contact appears in Conexiones at once.
            await loadContacts();
            try { await loadServerDashboard(); } catch (e) {}
            // 23.9: the accepted invitation becomes a remote project card in
            // the Proyectos column, in place and without a reload.
            try { await loadDashboard(); } catch (e) {}
            // 22.12-02 (D-02/D-04): the pull continues in the background
            // (22.12-01) — its progress paints inline in the contact
            // pastilla, and completion toasts + repaints.
            try {
                const remoteId = await resolveRemoteIdByProject(data.project_id, localPath);
                pollAcceptPullProgress(remoteId, data.project_name);
            } catch (e) { /* progress paint is best-effort */ }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error: ' + (err.error || resp.status) + (err.detail ? '\n' + err.detail : ''), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
}

// 22.12-02 (D-02): resolve the freshly accepted remote-project row id so the
// background-pull poller below can query its pull-status. The accept
// response carries the owner's project id, not the local remote row id.
async function resolveRemoteIdByProject(ownerProjectId, localPath) {
    if (!ownerProjectId) return null;
    const resp = await apiRaw('/api/remote-projects');
    if (!resp.ok) return null;
    const rows = await resp.json().catch(() => []);
    const matches = (rows || []).filter(rp => !rp.revoked_at && rp.project_id === ownerProjectId);
    if (matches.length === 0) return null;
    const exact = localPath ? matches.find(rp => rp.local_path === localPath) : null;
    return (exact || matches[0]).id;
}

// 24.5-01: background accept-pull registers with the shared transferStore.
// All progress display is rendered by renderTransferPanelState (one row per
// rpID); no second progress timer, no conn-* painting, no completion toast,
// no presentation here. Registration/start + cleanup stay; on completion a
// one-shot hook re-drives the existing reloads (activity badge + panels).
// `projectName` is kept for callers; the panel resolves `project_name`.
async function reloadAfterPollAccept() {
    try {
        const ar = await apiRaw('/api/activity?limit=20');
        if (ar.ok) {
            const data = await ar.json().catch(() => ({}));
            updateActivityBadge((data && data.unread) || 0);
        }
    } catch (e) { /* the badge re-drive wins on the next poll */ }
    try {
        await loadIncomingShares();
        await loadRemoteProjects();
        await loadContacts();
        await loadServerDashboard();
    } catch (e) { /* repaint is best-effort */ }
}

export function pollAcceptPullProgress(remoteId, projectName, phase) {
    if (!remoteId) return;
    void projectName;
    // Direction names this node's side of the transfer: the collaborator
    // accept-pull is a download ('pull', default), while the owner sending
    // its project up to a custodian is an upload ('push') — seeding 'pull'
    // there showed "Bajando" for bytes leaving this node.
    transferStore.startPolling(remoteId, phase || 'pull');
    transferStore.onCompleteOnce(remoteId, reloadAfterPollAccept);
}

export async function rejectShare(id) {
    if (!await ConfirmationModal.show(t('sync.reject_invite_confirm'))) return;
    try {
        const resp = await apiRaw('/api/network/shares/reject', {
            method: 'POST',
            body: JSON.stringify({ share_id: id }),
        });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(t('sync.conflict_error_prefix', { message: translateError(err.error || String(resp.status)) }), 'error');
            return;
        }
        await loadIncomingShares();
    } catch (e) { showToast(t('error.connection'), 'error'); }
}





// Activity
// 22-04 + 22.8-GAPS G1: la lista de actividad del dashboard es la unica
// fuente del badge no leido; la ruta de contador dedicada se elimino en 22-03
// y no existe una segunda peticion para el contador. (El widget de actividad
// en columna fue eliminado en G1; la unica superficie es el panel flotante.)

// 23.17.1-07 (D-23): el vocabulario paralelo de la "bola" se retira. El
// feed de actividad muestra la acción real del backend; los estados canónicos
// viven solo en `CHANGE_STATE_LABELS` (parking-view.js).

// 24.14-07: conflict-modal click delegation moved verbatim from app.js
// (boot step 13 calls this import at the same point, same order).
// Event delegation for conflict modal buttons (data-action attributes)
export function initConflictModalDelegation() {
    document.addEventListener('click', async (e) => {
        const target = e.target;
        const action = target.dataset.action;
        if (!action) return;

        const overlay = target.closest('.conflict-modal-overlay');
        if (!overlay) return;

        const changeId = parseInt(target.dataset.changeId || '0');
        const projectId = parseInt(target.dataset.projectId || '0');

        const originalText = target.textContent;
        target.textContent = 'Procesando...';
        target.disabled = true;

        try {
            if (action === 'cancel') {
                // Just close the modal
                releaseFocusTrap(overlay);
                overlay.remove();
                return;
            }

            let endpoint;
            let body;

            if (overlay.querySelector('#conflict-modal-title')) {
                // Collaborator conflict modal
                endpoint = '/api/remote-projects/incoming/decide';
                body = { id: changeId, decision: 'accept', conflict_resolution: action };
            } else if (overlay.querySelector('#owner-conflict-title')) {
                // F-UAT-01: owner-modal actions (mine/theirs/merged) belong to
                // POST /api/sync/resolve — resolveOwnerConflict builds exactly
                // that payload (incl. merged_content for 'merged').
                // /api/sync/decide only accepts approve|reject on applied
                // changes, so this branch always 400'd before.
                await resolveOwnerConflict(changeId, projectId, action, target);
                return;
            } else {
                return;
            }

            const resp = await apiRaw(endpoint, {
                method: 'POST',
                body: JSON.stringify(body),
            });

            if (resp.ok) {
                const data = await resp.json().catch(() => ({}));
                showToast(data.message || t('sync.conflict_resolved'), 'success');
                releaseFocusTrap(overlay);
                overlay.remove();
                await loadRemoteProjects();
                await loadDashboard();
            } else {
                const err = await resp.json().catch(() => ({}));
                showToast(t('sync.conflict_error_prefix', { message: translateError(err.error || String(resp.status)) }), 'error');
            }
        } catch (err) {
            showToast(t('error.connection_detail', { message: translateError(err) }), 'error');
        } finally {
            target.textContent = originalText;
            target.disabled = false;
        }
    });
}
