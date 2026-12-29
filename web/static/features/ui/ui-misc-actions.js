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
import { extensionRulesControlHtml, openExtensionRulesScanModal } from '../projects/extension-rules-settings.js';
import { renderEmptyState, renderSkeletonList, formatLastChecked } from '../../ui/render-helpers.js';
import { PRESENCE_WINDOW_MS } from '../server/connections-source.js';
// 25.4-02: single presence threshold, re-exported for consumers that need the
// same real evidence window without duplicating the constant.
export { PRESENCE_WINDOW_MS };
import { updateActivityBadge } from '../projects/projects-dashboard.js';
import { activityAlertHtml, alertsPageInfoLabel, alertsEmptyHtml, expiredParkingAlertHtml } from '../sync/alerts-view.js';
import { bindDialogClose, openAccountWindow, closeMobileUserMenu, toggleMobileUserMenu, closeFirstRunWizard, wizardShowStep, showCreateProjectModal } from './app-modals.js';
import { showJoinProjectModal } from '../server/server-actions.js';
import { t, setLang, applyI18n, getLang, translateError, getLocale } from '../../lib/i18n.js';
import { getTheme, setTheme } from '../../lib/theme.js';

function actionEl(ev){const t=ev&&ev.target;return t&&t.closest?t.closest('[data-action]'):null;}

export function initUiMiscActions(){
  delegateActions(new Map([
    ['act_1',()=>{ openAccountWindow(); }],
    ['act_11',()=>openAlertsPanel()],
    ['act_14',()=>{ openAccountWindow(); }], // compat alias: open account window (name focus)
    ['act_140',()=>{ openAccountWindow(); }],
    ['act_22',(ev)=>{const el=actionEl(ev);setSyncToastSilencedToggle(el?el.checked:false);}],
    ['act_23',(ev)=>copyIdentityToken(ev)],
    ['act_25',(ev)=>{const el=actionEl(ev);changeAlertsFilter(el?el.value:'');}],
    ['act_51',()=>resetInstance()],
    ['act_59',()=>activityMarkAllSeen()],
    ['act_74',()=>closeMobileUserMenu()],
    ['act_75',()=>updateProfile()],
    ['act_124',()=>closeAlertsPanel()],
    ['act_autostart_toggle',(ev)=>{const el=actionEl(ev);setAutostartToggle(el?el.checked:false);}],
    ['act_update_check',()=>checkForUpdatesUI()],
    ['act_autosync_interval_change',(ev)=>{const el=actionEl(ev);setAutoSyncInterval(parseInt(el?el.value:'',10));}],
    ['act_language_change',(ev)=>{const el=actionEl(ev);setLanguageSetting(el?el.value:'es');}],
    ['act_theme_change',(ev)=>{const el=actionEl(ev);setThemeSetting(el?el.value:'system');}],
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
    ['act_wizard_close',()=>{ closeFirstRunWizard(); }],
    ['act_wizard_role_owner',()=>{ wizardShowStep('2-owner'); }],
    ['act_wizard_role_collaborator',()=>{ wizardShowStep('2-collaborator'); }],
    ['act_wizard_server_continue',()=>{ wizardShowStep('3'); }],
    ['act_wizard_owner_create',()=>{ closeFirstRunWizard(); showCreateProjectModal(); }],
    ['act_wizard_owner_skip',()=>{ wizardShowStep('3'); }],
    ['act_wizard_skip_to_3',()=>{ wizardShowStep('3'); }],
    ['act_wizard_collaborator_join',()=>{ closeFirstRunWizard(); showJoinProjectModal(); }],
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
    const nameEl = document.getElementById('account-name');
    const name = nameEl ? nameEl.value.trim() : '';
    if (!name) return;
    try {
        const resp = await apiRaw('/api/user/profile/update', {
            method: 'PUT',
            body: JSON.stringify({ display_name: name }),
        });
        if (resp.ok) {
            currentUser.display_name = name;
            updateUserDisplay();
            const menuName = document.getElementById('mobile-user-menu-name');
            if (menuName) menuName.textContent = name;
            closeMobileUserMenu();
        }
    } catch (e) {}
}

// 25.5-02 (D-25.5-11): identity card deleted; token/name now live in the single
// account window. fetchIdentity() remains the canonical DID source.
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

// D-31: the credential is copied from the input value through the single
// canonical copier. No direct clipboard API and no token in a toast.
export async function copyIdentityToken(ev) {
    // CR-01: resolve the clicked button's own field first, then the single
    // surviving #identity-token, then the identity endpoint. Keeps copy honest
    // on a fresh session (INV-12/13). 25.5-02: profile-identity-token removed.
    const group = ev && ev.target && ev.target.closest ? ev.target.closest('.form-group, .net-status-detail') : null;
    const sibling = group && group.querySelector('input[id$="-identity-token"], #identity-token');
    const candidates = [sibling, document.getElementById('identity-token')];
    let token = '';
    for (const candidate of candidates) {
        if (candidate && candidate.value) { token = candidate.value; break; }
    }
    if (!token) token = ((await fetchIdentity()) || {}).user_id || '';
    if (!token) { showToast(t('settings.profile_identity_token_unavailable'), 'warning'); return; }
    copyToClipboard(token)
        .then(() => showToast(t('settings.profile_identity_token_copied'), 'success'))
        .catch(() => showToast(t('settings.profile_identity_token_copy_error'), 'error'));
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
            showToast(t('settings.sync_toast_pref_error'), 'error');
        }
    } catch (e) {
        console.error('[setSyncToastSilencedToggle]', e);
        showToast(t('settings.sync_toast_pref_error'), 'error');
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
            if (hint) hint.textContent = t('settings.autostart_unavailable');
            return;
        }
        const data = await resp.json();
        toggle.disabled = false;
        toggle.checked = data.enabled === true;
        if (hint) {
            hint.textContent = data.enabled
                ? t('settings.autostart_enabled_hint')
                : t('settings.autostart_disabled_hint');
        }
    } catch (e) {
        console.error('[loadAutostartSetting]', e);
        toggle.checked = false;
        toggle.disabled = true;
        if (hint) hint.textContent = t('settings.autostart_query_error');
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
        showToast(enabled ? t('settings.autostart_enabled') : t('settings.autostart_disabled'), 'info');
    } catch (e) {
        console.error('[setAutostartToggle]', e);
        // Revert the browser's optimistic tick and keep the reason visible.
        if (toggle) toggle.checked = !enabled;
        showToast(t('settings.autostart_save_error'), 'error');
    }
}

