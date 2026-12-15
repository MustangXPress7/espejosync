// 24.14-06 (D-24.14-06, etapa 1b): dominio servidor propio (join por token,
// carpeta de datos, dejar de alojar/forzar sync/logs y share a peer) con
// registro propio (delegateActions) y botones del modal de envio a servidor
// (data-action server-share-*). Cuerpos verbatim desde app.js.
import { delegateActions } from '../../core/actions.js';
import { apiRaw } from '../../core/api.js';
import { showToast } from '../../ui/toast.js';
import { escapeHtml } from '../../lib/escape.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { trapFocus, closeModal, closeDropdown } from '../../ui/modal-dropdown.js';
import { openModal } from '../../ui/modal.js';
import { currentUser, lastContactsCache } from '../shell/app-state.js';
import { extractJoinToken, decodeJoinToken } from '../../core/join-utils.js';
import { decideJoinMode } from './join-mode-check.js';
import { retryOwnerReachability } from './owner-retry.js';
import { probeServerHealth, setupServerPathPicker } from './server-connections.js';
import { setServerMode, showAddServerModal, addServerFromLink } from './server-connections.js';
import { toggleServerShareOptIn, generateServerShareLink, copyServerShareLink, confirmSendToServer, closeSendToServerModal, revokeFromServer, refreshOpenProjectServerToggles } from './server-share.js';
import { loadServerDashboard, loadServerDataFolder, renderConnectionBlocks } from './server-dashboard.js';
import { trackBackgroundSync } from '../sync/transfer-panel-actions.js';
import { loadContacts } from '../users/users-contacts.js';
import { loadDashboard, markBrowsePath, isOwnedByMe } from '../projects/projects-dashboard.js';
import { renderInviteLinkModal, showServerShareModal } from '../ui/app-modals.js';
import { setFieldErrorState } from '../ui/ui-misc-actions.js';
import { FileBrowserModal } from '../../ui/prompt-modal.js';

function actionEl(ev){const t=ev&&ev.target;return t&&t.closest?t.closest('[data-action]'):null;}

export function initServerActions(){
  delegateActions(new Map([
    ['act_8',()=>{closeDropdown('new-project-dropdown');showJoinProjectModal();}],
    ['act_9',()=>{closeDropdown('new-project-dropdown');showAddServerModal();}],
    ['act_16',()=>loadServerDashboard()],
    ['act_18',()=>pickDataFolder()],
    ['act_19',()=>saveDataFolder()],
    ['act_20',()=>showServerShareModal()],
    ['act_50',(ev)=>{const el=actionEl(ev);setServerMode(el?el.checked:false);}],
    ['act_63',()=>confirmShare()],
    ['act_81',()=>joinProjectWithToken()],
    ['act_85',()=>addServerFromLink()],
    ['act_86',(ev)=>{const el=actionEl(ev);toggleServerShareOptIn(el?el.checked:false);}],
    ['act_88',()=>generateServerShareLink()],
    ['act_89',()=>copyServerShareLink()],
    ['server-share-cancel',()=>closeSendToServerModal()],
    ['server-share-confirm',(ev)=>{const el=actionEl(ev);confirmSendToServer(parseInt(el&&el.dataset?el.dataset.projectId:'0',10));}],
    ['projects-share-peer',(ev)=>{const el=actionEl(ev);if(el)showShareModal(el.dataset.peerIp||'',parseInt(el.dataset.peerPort||'0',10)||0,el.dataset.peerHost||'');}],
  ]));
  // 24.14-07: transitional bridges moved verbatim from the shell (sync
  // document CustomEvents; emitters are user handlers/pollers after boot,
  // so registering here at init time loses nothing).
  document.addEventListener('espejo:load-server-dashboard', () => { loadServerDashboard(); });
  document.addEventListener('espejo:render-connection-blocks', (ev) => {
      renderConnectionBlocks(ev && ev.detail ? ev.detail.remoteProjects : []);
  });
  document.addEventListener('espejo:revoke-from-server', async (ev) => {
      const projectId = ev && ev.detail ? ev.detail.projectId : undefined;
      if (!projectId) return;
      await revokeFromServer(projectId);
      try { await loadDashboard(); } catch (_) { /* best effort */ }
  });
  document.addEventListener('espejo:refresh-server-toggles', () => { try { refreshOpenProjectServerToggles(); } catch (e) { /* best effort */ } });
}

