// 24.14-06 (D-24.14-06, etapa 1b): identidad/settings/activity/alerts y
// modales misc viven aqui con registro propio (delegateActions). Los cuerpos
// se mueven verbatim desde app.js: mismos endpoints/payloads, mismos textos
// de toast tras ack, mismos botones/clases/estilos inline.
import { delegateActions } from '../../core/actions.js';
import { apiRaw } from '../../core/api.js';
import { showToast } from '../../ui/toast.js';
import { escapeHtml } from '../../lib/escape.js';
import { closeModal } from '../../ui/modal-dropdown.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { copyToClipboard } from '../../core/clipboard.js';
import { currentUser } from '../shell/app-state.js';
import { updateUserDisplay } from '../auth/auth-session.js';
import { parseSilencedResponse, buildSilencedBody, mergeSilencedState } from '../sync/sync-toast-setting.js';
import { setSyncToastSilenced } from '../sync/sync-toast.js';
import { extensionRulesControlHtml, createExtensionRulesController } from '../projects/extension-rules-settings.js';
import { renderEmptyState, renderSkeletonList, formatLastChecked } from '../../ui/render-helpers.js';
import { PRESENCE_WINDOW_MS } from '../server/connections-source.js';
import { updateActivityBadge } from '../projects/projects-dashboard.js';
import { activityAlertHtml, alertsPageInfoLabel, alertsEmptyHtml } from '../sync/alerts-view.js';
import { bindDialogClose, showProfileModal, closeMobileUserMenu } from './app-modals.js';

function actionEl(ev){const t=ev&&ev.target;return t&&t.closest?t.closest('[data-action]'):null;}

export function initUiMiscActions(){
  delegateActions(new Map([
    ['act_1',(ev)=>{showProfileModal();closeMobileUserMenu();}],
    ['act_11',()=>openAlertsPanel()],
    ['act_14',()=>showProfileModal()],
    ['act_22',(ev)=>{const el=actionEl(ev);setSyncToastSilencedToggle(el?el.checked:false);}],
    ['act_23',(ev)=>copyIdentityToken(ev)],
    ['act_25',(ev)=>{const el=actionEl(ev);changeAlertsFilter(el?el.value:'');}],
    ['act_51',()=>resetInstance()],
    ['act_59',()=>activityMarkAllSeen()],
    ['act_74',()=>closeModal('profile-modal')],
    ['act_75',()=>updateProfile()],
    ['act_124',()=>closeAlertsPanel()],
    ['act_autostart_toggle',(ev)=>{const el=actionEl(ev);setAutostartToggle(el?el.checked:false);}],
    ['act_autosync_interval_slide',(ev)=>{const el=actionEl(ev);setAutoSyncInterval(parseInt(el?el.value:'',10));}],
    ['act_62',()=>closeModal('share-modal')],
    ['act_72',()=>closeModal('accept-share-modal')],
    ['act_76',()=>closeModal('create-user-modal')],
    ['act_78',()=>closeModal('create-project-modal')],
    ['act_80',()=>closeModal('join-project-modal')],
    ['act_82',()=>closeModal('add-contact-did-modal')],
    ['act_84',()=>closeModal('add-server-modal')],
    ['act_87',()=>closeModal('server-share-modal')],
    ['act_91',()=>closeModal('contact-share-modal')],
    ['act_96',()=>closeModal('invite-project-modal')],
    ['act_98',()=>closeModal('invite-link-modal')],
    ['act_100',()=>closeModal('revoke-member-modal')],
    ['act_106',()=>closeModal('persistent-modal')],
    ['act_107',()=>closeModal('exclusions-modal')],
    ['act_108',()=>closeModal('trash-modal')],
    ['act_110',()=>closeModal('relocate-modal')],
    ['alerts-retry',()=>loadAlertsPanelPage(0)],
  ]));
  // Transitional bridge (24.14-04): users-actions still asks for the
  // contact alerts panel through document CustomEvent (same bundle).
  document.addEventListener('espejo:open-contact-alerts',(ev)=>{
    const detail=(ev&&ev.detail)||{};
    openContactAlerts(detail.remoteUserId, detail.btnId?document.getElementById(detail.btnId):null);
  });
}

export async function updateProfile() {
    const name = document.getElementById('profile-name').value.trim();
    if (!name) return;
    try {
        const resp = await apiRaw('/api/user/profile/update', {
            method: 'PUT',
            body: JSON.stringify({ display_name: name }),
        });
        if (resp.ok) {
            currentUser.display_name = name;
            updateUserDisplay();
            closeModal('profile-modal');
            loadIdentityCard();
        }
    } catch (e) {}
}