function ensureAutoSyncPresetOption(select, seconds) {
    if (!select || !Number.isFinite(seconds)) return;
    const value = String(Math.trunc(seconds));
    const exists = Array.from(select.options || []).some((opt) => opt.value === value);
    if (exists) return;
    const opt = document.createElement('option');
    opt.value = value;
    opt.textContent = `${value}s (actual)`;
    opt.dataset.custom = '1';
    select.appendChild(opt);
}

// Rendimiento del auto-sync: carga y guarda el intervalo (segundos) en settings.
export async function loadAutoSyncIntervalSetting() {
    const select = document.getElementById('autosync-interval-select');
    const valueEl = document.getElementById('autosync-interval-value');
    const measurementEl = document.getElementById('autosync-interval-measurement');
    if (!select || !valueEl) return;
    try {
        const resp = await apiRaw('/api/settings/autosync-interval');
        if (!resp.ok) return;
        const data = await resp.json();
        const seconds = Number(data.autosync_interval_seconds) || 30;
        ensureAutoSyncPresetOption(select, seconds);
        select.value = String(Math.trunc(seconds));
        valueEl.textContent = Math.trunc(seconds) + 's';
        if (measurementEl) {
            const ago = data.last_sweep_ago_seconds;
            const next = data.next_sweep_in_seconds;
            if (Number.isFinite(Number(ago)) && Number.isFinite(Number(next))) {
                measurementEl.textContent = t('connection.autosync_interval_measurement', {
                    ago: Math.max(0, Math.trunc(Number(ago))),
                    next: Math.max(0, Math.trunc(Number(next))),
                });
            } else {
                measurementEl.textContent = '';
            }
        }
    } catch (e) {
        console.error('[loadAutoSyncIntervalSetting]', e);
    }
}