// D-14/B6: one honest state for a node without a live authority signal. A
// change waits in the custodian's parking; no toast claims it was applied.
const AUTHORITY_NO_SIGNAL_TEXT = 'autoridad sin señal — cambios en parking';

export async function pickDataFolder() {
    // Try native OS picker first.
    try {
        const resp = await apiRaw('/api/server/pick-folder');
        if (resp && resp.ok) {
            const d = await resp.json();
            if (d && d.path) {
                const input = document.getElementById('data-folder-path');
                if (input) { input.value = d.path; input.title = d.path; }
                loadServerDataFolder();
                return;
            }
        }
        if (resp && resp.status === 204) {
            return; // cancelled
        }
    } catch (e) {
        console.warn('[pickDataFolder] native picker unavailable, fallback', e);
    }
    // Fallback to web picker
    try {
        const selected = await FileBrowserModal.show('/');
        if (selected) {
            const input = document.getElementById('data-folder-path');
            if (input) { input.value = selected; input.title = selected; }
            loadServerDataFolder();
        }
    } catch (e) { console.error('[pickDataFolder] fallback failed', e); }
}

export async function saveDataFolder() {
    const input = document.getElementById('data-folder-path');
    const newPath = input ? input.value.trim() : '';
    if (!newPath) { showToast('Indica una carpeta de datos', 'warning'); return; }
    let confirmOverwrite = false;
    // Attempt move; handle 409 conflict by confirming overwrite.
    const doMove = async (overwrite) => {
        const btn = null;
        const resp = await apiRaw('/api/server/data-folder/move', {
            method: 'POST',
            body: JSON.stringify({ new_path: newPath, confirm_overwrite: overwrite }),
        });
        return resp;
    };
    try {
        let resp = await doMove(false);
        if (resp && resp.status === 409) {
            const ok = await ConfirmationModal.show('Se moverán los datos a la nueva carpeta. La carpeta destino debe estar vacía o confirmar sobrescritura.', {
                title: 'Mover datos',
                confirmText: 'Mover datos',
                variant: 'danger',
            });
            if (!ok) return;
            confirmOverwrite = true;
            resp = await doMove(true);
        }
        if (resp && resp.ok) {
            const d = await resp.json().catch(() => ({}));
            showToast('Reinicia la app para aplicar', 'success');
            setTimeout(() => { try { location.reload(); } catch (e) {} }, 1500);
        } else {
            let msg = 'No se pudo guardar la carpeta de datos. Comprueba la ruta y vuelve a intentarlo.';
            try { const d = await resp.json(); if (d && d.error) msg = d.error; } catch (e) {}
            setFieldErrorState('data-folder-path', 'data-folder-error', msg);
            showToast(msg, 'error');
        }
    } catch (e) {
        console.error('[saveDataFolder]', e);
        showToast('No se pudo guardar la carpeta de datos. Comprueba la ruta y vuelve a intentarlo.', 'error');
    }
}

export function showJoinProjectModal() {
    const modal = document.getElementById('join-project-modal');
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    document.getElementById('join-token').value = '';
    document.getElementById('join-local').value = '';
    // INV-12/13: every fresh opening starts from a usable "Unirse" control,
    // even if a previous attempt left "Uniéndose"/disabled behind (second
    // remote project in the same login must not inherit a stuck state).
    setJoinSubmitting(false);
    // 22.11-05 (D-09/D-10/D-12 rollout): join folder is a server-validated
    // text+datalist field now (no Examinar button).
    if (typeof setupServerPathPicker === 'function') {
        setupServerPathPicker('join-local', 'join-local-list', 'join-local-mark');
        markBrowsePath('join-local-mark', null, false);
    }
    document.getElementById('join-token').focus();
}