// 22.8-05 R11: identity card in the "General" settings section. The token is
// the device's DID (did:ed25519:...) served by GET /api/identity; the visible
// name is stored per-user. Renaming MUST NOT change the token — the e2e
// (settings.spec.ts "identidad") proves it by reading the token before and
// after a rename.
let cachedIdentity = null;
export async function fetchIdentity() {
    try {
        const resp = await apiRaw('/api/identity');
        if (!resp.ok) return null;
        cachedIdentity = await resp.json();
        return cachedIdentity;
    } catch (e) {
        return cachedIdentity;
    }
}

export async function loadIdentityCard() {
    const nameEl = document.getElementById('identity-display-name');
    const tokenEl = document.getElementById('identity-token');
    if (nameEl) {
        nameEl.textContent = currentUser ? (currentUser.display_name || currentUser.username || '---') : '---';
    }
    const identity = await fetchIdentity();
    if (tokenEl) tokenEl.value = identity && identity.user_id ? identity.user_id : '';
}

// D-31: the credential is copied from the input value through the single
// canonical copier. No direct clipboard API and no token in a toast.
export async function copyIdentityToken(ev) {
    // CR-01: #identity-token is mounted at boot but stays empty until the
    // Conexión tab loads. Resolve the clicked button's own field first, then
    // the first NON-EMPTY credential field, then the identity endpoint. This
    // keeps the "Mi Perfil" Copiar button honest on a fresh session (INV-12/13).
    const group = ev && ev.target && ev.target.closest ? ev.target.closest('.form-group, .net-status-detail') : null;
    const sibling = group && group.querySelector('input[id$="-identity-token"], #identity-token');
    const candidates = [sibling, document.getElementById('identity-token'), document.getElementById('profile-identity-token')];
    let token = '';
    for (const candidate of candidates) {
        if (candidate && candidate.value) { token = candidate.value; break; }
    }
    if (!token) token = ((await fetchIdentity()) || {}).user_id || '';
    if (!token) { showToast('Token de identidad no disponible', 'warning'); return; }
    copyToClipboard(token)
        .then(() => showToast('Token de identidad copiado', 'success'))
        .catch(() => showToast('No se pudo copiar el token', 'error'));
}

export async function getCurrentUserDID() {
    const identity = await fetchIdentity();
    return identity && identity.user_id ? identity.user_id : '';
}

// 22.8-05 R10: "Acerca de" section fed by GET /api/version (real build
// metadata, never invented — the e2e compares it against the API response).
export async function loadAcercaDe() {
    const versionEl = document.getElementById('acerca-version');
    const buildEl = document.getElementById('acerca-build-date');
    const commitEl = document.getElementById('acerca-commit');
    if (!versionEl || !buildEl || !commitEl) return;
    try {
        const resp = await apiRaw('/api/version');
        const data = await resp.json();
        versionEl.textContent = data.version || '---';
        buildEl.textContent = data.build_date && data.build_date !== 'unknown' ? data.build_date : '—';
        commitEl.textContent = data.commit && data.commit !== 'none' ? data.commit : '—';
    } catch (e) {
        versionEl.textContent = '---';
    }
}

export async function loadSyncToastSilenced() {
    try {
        const resp = await apiRaw('/api/settings/sync-toast-silenced');
        if (resp.ok) {
            const data = await resp.json();
            const silenced = parseSilencedResponse(data);
            setSyncToastSilenced(silenced);
            const toggle = document.getElementById('sync-toast-silenced-toggle');
            if (toggle) toggle.checked = silenced;
        }
    } catch (e) { console.error('[loadSyncToastSilenced]', e); }
}

export async function setSyncToastSilencedToggle(enabled) {
    try {
        const resp = await apiRaw('/api/settings/sync-toast-silenced', {
            method: 'POST',
            body: JSON.stringify(buildSilencedBody(enabled)),
        });
        if (resp.ok) {
            const data = await resp.json();
            setSyncToastSilenced(mergeSilencedState(undefined, data));
        } else {
            showToast('No se pudo guardar la preferencia', 'error');
        }
    } catch (e) {
        console.error('[setSyncToastSilencedToggle]', e);
        showToast('No se pudo guardar la preferencia', 'error');
    }
}