export async function setAutoSyncInterval(seconds) {
    const select = document.getElementById('autosync-interval-select');
    const valueEl = document.getElementById('autosync-interval-value');
    try {
        const resp = await apiRaw('/api/settings/autosync-interval', {
            method: 'POST',
            body: JSON.stringify({ seconds }),
        });
        if (!resp.ok) throw new Error('autosync interval POST rejected');
        const data = await resp.json();
        const s = Number(data.autosync_interval_seconds) || seconds;
        if (select) {
            ensureAutoSyncPresetOption(select, s);
            select.value = String(Math.trunc(s));
        }
        if (valueEl) valueEl.textContent = Math.trunc(s) + 's';
        showToast(t('settings.autosync_interval_saved', { seconds: Math.trunc(s) }), 'info');
    } catch (e) {
        console.error('[setAutoSyncInterval]', e);
        showToast(t('settings.autosync_interval_save_error'), 'error');
    }
}

export async function checkForUpdatesUI() {
    const statusEl = document.getElementById('update-check-status');
    const setStatus = (msg) => { if (statusEl) statusEl.textContent = msg || ''; };
    setStatus(t('connection.update_checking'));
    try {
        const resp = await apiRaw('/api/update/check');
        let data = null;
        try { data = await resp.json(); } catch (_) { data = null; }
        // WR-01: honor data.error on ANY status, before available/packaged —
        // a failed check must never render as "no updates available".
        if (data && data.error) {
            setStatus(t('connection.update_check_error', { error: data.error }));
            showToast(t('connection.update_check_error_toast'), 'error');
            return;
        }
        if (!resp.ok) {
            const err = (data && data.error) ? data.error : `HTTP ${resp.status}`;
            setStatus(t('connection.update_check_error', { error: err }));
            showToast(t('connection.update_check_error_toast'), 'error');
            return;
        }
        const current = (data && data.current_version) || '';
        if (data && data.packaged && data.guidance) {
            const msg = data.available
                ? t('connection.update_available_packaged', { version: data.version || '', guidance: data.guidance })
                : t('connection.update_packaged_guidance', { guidance: data.guidance });
            setStatus(msg);
            return;
        }
        if (data && data.available) {
            setStatus(t('connection.update_available', { version: data.version || '', current }));
        } else {
            setStatus(t('connection.update_none', { current }));
        }
    } catch (e) {
        console.error('[checkForUpdatesUI]', e);
        setStatus(t('connection.update_check_error', { error: e?.message || 'network' }));
        showToast(t('connection.update_check_error_toast'), 'error');
    }
}

export function loadLanguageSetting() {
    const select = document.getElementById('ui-language-select');
    const lang = getLang();
    const next = (lang === 'en' || lang === 'es') ? lang : 'es';
    if (select) select.value = next;
}

export function setLanguageSetting(language) {
    const next = language === 'en' ? 'en' : 'es';
    setLang(next, { persistLocal: true });
    applyI18n(document);
    const select = document.getElementById('ui-language-select');
    if (select) select.value = next;
}

export function loadThemeSetting() {
    const select = document.getElementById('ui-theme-select');
    if (select) select.value = getTheme();
}

export function setThemeSetting(theme) {
    const next = setTheme(theme);
    const select = document.getElementById('ui-theme-select');
    if (select) select.value = next;
}

// 23.19-10 (owner): el ajuste «Ámbito del filtro persistente/proyecto» se retira.
// Era redundante: la regla por extensión ya es global y cualquier archivo
// concreto se puede sobreescribir desde el proyecto, así que no hay un ámbito
// que elegir. Queda una sola política, sin control en settings.

