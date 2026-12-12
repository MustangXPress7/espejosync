// D-24.10-03 (tracer): server dashboard/panel state helpers moved out of
// app.js, following the dependency-bag pattern of app-tabs.js (24.10-01) and
// app-modals.js (24.10-02). renderServerDashboardState stays pure DOM; the
// other functions read app.js-owned state (serverMode/serverModeKnown) or
// trigger app.js's loadServerDashboard, so they take an explicit dependency
// bag at call time and this module never imports app.js (no cycle). app.js
// keeps only coordination: a serverDashboardDeps() bag + thin delegating
// wrappers for the functions loadServerDashboard/updateServerModeUI call
// sites still use, and a direct import under its original name for the pure
// renderer. The moved bodies live only here (INV-18): no duplicate logic
// and no empty wrapper stubs. esbuild inlines this module into app.js's
// bundle, so window.* / data-action contracts are unchanged.
//
// decideJoinMode is NOT here: it was already extracted earlier to
// join-mode-check.js (imported by app.js) and is not duplicated.
//
// Threat T-24.10-03 (elevation of privilege): the operator/custodian-only
// panel gate is preserved exactly — serverPanelAllowed requires
// serverMode === true and document.body.dataset.serverMode !== 'off', and
// serverPanelForbidden is the same B7 condition app.js used before the move.
// Do not weaken either predicate when editing this module.

/**
 * Paint the server-mode surfaces (badge, dashboard blocks, revert section,
 * mode toggle) from the resolved serverMode, request the management panel
 * load when it is not painted yet, and toggle client-only surfaces.
 * @param {{getServerMode?: () => boolean,
 *          loadServerDashboard?: () => void}} deps
 */
export function updateServerModeUI(deps = {}) {
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
    const badge = document.getElementById('server-mode-badge');
    const dashboardServer = document.getElementById('dashboard-server-mode');
    const configPlaceholder = document.getElementById('server-config-placeholder');
    const dashboardNormal = document.querySelector('[data-tab-content="dashboard"] .dash-columns');
    const revertSection = document.getElementById('server-revert-section');
    const toggle = document.getElementById('server-mode-toggle');
    const mgmt = document.getElementById('dashboard-server-mgmt');

    if (serverMode) {
        if (badge) badge.classList.remove('hidden');
        if (dashboardServer) dashboardServer.classList.remove('hidden');
        if (configPlaceholder) configPlaceholder.classList.remove('hidden');
        if (dashboardNormal) dashboardNormal.classList.add('hidden');
        if (revertSection) revertSection.classList.remove('hidden');
        if (toggle) toggle.checked = true;
        // 23.1-02 (D-04): la visibilidad de #dashboard-server-mgmt la decide
        // loadServerDashboard (loading -> datos/empty -> error+reintento), asi
        // que aquí no se fuerza show antes de cargar; solo se dispara la carga
        // si el panel aún no está pintado.
        const mgmtLoaded = mgmt && !mgmt.classList.contains('hidden');
        if (!mgmtLoaded && deps.loadServerDashboard) deps.loadServerDashboard();
    } else {
        if (badge) badge.classList.add('hidden');
        if (dashboardServer) dashboardServer.classList.add('hidden');
        if (configPlaceholder) configPlaceholder.classList.add('hidden');
        if (dashboardNormal) dashboardNormal.classList.remove('hidden');
        if (revertSection) revertSection.classList.add('hidden');
        if (toggle) toggle.checked = false;
        // 23.1-02: en modo cliente el bloque de gestión del servidor queda oculto.
        if (mgmt) mgmt.classList.add('hidden');
    }
    toggleClientSurfaces(deps);
}

// 23-Servidor: hide client-only surfaces when in server mode
/**
 * Hide every `[data-client-surface]` element (with aria-hidden) in server
 * mode; restore them otherwise.
 * @param {{getServerMode?: () => boolean}} deps
 */
export function toggleClientSurfaces(deps = {}) {
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
    const surfaces = document.querySelectorAll('[data-client-surface]');
    surfaces.forEach(el => {
        if (serverMode) {
            el.classList.add('hidden');
            el.setAttribute('aria-hidden', 'true');
        } else {
            el.classList.remove('hidden');
            el.removeAttribute('aria-hidden');
        }
    });
}

// 23.1-02 (D-04): estados visuales del panel de gestión del servidor.
// 'loading' | 'ready' | 'error' — qué bloque se pinta dentro de
// #dashboard-server-mgmt; la visibilidad del bloque la decide loadServerDashboard.
export function renderServerDashboardState(state, errorMessage) {
    const loading = document.getElementById('servidor-loading');
    const errorBox = document.getElementById('servidor-error');
    const errorText = document.getElementById('servidor-error-text');
    const uptime = document.getElementById('servidor-uptime');
    const integrity = document.getElementById('servidor-integrity');
    const placeholder = document.getElementById('servidor-placeholder');
    const actions = document.getElementById('servidor-actions');
    const show = (el, visible) => { if (el) el.style.display = visible ? '' : 'none'; };

    show(loading, state === 'loading');
    show(errorBox, state === 'error');
    if (state === 'error' && errorText) {
        errorText.textContent = errorMessage || 'No se pudo cargar el estado del servidor.';
    }
    if (state !== 'ready') {
        // Sin datos pintados no se muestran filas con placeholder "-----".
        show(uptime, false);
        show(integrity, false);
        show(placeholder, false);
    } else {
        // En 'ready' integridad y placeholder los decide loadServerDashboard
        // según los datos recibidos; solo se muestran las filas fijas.
        show(uptime, true);
    }
    show(actions, state !== 'loading');
}

/**
 * B7 gate (T-24.10-03): the server panel belongs only to a custodian node.
 * `dataset.serverMode` is the truth published by syncServerMode; before the
 * role is resolved (serverModeKnown false, dataset not 'off') the panel is
 * not forbidden yet — but it is not allowed either (see serverPanelAllowed).
 * @param {{getServerMode?: () => boolean, getServerModeKnown?: () => boolean}} deps
 */
export function serverPanelForbidden(deps = {}) {
    const serverModeKnown = deps.getServerModeKnown ? deps.getServerModeKnown() : false;
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
    return document.body.dataset.serverMode === 'off' || (serverModeKnown && !serverMode);
}

/**
 * B7 gate (T-24.10-03): only a resolved custodian (serverMode === true,
 * dataset not 'off') may see the panel. A non-operator/non-custodian node
 * never satisfies this — the panel stays hidden and its data is not loaded.
 * @param {{getServerMode?: () => boolean}} deps
 */
export function serverPanelAllowed(deps = {}) {
    const serverMode = deps.getServerMode ? deps.getServerMode() : false;
    return serverMode === true && document.body.dataset.serverMode !== 'off';
}