// 24-02 (Q24-03): HKCU Run autostart, merged into the existing Red settings
// section. The registry is the source of truth; this only hydrates and mutates
// it through the authenticated facade, with no second settings surface.
export async function loadAutostartSetting() {
    const toggle = document.getElementById('autostart-toggle');
    if (!toggle) return;
    const hint = document.getElementById('autostart-hint');
    try {
        const resp = await apiRaw('/api/settings/autostart');
        if (!resp.ok) {
            // Unsupported platform or no permission: never leave a dead control.
            toggle.checked = false;
            toggle.disabled = true;
            if (hint) hint.textContent = 'El arranque automático no está disponible en este equipo.';
            return;
        }
        const data = await resp.json();
        toggle.disabled = false;
        toggle.checked = data.enabled === true;
        if (hint) {
            hint.textContent = data.enabled
                ? 'EspejoSync se iniciará al entrar en el sistema, minimizado en la bandeja.'
                : 'Actívalo para que EspejoSync se inicie al entrar en el sistema, minimizado en la bandeja.';
        }
    } catch (e) {
        console.error('[loadAutostartSetting]', e);
        toggle.checked = false;
        toggle.disabled = true;
        if (hint) hint.textContent = 'No se pudo consultar el arranque automático.';
    }
}

export async function setAutostartToggle(enabled) {
    const toggle = document.getElementById('autostart-toggle');
    try {
        const resp = await apiRaw('/api/settings/autostart', {
            method: 'POST',
            body: JSON.stringify({ enabled }),
        });
        if (!resp.ok) throw new Error('autostart POST rejected');
        // INV-12: tick the checkbox only after the server acknowledged.
        if (toggle) toggle.checked = enabled;
        showToast(enabled ? 'Arranque con el sistema activado' : 'Arranque con el sistema desactivado', 'info');
    } catch (e) {
        console.error('[setAutostartToggle]', e);
        // Revert the browser's optimistic tick and keep the reason visible.
        if (toggle) toggle.checked = !enabled;
        showToast('No se pudo cambiar el arranque automático', 'error');
    }
}

// Rendimiento del auto-sync: carga y guarda el intervalo (segundos) en settings.
export async function loadAutoSyncIntervalSetting() {
    const slider = document.getElementById('autosync-interval-slider');
    const valueEl = document.getElementById('autosync-interval-value');
    if (!slider || !valueEl) return;
    try {
        const resp = await apiRaw('/api/settings/autosync-interval');
        if (!resp.ok) return;
        const data = await resp.json();
        const seconds = Number(data.autosync_interval_seconds) || 5;
        slider.value = seconds;
        valueEl.textContent = seconds + 's';
    } catch (e) {
        console.error('[loadAutoSyncIntervalSetting]', e);
    }
}

export async function setAutoSyncInterval(seconds) {
    const slider = document.getElementById('autosync-interval-slider');
    const valueEl = document.getElementById('autosync-interval-value');
    try {
        const resp = await apiRaw('/api/settings/autosync-interval', {
            method: 'POST',
            body: JSON.stringify({ seconds }),
        });
        if (!resp.ok) throw new Error('autosync interval POST rejected');
        const data = await resp.json();
        const s = Number(data.autosync_interval_seconds) || seconds;
        if (slider) slider.value = s;
        if (valueEl) valueEl.textContent = s + 's';
        showToast('Intervalo de auto-sync: ' + s + 's', 'info');
    } catch (e) {
        console.error('[setAutoSyncInterval]', e);
        showToast('No se pudo guardar el intervalo de auto-sync', 'error');
    }
}

// 23.19-10 (owner): el ajuste «Ámbito del filtro persistente/proyecto» se retira.
// Era redundante: la regla por extensión ya es global y cualquier archivo
// concreto se puede sobreescribir desde el proyecto, así que no hay un ámbito
// que elegir. Queda una sola política, sin control en settings.

// 23.19-10 (Task 1): menú de reglas por extensión para toda la aplicación,
// integrado en la misma sección General del Nodo. Sin pestaña ni modal nuevo.
let appExtensionRulesController = null;

export function mountAppExtensionRulesSetting() {
    const section = document.getElementById('settings-general');
    if (!section || document.getElementById('app-extension-rules-block')) return;
    section.insertAdjacentHTML('beforeend', extensionRulesControlHtml());
    const root = document.getElementById('app-extension-rules-block');
    appExtensionRulesController = createExtensionRulesController({
        root,
        api: apiRaw,
        onSaved: () => showToast('Reglas por extensión guardadas.', 'success'),
        onError: (phase) => showToast(
            phase === 'invalid'
                ? 'Extensión no válida. Usa un punto y hasta 15 caracteres.'
                : phase === 'load'
                    ? 'No se pudieron cargar las reglas por extensión.'
                    : 'No se pudieron guardar las reglas por extensión.',
            'error'),
    });
    const add = document.getElementById('app-rule-add');
    const extInput = document.getElementById('app-rule-ext');
    const ruleSelect = document.getElementById('app-rule-value');
    if (add) {
        add.addEventListener('click', async () => {
            const result = await appExtensionRulesController.add(extInput?.value, ruleSelect?.value);
            if (result) {
                if (extInput) extInput.value = '';
                renderAppRulesList(result);
            }
        });
    }
    root?.addEventListener('click', async (event) => {
        const button = event.target.closest('[data-app-rule-remove]');
        if (!button) return;
        const result = await appExtensionRulesController.remove(button.dataset.appRuleRemove);
        if (result) renderAppRulesList(result);
    });
    appExtensionRulesController.load();
}