function setJoinSubmitting(active) {
    const button = document.getElementById('join-submit');
    if (!button) return;
    button.disabled = !!active;
    button.setAttribute('aria-busy', active ? 'true' : 'false');
    button.textContent = active ? 'Uniéndose' : 'Unirse';
}

export async function joinProjectWithToken() {
    setJoinSubmitting(true);
    try {
        return await performJoinProjectWithToken();
    } finally {
        setJoinSubmitting(false);
    }
}

async function performJoinProjectWithToken() {
    const token = extractJoinToken(document.getElementById('join-token').value);
    if (!token) { showToast('Introduce el token de invitación', 'warning'); return; }

    const payload = decodeJoinToken(token);
    const baseUrl = payload?.server_url || window.location.origin;
    const localPath = document.getElementById('join-local').value.trim();

    if (payload?.server_url && /localhost|127\.0\.0\.1/.test(payload.server_url)) {
        showToast('El token apunta a una URL local (localhost). El token se generó antes de configurar el acceso y no funcionará. Pide al propietario que genere un token nuevo con el túnel activo.', 'warning');
    }

    // 23.2-06/23.2-09 (G4): decide join/block by payload+server_mode (only block without project_id)
    if (payload?.server_url && baseUrl !== window.location.origin) {
        const targetHealth = await probeServerHealth(baseUrl);
        const decision = decideJoinMode(payload, targetHealth);
        if (decision.message) {
            showToast(decision.message, decision.level || 'warning');
        }
        if (!decision.allow) {
            return;
        }
    }

    // 23.18-15 (INV-14): the transport is chosen by the backend from the signed
    // invite; the browser only forwards the signed address and persists the
    // custodian's triple. No transport selector exists in this modal.
    // Unirse a OTRA instancia (el propietario) se hace SIEMPRE a través del
    // proxy local de esta instancia: el navegador no puede fiarse de alcanzar
    // server_url directamente (UI servida en https con enlace http = mixed
    // content, túnel inalcanzable desde el navegador, certificado...). El
    // proxy enruta vía tailcat cuando el token trae tc_addr, o por red
    // directa si no — una única invitación, una única vía de unión.
    const proxyJoin = !!payload?.server_url && baseUrl !== window.location.origin;

    if (proxyJoin) {
        if (!localPath) { showToast('Debes indicar una carpeta local donde guardar la copia del proyecto.', 'warning'); return; }
        try {
            const resp = await apiRaw('/api/remote-projects/preview-join', {
                method: 'POST',
                body: JSON.stringify({ token, tc_addr: payload.tc_addr || '', tc_port: payload.tc_port || 0, server_url: payload.server_url || baseUrl }),
            });
            if (!resp.ok) {
                const body = await resp.json().catch(() => ({}));
                showToast('No se pudo unir al proyecto: ' + (body.error || resp.status), 'error');
                return;
            }
            const data = await resp.json();
            closeModal('join-project-modal');
            const pwInfo = data.password ? ' (usuario: ' + data.username + ', password: ' + data.password + ')' : '';
            showToast('Proyecto añadido a tu espacio de trabajo' + pwInfo + (payload.tc_addr ? ' (vía Tailcat)' : ''), 'success');
            const saveResp = await apiRaw('/api/remote-projects', {
                method: 'POST',
                body: JSON.stringify({
                    // 23.18-15 (G-23.18-1): preview-join already resolved the
                    // coherent custodian triple. Prefer it over any token value
                    // so the owner's identity is never stored as the remote
                    // address; the signed custodian_* claims are the fallback.
                    server_url: data.server_url || payload.custodian_url || payload.server_url || baseUrl,
                    project_id: data.project_id,
                    // 22.6-B3: fall back to the invite's own name before posting a blank — a
                    // remote project stored without a name is the "card with only
                    // an IP" the user reported.
                    project_name: data.project_name || payload.project_name || '',
                    folder_path: data.folder_path,
                    access: data.access || payload.access || 'rw',
                    username: data.username || '',
                    password: data.password || '',
                    local_path: localPath,
                    tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || '',
                    token: token,
                    tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0,
                })
            }).catch(() => null);
            if (saveResp && saveResp.ok) {
                // 22.6-B1: el servidor ya ha registrado el proyecto y él mismo
                // inicia la transferencia. Antes el navegador tenía que adivinar
                // qué proyecto remoto era (buscando por server_url+project_id) y
                // disparar el pull él mismo; si la adivinanza fallaba el usuario
                // se quedaba con el proyecto vacío y tenía que pulsar
                // "Actualizar" a mano. Ahora solo esperamos y refrescamos.
                const saved = await saveResp.json().catch(() => ({}));
                showToast('Sincronizando proyecto en segundo plano...', 'info');
                trackBackgroundSync(saved.remote_project_id || saved.id).catch(() => { /* best effort; never holds the join button */ });
            } else if (saveResp) {
                const saveBody = await saveResp.json().catch(() => ({}));
                showToast('No se pudo registrar el proyecto remoto: ' + (saveBody.error || saveResp.status), 'error');
            } else {
                showToast('No se pudo registrar el proyecto remoto: sin conexión al servidor', 'error');
            }
            await loadDashboard();
        } catch (e) {
            showToast('Error de conexión: ' + e.message, 'error');
        }
        return;
    }

    try {
        const response = await fetch(baseUrl + '/api/project/join?token=' + encodeURIComponent(token), {
            credentials: 'same-origin',
            headers: { 'Content-Type': 'application/json' }
        });
        if (!response.ok) {
            const body = await response.json().catch(() => ({}));
            showToast('Token inválido: ' + (body.error || response.status), 'error');
            return;
        }
        const invite = await response.json();
        const displayName = document.getElementById('join-display-name')?.value?.trim() || (currentUser && currentUser.display_name) || '';
        // F-UAT-12 (owner UAT 2026-10-13): the direct link-flow accept sent
        // ONLY {token, display_name} — the owner created a bare contact row
        // (no tunnel, no DID, never verifiable). Mirror the proxy body:
        // own DID (best-effort) + tailcat from the invite payload, so the
        // owner binds + verifies the collaborator row at accept.
        let joinerDid = '';
        try {
            const ir = await apiRaw('/api/identity');
            if (ir.ok) {
                const ij = await ir.json().catch(() => ({}));
                joinerDid = ij.user_id || ij.did || '';
            }
        } catch (e) { /* empty DID is tolerated server-side */ }
        const acceptResp = await fetch(baseUrl + '/api/project/join/accept', {
            method: 'POST',
            credentials: 'same-origin',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ token, display_name: displayName, joiner_did: joinerDid, tailcat_addr: payload.tc_addr || '' }),
        });
        if (acceptResp.ok) {
            const data = await acceptResp.json();
            const crossInstance = (baseUrl !== window.location.origin);
            // 23.2-06: surface owner-unreachable warning (warn-only, non-blocking).
            const warnings = Array.isArray(data.warnings) ? data.warnings : [];
            for (const w of warnings) {
                if (String(w).indexOf('propietario') !== -1) {
                    showToast(AUTHORITY_NO_SIGNAL_TEXT, 'warning');
                    // Background retry: re-probe + refresh contacts/dashboard on recovery.
                    startOwnerReachabilityRetry(payload.server_url || baseUrl);
                } else {
                    console.warn('[join] warning:', w);
                }
            }
            // 23.2-06: refetch contacts + dashboard so owner contact appears in Conexiones.
            if (typeof loadContacts === 'function') await loadContacts().catch(() => {});
            await loadDashboard();
            if (crossInstance && !localPath) {
                showToast('Debes indicar una carpeta local donde guardar la copia del proyecto.', 'warning');
                return;
            }
            closeModal('join-project-modal');
            const pwInfo = data.password ? ' (usuario: ' + data.username + ', password: ' + data.password + ')' : '';
            showToast('Proyecto añadido a tu espacio de trabajo' + pwInfo, 'success');
            // Save as remote project if joining from different server
            if (crossInstance) {
                const saveResp = await apiRaw('/api/remote-projects', {
                    method: 'POST',
                    body: JSON.stringify({
                        // 23.18-15: same custodian-first resolution as the
                        // proxy branch, so both paths persist one identity.
                        server_url: data.server_url || data.custodian_url || payload.custodian_url || payload.server_url || baseUrl,
                        project_id: data.project_id || invite.project_id,
                        project_name: data.project_name || invite.project_name,
                        folder_path: data.folder_path || invite.folder_path,
                        access: data.access || invite.access,
                        username: data.username || '',
                        password: data.password || '',
                        local_path: localPath,
                        tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || '',
                        tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0,
                    })
                }).catch(() => null);
                if (saveResp && saveResp.ok) {
                    // 22.6-B1: mismo criterio que la ruta de arriba — el
                    // servidor arranca la transferencia, aquí solo la seguimos.
                    const saved = await saveResp.json().catch(() => ({}));
                    showToast('Sincronizando proyecto en segundo plano...', 'info');
                    trackBackgroundSync(saved.remote_project_id || saved.id).catch(() => { /* best effort; never holds the join button */ });
                } else if (saveResp) {
                    const saveBody = await saveResp.json().catch(() => ({}));
                    showToast('No se pudo registrar el proyecto remoto: ' + (saveBody.error || saveResp.status), 'error');
                } else {
                    showToast('No se pudo registrar el proyecto remoto: sin conexión al servidor', 'error');
                }
            }
            await loadDashboard();
        } else {
            const body = await acceptResp.json().catch(() => ({}));
            showToast('Error al unirse: ' + (body.error || acceptResp.status), 'error');
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    }
}