// 23.19-10 (Task 1): menú de reglas por extensión para toda la aplicación,
// integrado en la misma sección General del Nodo. Sin pestaña ni modal nuevo.
export function mountAppExtensionRulesSetting() {
    const section = document.getElementById('settings-general');
    if (!section || document.getElementById('app-extension-rules-block')) return;
    // GAP-1 (24.21): solo botón "Reglas de archivos" (scan/global). Se retira la entrada
    // manual legacy (input/select/Añadir/listado) — INV-18 superficie retirada nombrada.
    section.insertAdjacentHTML('beforeend', extensionRulesControlHtml());
    const scanBtn = document.getElementById('app-rule-scan');
    if (scanBtn) {
        scanBtn.addEventListener('click', async () => {
            await openExtensionRulesScanModal({
                api: apiRaw,
                onSaved: () => showToast(t('settings.extension_rules_saved'), 'success'),
                onError: (phase) => showToast(
                    phase === 'none'
                        ? t('settings.extension_rule_scan_none')
                        : t('settings.extension_rule_save_error'),
                    'error'),
            });
        });
    }
}

// 23.2: reset de instancia (reemplaza toggle reversible)
export async function resetInstance() {
    const msg = t('settings.reset_instance_confirm');
    const ok = await ConfirmationModal.show(msg, { title: t('settings.reset_instance_title'), confirmText: t('settings.reset_instance_action'), variant: 'danger', requireInput: 'RESET' });
    if (!ok) return false;
    try {
        const resp = await apiRaw('/api/server/reset', { method: 'POST', body: JSON.stringify({ confirm: 'RESET' }) });
        if (resp.ok) {
            showToast(t('settings.reset_instance_done'), 'success');
            setTimeout(() => { try { location.reload(); } catch (e) {} }, 1500);
        } else {
            showToast(t('settings.reset_instance_error'), 'error');
        }
    } catch (e) {
        console.error('[resetInstance] Error:', e);
        showToast(t('settings.reset_instance_error'), 'error');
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

// 25.4-02 (D-01/D-12, INV-18 named fusion): the D-01 sync chip is the single
// user-facing sync-status indicator. The former reachable/no_signal/never
// status vocabulary is retired here (not merely recoloured): this slot now
// carries only factual last-contact metadata, or stays empty when no real
// last_seen_at was recorded. Presence evidence still feeds D-01 in
// projects-dashboard.js (Sin conexion only for concrete stale dates).
export function renderConnectionPresence(rp) {
    const el = document.getElementById(`conn-presence-remote-${rp.id}`);
    if (!el) return;
    el.className = 'conn-presence conn-presence--meta';
    el.removeAttribute('title');
    el.removeAttribute('aria-label');
    const hasLastSeen = typeof rp.last_seen_at === 'string'
        && rp.last_seen_at !== ''
        && !Number.isNaN(Date.parse(rp.last_seen_at));
    if (!hasLastSeen) {
        el.textContent = '';
        return;
    }
    const rel = formatLastChecked(rp.last_seen_at);
    el.textContent = rel ? `${t('server.last_check')} ${rel}` : '';
}

function formatActivityTime(iso) {
    return new Date(iso).toLocaleString(getLocale(), { day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
}

// 23.17.1-07 (E-4): el feed de actividad consume /api/activity en el dashboard;
// el panel de alertas ya no pagina esa misma fuente. Las acciones demarkSeen
// siguen siendo válidas sobre el feed real.

function getActionLabel(action) {
    return {
        'upload': t('activity.upload'),
        'delete': t('activity.delete'),
        'mkdir': t('activity.mkdir'),
        'move': t('activity.move'),
        'download': t('activity.download'),
        // 22-02/22-03 activity vocabulary (D-12): the widget consumes the
        // existing log, so these actions need Spanish labels, not raw keys.
        'sync_push_started': t('activity.sync_push_started'),
        'sync_push_received': t('activity.sync_push_received'),
        'sync_push_failed': t('activity.sync_push_failed'),
        'sync_pull_started': t('activity.sync_pull_started'),
        'sync_pull_received': t('activity.sync_pull_received'),
        'sync_pull_failed': t('activity.sync_pull_failed'),
        'sync_push_skipped': t('activity.sync_push_skipped'),
        'auto_sync_applied': t('activity.auto_sync_applied'),
        // 22.10-05 (F-18/D-16): background-pull collaborator events need
        // Spanish labels, not raw keys, like the 22-02/22-03 vocabulary.
        'changes_published': t('activity.changes_published'),
        'sync_completed': t('activity.sync_completed'),
        'exclusion_created': t('activity.exclusion_created'),
        'exclusion_reverted': t('activity.exclusion_reverted'),
        'permanent_refusal': t('activity.permanent_refusal'),
        'accepted': t('activity.accepted_change'),
        'rejected': t('activity.rejected_change')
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
    if (!ok) { showToast(t('alerts.mark_read_error'), 'error'); return; }
    try { localStorage.setItem(ALERTS_LAST_READ_KEY, String(Date.now())); } catch (e) { /* almacenamiento no disponible */ }
    showToast(t('alerts.marked_read'), 'info');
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
    btn.textContent = t('alerts.mark_read');
    btn.title = t('alerts.mark_read_title');
    btn.setAttribute('aria-label', t('alerts.mark_read_aria'));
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
    if (title) title.textContent = t('alerts.title');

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
        if (title) title.textContent = t('alerts.activity_of', { name });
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
        // 261215-u5o (PRODUCT deferred-delivery #4): expired parked rows are
        // admitted by parking view=alerts but never reach /api/activity, so
        // the GLOBAL panel merges them (expired only, no actions) above the
        // activity rows. Best-effort: a parking failure still renders
        // activity. The badge below keeps its activity-only source.
        let expiredHtml = '';
        let expiredCount = 0;
        if (alertsPanelUserId == null) {
            try {
                const parkingResp = await apiRaw('/api/parking?view=alerts');
                if (parkingResp && parkingResp.ok) {
                    const parkingData = await parkingResp.json().catch(() => ({}));
                    const entries = Array.isArray(parkingData)
                        ? parkingData
                        : (Array.isArray(parkingData.entries) ? parkingData.entries : []);
                    const expired = entries.filter(en => en && en.state === 'expired');
                    expiredCount = expired.length;
                    expiredHtml = expired.map(expiredParkingAlertHtml).join('');
                } else {
                    console.warn('[loadAlertsPanelPage] parking alerts unavailable', parkingResp && parkingResp.status);
                }
            } catch (pe) {
                console.warn('[loadAlertsPanelPage] parking alerts failed', pe);
            }
        }
        const activityHtml = shownActivities.length ? shownActivities.map(activityAlertHtml).join('') : '';
        list.innerHTML = (expiredHtml + activityHtml)
            || alertsEmptyHtml(alertsPanelUserId != null, alertsPanelOffset === 0);
        const info = document.getElementById('alerts-panel-page-info');
        if (info) {
            info.textContent = alertsPageInfoLabel(shownActivities.length, all.length)
                + (locallyRead ? ' · ' + t('alerts.marked_here', { count: locallyRead }) : '')
                + (expiredCount ? ' · ' + t('alerts.expired_in_custody', { count: expiredCount }) : '');
        }
        // El contador global sigue siendo /api/activity; refrescarlo aquí
        // mantiene el número y las entradas visibles en sincronía.
        updateActivityBadge((data && data.unread) || 0);
    } catch (e) {
        console.warn('[loadAlertsPanelPage]', e);
        list.innerHTML = renderEmptyState({
            message: t('alerts.load_error'),
            hint: t('alerts.load_error_hint'),
            action: { variant: 'outline', dataAction: 'alerts-retry', text: t('common.retry') },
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