function renderAppRulesList(rules) {
    const list = document.getElementById('app-rules-list');
    if (!list) return;
    const labels = { persistent: 'Persistente', project: 'Proyecto' };
    const entries = Object.keys(rules || {}).sort();
    list.innerHTML = entries.length
        ? entries.map(ext => `<li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml(ext)}"><code>${escapeHtml(ext)}</code><span class="text-secondary">${escapeHtml(labels[rules[ext]] || rules[ext])}</span><button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml(ext)}" title="Quitar regla de ${escapeHtml(ext)}">Quitar</button></li>`).join('')
        : '<li class="text-secondary">Sin reglas globales</li>';
}

// 23.2: reset de instancia (reemplaza toggle reversible)
export async function resetInstance() {
    const msg = 'Resetear instancia: escribe RESET para confirmar. Se borrarán las copias custodiadas; se conservan las conexiones. Se creará un backup en .espejosync/backup/pre-reset-<ts>.db.';
    const ok = await ConfirmationModal.show(msg, { title: 'Resetear instancia', confirmText: 'Resetear instancia', variant: 'danger', requireInput: 'RESET' });
    if (!ok) return false;
    try {
        const resp = await apiRaw('/api/server/reset', { method: 'POST', body: JSON.stringify({ confirm: 'RESET' }) });
        if (resp.ok) {
            showToast('Instancia reseteada. Reinicia la app para aplicar.', 'success');
            setTimeout(() => { try { location.reload(); } catch (e) {} }, 1500);
        } else {
            showToast('No se pudo resetear la instancia. Comprueba la conexión y vuelve a intentarlo.', 'error');
        }
    } catch (e) {
        console.error('[resetInstance] Error:', e);
        showToast('No se pudo resetear la instancia. Comprueba la conexión y vuelve a intentarlo.', 'error');
    }
    return false;
}

// 23.17-03: keep a field's ARIA state in sync with the real error shown in its
// description container. Messages are written with textContent only; never
// interpolate HTML into the error box. aria-invalid is set to false when the
// error clears, so a field is never marked invalid before validation.
export function setFieldErrorState(inputId, errorId, message) {
    const input = document.getElementById(inputId);
    const errorBox = document.getElementById(errorId);
    const hasError = Boolean(message);
    if (errorBox) {
        errorBox.textContent = hasError ? message : '';
        errorBox.style.display = hasError ? '' : 'none';
    }
    if (!input) return;
    if (hasError) {
        input.setAttribute('aria-invalid', 'true');
        input.setAttribute('aria-describedby', errorId);
    } else {
        input.setAttribute('aria-invalid', 'false');
        input.removeAttribute('aria-describedby');
    }
}

// Product value (D-14/D-19): how long after the last real sync exchange a
// peer still counts as reachable. Presence derives from actual traffic
// only — there is no heartbeat, and no control may write, override, or
// refresh this value on demand.

// Fills the presence slot of one connection block from the last-seen value
// the remote-project payload already carries (22-03). Three different
// answers: reachable (inside the window), gone quiet (outside it) and never
// contacted (no exchange recorded) — collapsing the last two would tell the
// user something false. Glyphs and colours both differ per state, so the
// status is never colour-only.
export function renderConnectionPresence(rp) {
    const el = document.getElementById(`conn-presence-remote-${rp.id}`);
    if (!el) return;
    if (!rp.last_seen_at) {
        el.className = 'conn-presence conn-presence--none';
        el.textContent = '— Nunca';
        el.title = 'Sin intercambios de sincronización todavía. La presencia se deriva del tráfico de sincronización real, no de latidos.';
        el.setAttribute('aria-label', 'Nunca contactado');
        return;
    }
    const rel = formatLastChecked(rp.last_seen_at);
    if (rel && (Date.now() - Date.parse(rp.last_seen_at)) <= PRESENCE_WINDOW_MS) {
        el.className = 'conn-presence conn-presence--ok';
        el.textContent = '● Alcanzable';
        el.title = `Alcanzable: el último intercambio real fue ${rel}. La presencia se deriva del tráfico de sincronización, no de latidos.`;
        el.setAttribute('aria-label', `Alcanzable, último intercambio ${rel}`);
    } else {
        el.className = 'conn-presence conn-presence--quiet';
        el.textContent = '○ Sin señal';
        el.title = `Sin señal: el último intercambio real fue ${rel || 'en fecha desconocida'}. La presencia se deriva del tráfico de sincronización, no de latidos.`;
        el.setAttribute('aria-label', `Sin señal, último intercambio ${rel || 'desconocido'}`);
    }
}