// 23.2-06 (D-15): warn-only owner reachability. The join response carries the
// warning; the UI re-probes /api/health in the background (5s/15s/30s) and on
// the first success refreshes contacts + dashboard so the owner contact lands
// in Conexiones without a manual reload.

function sleep(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
}


async function startOwnerReachabilityRetry(serverUrl) {
    const result = await retryOwnerReachability({
        serverUrl,
        probe: probeServerHealth,
        sleepFn: sleep,
        onRecovered: async () => {
            try { await loadContacts(); } catch (e) { /* best effort */ }
            try { await loadDashboard(); } catch (e) { /* best effort */ }
        },
    });
    if (result.recovered === false && !result.skipped) {
        // Same single state as the first warning; no second, differently-worded toast.
        console.warn(AUTHORITY_NO_SIGNAL_TEXT, serverUrl);
    }
}

// D-23.5-04: "Dejar de alojar" — siempre habilitado. ConfirmationModal →
// gate-protected revoke-local (revoked_at + local folder delete + best-effort
// server→owner notice), then refresh the dashboard.
export async function dejarDeAlojar(remoteIdOrGid) {
    const confirmed = await ConfirmationModal.show('¿Dejar de alojar este proyecto? Se revocará el acceso y se borrará la copia local del servidor.', {
        title: 'Dejar de alojar',
        confirmText: 'Dejar de alojar',
        variant: 'danger',
    });
    if (!confirmed) return;
    // qt5: send the stable global identity when the dashboard provides it;
    // a numeric id stays the legacy shape the operator-gated endpoint
    // resolves to its gid server-side. Success is only toasted when the
    // response confirms a row was actually revoked (or already revoked by
    // the same gid) — never on resp.ok alone (INV-12).
    const gid = (typeof remoteIdOrGid === 'string' && remoteIdOrGid.trim() && Number.isNaN(Number(remoteIdOrGid)))
        ? remoteIdOrGid.trim() : '';
    const payload = gid ? { global_project_id: gid } : { project_id: remoteIdOrGid };
    try {
        const resp = await apiRaw('/api/remote-projects/revoke-local', {
            method: 'POST',
            body: JSON.stringify(payload),
        });
        if (resp.ok) {
            const data = await resp.json().catch(() => ({}));
            if (data.revoked > 0 || data.already_revoked === true) {
                showToast(data.message || 'Proyecto dejado de alojar', 'success');
            } else {
                showToast('No se dejó de alojar ningún proyecto', 'error');
            }
            await loadServerDashboard();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al dejar de alojar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// D-23.5-04/07: "Forzar sync" — solo cuando el colaborador está Alcanzable.
// POST /api/remote-projects/pull?id=<remoteId> (reuse, Plan 2).
export async function forzarSync(remoteId) {
    showToast('Sincronizando…', 'info');
    try {
        const resp = await apiRaw(`/api/remote-projects/pull?id=${remoteId}&force=1`, { method: 'POST' });
        if (resp.ok) {
            const data = await resp.json().catch(() => ({}));
            const msg = data.message || 'Sincronización iniciada';
            // 261215-u5o (INV-12): an empty custodian / nothing-to-do pull is
            // not a success — the pull payload carries count and the honest
            // empty-custodian message, so downgrade that branch to info.
            const nothingToDo = data.count === 0 || msg.includes('todavía no tiene archivos');
            showToast(msg, nothingToDo ? 'info' : 'success');
            try { await loadServerDashboard(); } catch (e) { /* best effort */ }
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al sincronizar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// D-23.5-06: per-collaborator activity drawer. Fetches GET /api/activity
// filtered by collaborator user_id and renders recent activity rows.
export async function showCollaboratorLogs(userId) {
    const userName = (typeof lastContactsCache !== 'undefined' && lastContactsCache || [])
        .find(c => c.remote_user_id == userId)?.display_name || String(userId);
    try {
        const resp = await apiRaw(`/api/activity?user_id=${userId}&limit=50`);
        if (!resp.ok) { showToast('No se pudo cargar la actividad', 'error'); return; }
        const data = await resp.json();
        const activities = data.activities || [];
        const rows = activities.map(a => {
            const ts = a.created_at ? new Date(a.created_at).toLocaleString('es-ES') : '—';
            const action = escapeHtml(a.action || '');
            const path = escapeHtml(a.path || '');
            const details = escapeHtml(a.details || '');
            return `<tr><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${ts}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${action}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${path}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);font-size:var(--fs-xs);color:var(--text-secondary);">${details}</td></tr>`;
        }).join('');
        const content = `
            <div style="padding:var(--space-2);">
                <div style="margin-bottom:var(--space-1);font-weight:600;">Actividad de <span style="font-weight:normal;">${escapeHtml(userName)}</span></div>
                <table style="width:100%;border-collapse:collapse;font-size:var(--fs-sm);">
                    <thead>
                        <tr style="text-align:left;color:var(--text-secondary);border-bottom:1px solid var(--border);">
                            <th style="padding:4px 8px;">Fecha</th>
                            <th style="padding:4px 8px;">Acción</th>
                            <th style="padding:4px 8px;">Proyecto</th>
                            <th style="padding:4px 8px;">Detalles</th>
                        </tr>
                    </thead>
                    <tbody>${rows || '<tr><td colspan="4" style="padding:8px;color:var(--text-secondary);">Sin actividad registrada</td></tr>'}</tbody>
                </table>
            </div>`;
        openModal({
            title: 'Logs — ' + escapeHtml(userName),
            content,
            size: 'lg',
        });
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// Share
// 22.11-05 (D-12 rollout): suggestions for the project-relative share
// folder come from the selected project's top level (dirs only). The server
// re-checks the shape fail-closed in handleShare — the field is never
// trusted.
export async function refreshShareFolderSuggestions() {
    const select = document.getElementById('share-project');
    const list = document.getElementById('share-folder-list');
    if (!select || !list) return;
    const projectId = parseInt(select.value, 10);
    if (!projectId) { list.innerHTML = ''; return; }
    try {
        const resp = await apiRaw(`/api/files?action=list&project_id=${projectId}&path=${encodeURIComponent('/')}`);
        if (!resp.ok) return;
        const files = await resp.json().catch(() => []);
        list.innerHTML = '<option value="/">'
            + (files || []).filter(f => f && f.is_dir).map(d =>
                `<option value="${escapeHtml(d.path)}">`).join('');
    } catch (e) { /* suggestions are a nicety; the server check decides */ }
}

export async function showShareModal(ip, port, hostname) {
    // Owned projects are fetched here — the global `projects` is only
    // populated from the Proyectos tab and would be empty on the dashboard.
    let owned;
    try {
        const resp = await apiRaw('/api/projects');
        owned = ((await resp.json()) || []).filter(p => isOwnedByMe(p));
    } catch (e) { owned = []; }
    if (owned.length === 0) {
        showToast('Primero crea un proyecto para poder compartirlo.', 'warning');
        return;
    }
    const select = document.getElementById('share-project');
    select.innerHTML = owned.map(p => `<option value="${p.id}">${escapeHtml(p.name)}</option>`).join('');
    select.onchange = refreshShareFolderSuggestions;
    document.getElementById('share-modal-title').textContent = 'Compartir proyecto';
    document.getElementById('share-modal-peer').textContent = `Enviar invitación a: ${hostname} (${ip}:${port})`;
    document.getElementById('share-folder').value = '/';
    // 22.11-05 (D-12 rollout): share-folder is project-relative (never a
    // server path), so its suggestions come from the project's own top
    // level — not from /api/browse. No Examinar button anymore.
    refreshShareFolderSuggestions();
    // 22.8-GAPS G7: sin selector de acceso; el envío usa 'rw' por defecto.
    // Store peer info for confirmShare
    const shareModal = document.getElementById('share-modal');
    const shareTrigger = document.activeElement;
    if (shareTrigger && shareTrigger.id && shareModal) {
        const sc = shareModal.querySelector('.modal-content');
        if (sc) sc.dataset.triggerId = shareTrigger.id;
    }
    shareModal.dataset.peerIp = ip;
    shareModal.dataset.peerPort = port;
    shareModal.classList.add('active');
    trapFocus(shareModal);
}

export async function confirmShare() {    const modal = document.getElementById('share-modal');
    const ip = modal.dataset.peerIp;
    const port = parseInt(modal.dataset.peerPort);
    const projectId = parseInt(document.getElementById('share-project').value);
    const folder = document.getElementById('share-folder').value.trim() || '/';
    // 22.8-GAPS G7: la distinción de acceso desaparece de la UI; se envía
    // 'rw' por defecto (campo persistente bajo el capó, backend intacto).
    const access = 'rw';
    if (!ip || !port) { showToast('Error: datos del peer no disponibles', 'error'); return; }
    if (!projectId) { showToast('Selecciona un proyecto', 'warning'); return; }
    // 22.11-05 (D-12 rollout): project-relative shape pre-check (the server
    // re-checks fail-closed). Never send an escaping folder into a token.
    if (!folder.startsWith('/') || /(^|\/)\.\.(\/|$)/.test(folder)) {
        showToast('Carpeta inválida: usa una ruta dentro del proyecto como / o /footage', 'warning');
        return;
    }

    try {
        const response = await apiRaw('/api/network/share-request', {
            method: 'POST',
            body: JSON.stringify({ peer_ip: ip, peer_port: port, project_id: projectId, folder_path: folder, access }),
        });
        if (response.ok) {
            const data = await response.json();
            closeModal('share-modal');
            // La invitación es ÚNICA: si la API devolvió el enlace (el mismo
            // token firmado que recibió el peer), muéstralo igual que en
            // "Invitar Miembro". El push al peer fue solo la entrega directa.
            if (data && data.server_url && data.token) {
                renderInviteLinkModal(data);
            } else {
                showToast(data.message || 'Invitación enviada correctamente', 'success');
            }
            loadDashboard();
        } else {
            const err = await response.json().catch(() => ({}));
            showToast('Error al compartir: ' + (err.error || response.status) + (err.detail ? ' — ' + err.detail : ''), 'error');
            // El peer pudo estar apagado, pero el token firmado sigue siendo
            // válido: ofrecerlo como enlace manual es la recuperación que el
            // backend recomienda. Reutiliza el modal existente.
            if (err && err.server_url && err.token) renderInviteLinkModal(err);
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
    }
}