function formatActivityTime(iso) {
    return new Date(iso).toLocaleString('es-ES', { day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
}

// 23.17.1-07 (E-4): el feed de actividad consume /api/activity en el dashboard;
// el panel de alertas ya no pagina esa misma fuente. Las acciones demarkSeen
// siguen siendo válidas sobre el feed real.

function getActionLabel(action) {
    return {
        'upload': 'subio archivos en',
        'delete': 'elimino',
        'mkdir': 'creo carpeta en',
        'move': 'movio',
        'download': 'descargo de',
        // 22-02/22-03 activity vocabulary (D-12): the widget consumes the
        // existing log, so these actions need Spanish labels, not raw keys.
        'sync_push_started': 'empezó a enviar cambios en',
        'sync_push_received': 'recibió cambios en',
        'sync_push_failed': 'no pudo enviar cambios en',
        'sync_pull_started': 'empezó a actualizar',
        'sync_pull_received': 'sirvió cambios de',
        'sync_pull_failed': 'no pudo actualizar',
        'sync_push_skipped': 'omitió un cambio excluido en',
        'auto_sync_applied': 'aplicó automáticamente (auto-sync) en',
        // 22.10-05 (F-18/D-16): background-pull collaborator events need
        // Spanish labels, not raw keys, like the 22-02/22-03 vocabulary.
        'changes_published': 'publicó nuevos cambios en',
        'sync_completed': 'completó la sincronización de',
        'exclusion_created': 'rechazó definitivamente en',
        'exclusion_reverted': 'reincluyó en',
        'permanent_refusal': 'rechazó definitivamente en revisión',
        'accepted': 'aceptó un cambio en',
        'rejected': 'rechazó un cambio en'
    }[action] || action;
}
function getActionIcon(action) {
    const icons = {
        upload: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>`,
        delete: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>`,
        mkdir: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`,
        move: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>`,
        download: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>`
    };
    return icons[action] || `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="10"/></svg>`;
}


export async function activityMarkSeen(id) {
    try {
        const response = await apiRaw('/api/activity', { method: 'POST', body: JSON.stringify({ activity_ids: [id] }) });
        const data = await response.json();
        updateActivityBadge(data.unread);
        const item = document.querySelector(`.activity-item[onclick*="${id}"]`);
        if (item) item.classList.remove('activity-item-new');
    } catch (e) {}
}

export async function activityMarkAllSeen() {
    try {
        const response = await apiRaw('/api/activity', { method: 'POST', body: JSON.stringify({ all: true }) });
        if (!response.ok) return false;
        const data = await response.json();
        updateActivityBadge(data.unread);
        document.querySelectorAll('.activity-item-new').forEach(el => el.classList.remove('activity-item-new'));
        return true;
    } catch (e) { return false; }
}

// ============ Alerts Floating Panel (22.8-01 R3) ============

let alertsPanelOffset = 0;
let alertsPanelFilter = '';
// G5: contact-scoped view. The activity log carries the actor's owner-server
// user_id (the same id contacts.remote_user_id holds, see GetActivityCategory's
// contacts JOIN), so the frontend can filter existing entries per contact
// without a new backend route. null = global view.
let alertsPanelUserId = null;

// EXTRA1: "marcar como leído" es una preferencia LOCAL del navegador. No hay
// endpoint de lectura en el backend y este código no afirma lo contrario: el
// badge global sigue siendo el que publica /api/activity.
const ALERTS_LAST_READ_KEY = 'espejosync_alerts_last_read';

function alertsLastReadAt() {
    try {
        const n = Number(localStorage.getItem(ALERTS_LAST_READ_KEY));
        return Number.isFinite(n) && n > 0 ? n : 0;
    } catch (e) { return 0; }
}

// EXTRA (UAT final): "marcar como leído" también resetea el contador. Se usa
// el endpoint existente POST /api/activity {all:true}, que es la misma fuente
// del badge; el timestamp local solo ajusta la vista del panel.
export async function markAlertsAsRead() {
    const ok = await activityMarkAllSeen();
    if (!ok) { showToast('No se pudieron marcar las alertas como leídas', 'error'); return; }
    try { localStorage.setItem(ALERTS_LAST_READ_KEY, String(Date.now())); } catch (e) { /* almacenamiento no disponible */ }
    showToast('Alertas marcadas como leídas', 'info');
    loadAlertsPanelPage();
}

// El botón vive en la barra de herramientas del panel de alertas existente:
// no se abre ninguna superficie nueva.
function ensureAlertsMarkReadButton(panel) {
    if (!panel || document.getElementById('alerts-mark-read-btn')) return;
    const toolbar = panel.querySelector('.alerts-panel-toolbar');
    if (!toolbar) return;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.id = 'alerts-mark-read-btn';
    btn.className = 'btn btn-secondary btn-sm ml-auto';
    btn.textContent = 'Marcar como leído';
    btn.title = 'Marca como leídas las alertas visibles solo en este navegador';
    btn.setAttribute('aria-label', 'Marcar alertas como leídas en este navegador');
    btn.addEventListener('click', markAlertsAsRead);
    toolbar.appendChild(btn);
}

export function openAlertsPanel(triggerId) {
    const panel = document.getElementById('alerts-panel-modal');
    const btn = document.getElementById('btn-alertas');
    if (!panel || !btn) return;

    // Store the trigger element to return focus later.
    // MED-01 (code review): el trigger real gana. openContactAlerts() pasa el
    // id de su boton 🔔 para que closeAlertsPanel() le devuelva el foco; sin
    // esto, openAlertsPanel() pisaba el trigger con el boton global
    // #btn-alertas y el foco nunca volvia al boton del contacto.
    panel.dataset.triggerId = triggerId || btn.id;

    panel.classList.remove('hidden');
    bindDialogClose('alerts-panel-modal', handleAlertsPanelClose);
    ensureAlertsMarkReadButton(panel);
    if (!panel.open) panel.showModal();

    // Keep the filter chosen in the settings section (22.8-05 R3): the panel
    // opens showing the same filtered view, never wiping it back to "Todos".
    const filterSelect = document.getElementById('alerts-type-filter');
    if (filterSelect) filterSelect.value = alertsPanelFilter;

    // Load first page
    alertsPanelOffset = 0;
    loadAlertsPanelPage(0);

    // Focus the close button; showModal() already confines Tab to the dialog.
    const closeBtn = panel.querySelector('[data-action="act_124"]');
    if (closeBtn) closeBtn.focus();
}

export function closeAlertsPanel() {
    const panel = document.getElementById('alerts-panel-modal');
    if (panel && panel.open) panel.close();
}

function handleAlertsPanelClose() {
    const panel = document.getElementById('alerts-panel-modal');
    if (!panel) return;
    panel.classList.add('hidden');

    // G5: a contact-scoped view is transient; closing returns to the global
    // log and restores the generic title.
    alertsPanelUserId = null;
    const title = document.getElementById('alerts-panel-modal-title');
    if (title) title.textContent = 'Alertas';

    // Focus returns to the real trigger (global bell or the contact's bell).
    const triggerId = panel.dataset.triggerId;
    if (triggerId) {
        const trigger = document.getElementById(triggerId);
        if (trigger) trigger.focus();
    }
}

// G5: notification bell on the contact card. Opens the existing floating
// alerts panel scoped to that contact: the log's actor user_id matches the
// contact's remote_user_id, so the frontend filters the entries the log
// already exposes. No new backend route, no fabricated data.
export function openContactAlerts(remoteUserId, btn) {
    // LOW-04 (code review): sin remote_user_id no hay log scoped que mostrar;
    // cortocircuitar en vez de abrir el panel con un filtro vacio que pisa la
    // vista global con titulo de contacto.
    if (!remoteUserId) {
        console.warn('Contacto sin remote_user_id; no se abre el panel de alertas');
        return;
    }
    if (btn) {
        const card = btn ? btn.closest('.contact-card, .connection-card') : null;
        const nameInput = card ? card.querySelector('.contact-name-input') : null;
        const name = nameInput ? nameInput.value : 'contacto';
        const title = document.getElementById('alerts-panel-modal-title');
        // The title is swapped after openAlertsPanel() re-renders the static
        // header; opening scoped also resets the shared type filter so a stale
        // category does not obscure the contact's slice.
        alertsPanelFilter = '';
        const panelSelect = document.getElementById('alerts-type-filter');
        const settingsSelect = document.getElementById('settings-alerts-filter');
        if (panelSelect && panelSelect.value !== '') panelSelect.value = '';
        if (settingsSelect && settingsSelect.value !== '') settingsSelect.value = '';
        // MED-01: el trigger real es el boton 🔔 de esta tarjeta (id unico por
        // contacto en el template) — se pasa a openAlertsPanel() para que
        // closeAlertsPanel() le devuelva el foco a ESTE boton.
        alertsPanelUserId = remoteUserId;
        openAlertsPanel(btn.id);
        if (title) title.textContent = `Actividad de ${name}`;
    }
}

// 23.17.1 (bug 3): el badge y el panel vuelven a leer la MISMA fuente.
// E-4 (2853592) dejó el panel alimentado por un array en memoria que solo se
// llena con toasts de la sesión; al recargar, el contador de /api/activity
// seguía mostrando no leídas pero el panel estaba vacío. No se reintroduce el
// panel del parking ni `/api/invites/*`: es el feed de actividad legítimo que
// el propio plan 07 mandó conservar.
const ALERTS_PAGE_SIZE = 200;

export async function loadAlertsPanelPage() {
    const list = document.getElementById('alerts-panel-list');
    if (!list) return;

    let url = `/api/activity?limit=${ALERTS_PAGE_SIZE}&offset=0`;
    if (alertsPanelFilter) url += `&type=${encodeURIComponent(alertsPanelFilter)}`;
    if (alertsPanelUserId != null) url += `&user_id=${encodeURIComponent(alertsPanelUserId)}`;

    list.innerHTML = renderSkeletonList(5);
    try {
        const resp = await apiRaw(url);
        if (!resp || !resp.ok) throw new Error('HTTP ' + (resp ? resp.status : 'sin respuesta'));
        const data = await resp.json().catch(() => ({}));
        const all = Array.isArray(data.activities) ? data.activities : [];
        const activities = alertsPanelUserId != null
            ? all.filter(a => Number(a.user_id) === Number(alertsPanelUserId))
            : all;
        // EXTRA1: el corte local solo quita el resaltado de "nueva" a las
        // entradas anteriores al último "Marcar como leído". No cambia el
        // contador del backend ni borra entradas: es estado del navegador.
        const lastRead = alertsLastReadAt();
        let locallyRead = 0;
        const shownActivities = activities.map(a => {
            const t = a && a.created_at ? Date.parse(a.created_at) : NaN;
            if (lastRead && !Number.isNaN(t) && t <= lastRead) {
                locallyRead++;
                return { ...a, is_new: false };
            }
            return a;
        });
        list.innerHTML = shownActivities.length
            ? shownActivities.map(activityAlertHtml).join('')
            : alertsEmptyHtml(alertsPanelUserId != null, alertsPanelOffset === 0);
        const info = document.getElementById('alerts-panel-page-info');
        if (info) {
            info.textContent = alertsPageInfoLabel(shownActivities.length, all.length)
                + (locallyRead ? ` · ${locallyRead} marcada(s) aquí` : '');
        }
        // El contador global sigue siendo /api/activity; refrescarlo aquí
        // mantiene el número y las entradas visibles en sincronía.
        updateActivityBadge((data && data.unread) || 0);
    } catch (e) {
        console.warn('[loadAlertsPanelPage]', e);
        list.innerHTML = renderEmptyState({
            message: 'No se pudieron cargar las alertas',
            hint: 'Comprueba la conexión y vuelve a intentarlo.',
            action: { variant: 'outline', dataAction: 'alerts-retry', text: 'Reintentar' },
        });
    }
}

export function applyAlertsFilter() {
    const filterSelect = document.getElementById('alerts-type-filter');
    if (!filterSelect) return;
    
    alertsPanelFilter = filterSelect.value;
    alertsPanelOffset = 0;
    loadAlertsPanelPage(0);
}

// 22.8-05 R3: single filter state shared by the floating panel select and the
// settings section select. Both selects must stay in sync; the global unread
// badge is NOT touched (the counter belongs to the whole log, see
// nav.spec.ts:21).
export function changeAlertsFilter(value) {
    alertsPanelFilter = value || '';
    alertsPanelOffset = 0;
    const panelSelect = document.getElementById('alerts-type-filter');
    const settingsSelect = document.getElementById('settings-alerts-filter');
    if (panelSelect && panelSelect.value !== alertsPanelFilter) panelSelect.value = alertsPanelFilter;
    if (settingsSelect && settingsSelect.value !== alertsPanelFilter) settingsSelect.value = alertsPanelFilter;
    const panel = document.getElementById('alerts-panel-modal');
    if (panel && !panel.classList.contains('hidden')) {
        loadAlertsPanelPage(0);
    }
}

// FileBrowserModal — async folder picker dialog
export const FileBrowserModal = {
    _resolve: null,
    _overlay: null,
    _triggerId: null,
    _currentPath: '',

    show(initialPath = '') {
        return new Promise((resolve) => {
            this._resolve = resolve;
            this.hide();

            const active = document.activeElement;
            if (active && active.id) this._triggerId = active.id;
            else this._triggerId = null;

            this._overlay = document.createElement('div');
            this._overlay.className = 'modal active';
            this._overlay.style.zIndex = '250';
            this._overlay.setAttribute('role', 'dialog');
            this._overlay.setAttribute('aria-modal', 'true');
            this._overlay.setAttribute('aria-labelledby', 'browse-title');

            this._overlay.innerHTML = `
                <div class="modal-content" style="max-width:500px;max-height:70vh;display:flex;flex-direction:column;">
                    <h3 id="browse-title">Seleccionar carpeta</h3>
                    <div class="browse-breadcrumb" id="browse-breadcrumb" style="font-size:var(--fs-sm);color:var(--text-secondary);margin:var(--space-2) 0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;"></div>
                    <div id="browse-list" style="flex:1;overflow-y:auto;min-height:200px;max-height:400px;border:1px solid var(--border);border-radius:var(--radius);padding:var(--space-1);"></div>
                    <div class="modal-actions" style="margin-top:var(--space-3);">
                        <button class="btn btn-secondary" data-action="cancel">Cancelar</button>
                        <button class="btn btn-primary" data-action="select" disabled>Seleccionar</button>
                    </div>
                </div>
            `;
            this._overlay.appendChild(this._overlay.querySelector('.modal-content'));

            const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');
            const selectBtn = this._overlay.querySelector('[data-action="select"]');
            cancelBtn.addEventListener('click', () => this.hide(null));
            selectBtn.addEventListener('click', () => this.hide(this._currentPath));
            this._overlay.addEventListener('click', (e) => {
                if (e.target === this._overlay) this.hide(null);
            });

            document.body.appendChild(this._overlay);
            trapFocus(this._overlay);

            this._loadBrowse(initialPath || '');
        });
    },

    async _loadBrowse(path) {
        const list = this._overlay.querySelector('#browse-list');
        const breadcrumb = this._overlay.querySelector('#browse-breadcrumb');
        const selectBtn = this._overlay.querySelector('[data-action="select"]');
        list.innerHTML = '<p style="color:var(--text-secondary);padding:var(--space-2);">Cargando...</p>';

        try {
            const url = path ? `/api/browse?path=${encodeURIComponent(path)}` : '/api/browse';
            const resp = await apiRaw(url);
            if (!resp.ok) throw new Error('browse failed');
            const data = await resp.json();
            this._currentPath = data.path;
            breadcrumb.textContent = data.path;

            let html = '';
            if (data.parent) {
                html += `<div class="browse-item" data-path="${escapeHtml(data.parent)}" style="padding:var(--space-2);cursor:pointer;border-radius:var(--radius);display:flex;align-items:center;gap:var(--space-2);">
                    <span style="opacity:0.5;">📂</span><span>...</span>
                </div>`;
            }
            for (const dir of (data.directories || [])) {
                html += `<div class="browse-item" data-path="${escapeHtml(dir.path)}" style="padding:var(--space-2);cursor:pointer;border-radius:var(--radius);display:flex;align-items:center;gap:var(--space-2);">
                    <span style="opacity:0.5;">📁</span><span>${escapeHtml(dir.name)}</span>
                </div>`;
            }
            if (!data.directories || data.directories.length === 0) {
                html = renderEmptyState({ message: 'Sin subcarpetas', hint: 'Puedes seleccionar esta carpeta aunque no tenga subcarpetas.' });
            }
            list.innerHTML = html;

            selectBtn.disabled = false;

            list.querySelectorAll('.browse-item').forEach(item => {
                item.addEventListener('click', () => {
                    this._loadBrowse(item.dataset.path);
                });
                item.addEventListener('dblclick', () => {
                    this._currentPath = item.dataset.path;
                    this.hide(item.dataset.path);
                });
                item.addEventListener('mouseenter', () => item.style.background = 'var(--surface)');
                item.addEventListener('mouseleave', () => item.style.background = '');
            });
        } catch (e) {
            list.innerHTML = renderEmptyState({ message: 'Error al cargar la carpeta', hint: escapeHtml(e.message || 'Error inesperado.'), action: { variant: 'outline', onclick: 'void 0', text: 'Reintentar' } });
            // Local retry binding: the browser modal instance is not global (T-23.1-13).
            const retryBtn = list.querySelector('.empty-state-action button');
            if (retryBtn) retryBtn.onclick = () => this._loadBrowse(path);
        }
    },

    hide(result) {
        if (this._overlay) {
            releaseFocusTrap(this._overlay);
            this._overlay.classList.remove('active');
            const overlay = this._overlay;
            setTimeout(() => overlay.remove(), 150);
            this._overlay = null;
        }
        if (this._triggerId) {
            const trigger = document.getElementById(this._triggerId);
            if (trigger) trigger.focus();
            this._triggerId = null;
        }
        if (this._resolve) {
            this._resolve(result !== undefined ? result : null);
            this._resolve = null;
        }
    }
};
