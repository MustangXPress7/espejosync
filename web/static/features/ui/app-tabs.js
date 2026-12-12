// 24.10-01 (tracer): project-tab management + navigation moved out of app.js.
// Pure DOM/tab-state functions stay pure; functions that must reach app.js-owned
// state (currentProject/filesCurrentPath) or app.js loaders take an explicit
// dependency bag at call time so this module never imports app.js (no cycle).
// app.js keeps only coordination: one tabsDeps() bag + thin delegating wrappers;
// the moved bodies live only here (INV-18). esbuild inlines this module into
// app.js's bundle, so window.* / data-action contracts are unchanged.
//
// Tab state is owned here and imported back by app.js as live bindings:
// openTabs/activeTabId are only reassigned by this module, tabStates is only
// mutated in place, so app.js readers always see current values.
export let openTabs = [];       // [{id, type, label, projectId|remoteId}]
export let activeTabId = null;  // 'dashboard' | 'conexion' | projectId | project-remote-<id>
export const tabStates = {};    // { [tabId]: { currentProject, filesCurrentPath, ... } }


// WR-03 (24.10 review) deps contract, applied uniformly in this module:
// required accessors/loaders FAIL FAST (TypeError) before any DOM or tab-state
// mutation; the only optional member is stopPingStatusPolling (guarded at its
// call sites). Production bags (app.js tabsDeps()) are always complete, so
// complete-bag behavior is unchanged.
function requireDeps(deps, names, owner) {
    for (const name of names) {
        if (typeof deps[name] !== 'function') {
            throw new TypeError(`${owner} requires a complete deps bag (missing ${name})`);
        }
    }
}

function isServerMode(deps) {
    return deps.getServerMode ? deps.getServerMode() : deps.serverMode;
}

function requiredLoadersFor(tabId, deps) {
    if (tabId === 'dashboard') {
        const loaders = ['loadDashboard', 'refreshInboxBadge', 'loadParkingInTransitPanel', 'startParkingInTransitPolling'];
        if (isServerMode(deps)) loaders.push('loadPendingInboxPanel', 'startInboxPolling');
        return loaders;
    }
    if (tabId === 'conexion') return ['loadNetwork', 'loadAcercaDe', 'loadIdentityCard', 'loadContacts', 'loadIncomingShares'];
    if (tabId === 'actividad') return [];
    if (tabId.startsWith('project-remote-')) return ['loadRemoteProjectTabData'];
    return ['loadProjectTabData'];
}

function requireServerModeSource(deps, owner) {
    if (typeof deps.getServerMode !== 'function' && !('serverMode' in deps)) {
        throw new TypeError(`${owner} requires a complete deps bag (missing getServerMode/serverMode)`);
    }
}

// 23.17-05 (ARIA tabs decision, in English per repo convention): switchTab only
// swaps the `active` class between [data-tab-content] panels of this same
// document — it never changes a route. The view bar is therefore a tablist
// (role=tablist/tab + aria-selected), NOT <nav aria-label> + aria-current=page.
// The discarded alternative was the navigation pattern, rejected because this
// is an in-place panel switch, no route change.
export function switchTab(tabId, deps = {}) {
    // Validate BEFORE touching tab state or the DOM (WR-03): a partial bag
    // must never leave the UI half-switched.
    requireDeps(deps, ['getCurrentProject', 'setCurrentProject', 'getFilesCurrentPath', 'setFilesCurrentPath', ...requiredLoadersFor(tabId, deps)], 'switchTab');
    if (tabId === 'dashboard') requireServerModeSource(deps, 'switchTab');

    const prevTabId = activeTabId;

    if (prevTabId && tabStates[prevTabId] && prevTabId !== 'dashboard' && prevTabId !== 'conexion') {
        tabStates[prevTabId].currentProject = deps.getCurrentProject();
        tabStates[prevTabId].filesCurrentPath = deps.getFilesCurrentPath();
    }

    // Keep the `hidden` attribute in sync with `active` so the ARIA state and
    // the visual state cannot drift (activity panel starts hidden in the HTML).
    document.querySelectorAll('.tab-content').forEach(el => {
        el.classList.remove('active');
        el.hidden = true;
    });
    document.querySelectorAll('.tab-bar .tab').forEach(el => {
        el.classList.remove('active');
        el.setAttribute('aria-selected', 'false');
    });

    let content = document.querySelector(`[data-tab-content="${tabId}"]`);
    if (!content) {
        // F-22.10-28: los tabs remotos tienen su propia vista (sin arbol local
        // ni acciones de propietario); nunca la vista de proyecto local.
        content = tabId.startsWith('project-remote-')
            ? createRemoteProjectTabContent(tabId)
            : createProjectTabContent(tabId);
    }
    if (content) {
        content.classList.add('active');
        content.hidden = false;
    }

    const tabBtn = document.querySelector(`.tab-bar .tab[data-tab="${tabId}"]`);
    if (tabBtn) {
        tabBtn.classList.add('active');
        tabBtn.setAttribute('aria-selected', 'true');
    }

    // Stop ping polling when leaving a project tab
    if (prevTabId && prevTabId.startsWith('project-') && (!tabId.startsWith('project-'))) {
        if (deps.stopPingStatusPolling) deps.stopPingStatusPolling();
    }

    activeTabId = tabId;

    if (tabStates[tabId]) {
        deps.setCurrentProject(tabStates[tabId].currentProject);
        deps.setFilesCurrentPath(tabStates[tabId].filesCurrentPath);
    } else {
        deps.setCurrentProject(null);
        deps.setFilesCurrentPath('/');
    }

    loadTabData(tabId, deps);
    saveTabs();
}

export function loadTabData(tabId, deps = {}) {
    // Fail fast before invoking any loader (WR-03), so a partial bag cannot
    // run half the branch's loaders and then throw.
    requireDeps(deps, requiredLoadersFor(tabId, deps), 'loadTabData');
    if (tabId === 'dashboard') requireServerModeSource(deps, 'loadTabData');

    if (tabId === 'dashboard') {
        // 23.1-02: loadDashboard dispara loadServerDashboard cuando serverMode,
        // evitando la carga doble de antes (aquí + dentro de loadDashboard).
        deps.loadDashboard();
        deps.refreshInboxBadge();
        deps.loadParkingInTransitPanel();
        deps.startParkingInTransitPolling();
        // 23.8-05: en modo servidor el panel del inbox se refresca al entrar al
        // dashboard (el polling vive detrás de inboxPollingStarted, sin duplicar).
        if (isServerMode(deps)) {
            deps.loadPendingInboxPanel();
            deps.startInboxPolling();
        }
    } else if (tabId === 'conexion') {
        deps.loadNetwork();
        // 22.8-05: sections with live backend data (R10 version/build, R11 identity).
        deps.loadAcercaDe();
        deps.loadIdentityCard();
        // 22.10-03: Conexiones is the single contact surface — repaint cards
        // and pending shares on every entry.
        deps.loadContacts();
        deps.loadIncomingShares().catch(() => {});
    } else if (tabId === 'actividad') {
        // 23.17.1-07 (E-4): la pestaña no vuelve a consultar /api/activity;
        // las alertas se ven en el único panel del bus.
    } else if (tabId.startsWith('project-remote-')) {
        // F-22.10-28: datos desde /api/remote-projects por id remoto, NUNCA
        // /api/projects?id= (colision de ids con proyectos locales).
        deps.loadRemoteProjectTabData(tabId);
    } else {
        deps.loadProjectTabData(tabId);
    }
}

// 23.19-06 (D-07): the rule chips module is loaded as a separate bundle by
// index.html; app.js only invokes its window bridge, never imports a second
// copy of the module.
export function loadProjectExtensionRules(tabId) {
    // 23.19-fix: the chips now live inside the merged «Reglas» window, not in
    // the project sidebar. The container is shared by every tab and is
    // reinitialised for the active project each time the window opens.
    const container = document.getElementById('rules-extension-content');
    if (!container || typeof window === 'undefined' || typeof window.initProjectDetailRules !== 'function') return;
    const projectId = parseInt(String(tabId).replace('project-', ''), 10);
    if (!Number.isFinite(projectId)) return;
    window.initProjectDetailRules(projectId, container);
}

export function createProjectTabContent(tabId) {
    const container = document.getElementById('main-content');
    if (!container) return null;

    const projectId = tabId && tabId.startsWith('project-') ? parseInt(tabId.replace('project-', ''), 10) : null;
    const project = (projectId && typeof store !== 'undefined' && Array.isArray(store.projects))
        ? store.projects.find(p => p.id === projectId)
        : null;

    const div = document.createElement('div');
    div.className = 'tab-content';
    div.dataset.tabContent = tabId;
    div.id = `tab-content-${tabId}`;
    // 23.17-05: dynamic project panels join the same ARIA tab pattern. The id
    // is namespaced by tabId, so two open projects never collide.
    div.setAttribute('role', 'tabpanel');
    div.setAttribute('aria-labelledby', `tab-${tabId}`);
    div.setAttribute('tabindex', '0');
    // 22.8-03 R6: dos columnas. La izquierda es el explorador (ficheros,
    // acciones en lote en su propia toolbar); la derecha es la sidebar que
    // aloja a los miembros (R6: ya no viven en un modal) y el acceso a
    // "Cambios" (el antiguo Sentenciador, que la onda 22.8-04 convierte en
    // modal). La barra de acciones de fichero sube a `.explorer-toolbar`.
    div.innerHTML = `
        <div class="project-detail-layout">
            <div class="pd-explorer">
                <div style="background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:8px 10px;margin-bottom:8px;">
                    <div style="display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin-bottom:4px;">
                        <h2 id="pd-name-${tabId}" style="margin:0;font-size:var(--fs-lg);"></h2>
                        <span style="display:inline-flex;gap:4px;align-items:center;">
                            <button class="btn btn-warning btn-sm" id="pd-btn-lock-${tabId}" data-lock-project="${project ? project.id : ''}" role="switch" aria-checked="false" onclick="lockProject(undefined, this)" title="Bloquear hasta sincronizar" style="padding:2px 8px;">🔒 Bloquear</button>
                            <button class="btn btn-warning btn-sm" id="pd-btn-force-sync-${tabId}" onclick="forceSyncProject()" title="Enviar cambios" style="padding:2px 8px;">Enviar</button>
                            <div style="display:flex;align-items:center;gap:var(--space-2);" title="Enviar o quitar del servidor">
                                <button role="switch" aria-checked="false" class="dash-host-toggle dash-send-accent" id="pd-btn-send-server-${tabId}" data-send-server-project="${project ? project.id : ''}" data-locked="false" title="Enviar/Quitar del servidor" style="display:none;width:44px;height:24px;border-radius:12px;border:none;cursor:pointer;position:relative;padding:0;transition:background .2s;flex-shrink:0;"><span class="pd-server-switch-knob" style="position:absolute;top:2px;left:2px;width:20px;height:20px;border-radius:50%;background:#fff;transition:left .2s;box-shadow:0 1px 2px rgba(0,0,0,.3);"></span></button>
                                <span id="pd-send-server-label-${tabId}" style="font-size:var(--fs-xs);color:var(--text-secondary);white-space:nowrap;display:none;">Servidor</span>
                            </div>
                        </span>
                        <span style="margin-left:auto;display:inline-flex;gap:4px;align-items:center;">
                            <button class="btn btn-danger btn-sm" id="pd-btn-delete-${tabId}" onclick="deleteProject()" style="padding:2px 8px;">Eliminar</button>
                        </span>
                    </div>
                    <div id="pd-meta-${tabId}" style="font-size:var(--fs-xs);color:var(--text-secondary);display:flex;flex-wrap:wrap;gap:var(--space-2);align-items:center;">
                        <span id="pd-desc-${tabId}"></span>
                    </div>
                    <div id="pd-storage-${tabId}" class="flex items-center gap-2" style="font-size:var(--fs-xs);color:var(--text-secondary);margin-top:2px;"></div>
                </div>
                <h3>Archivos</h3>
                <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:8px;">
                    <span id="pd-breadcrumb-${tabId}" style="display:inline-flex;gap:4px;align-items:center;"></span>
                    <span style="margin-left:auto;display:flex;gap:6px;flex-wrap:wrap;align-items:center;background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:4px 6px;">
                        <span style="font-size:var(--fs-xs);color:var(--text-secondary);font-weight:600;text-transform:uppercase;letter-spacing:0.04em;">Opciones</span>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-exclusions-${tabId}" onclick="showExclusionsWindow()" style="padding:2px 8px;">Exclusiones</button>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-trash-${tabId}" onclick="showTrashWindow()" style="padding:2px 8px;">Papelera</button>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-persistent-${tabId}" onclick="showPersistentPanel(true)" style="padding:2px 8px;">Reglas</button>
                    </span>
                </div>
                <div class="explorer-toolbar" id="pd-explorer-toolbar-${tabId}" style="margin-bottom:8px;">
                    <div class="bulk-action-bar hidden" id="pd-bulk-bar-${tabId}" aria-label="Acciones en lote">
                        <div class="bulk-search" style="display:flex;align-items:center;gap:var(--space-2);">
                            <input type="text" class="bulk-search-input" id="pd-bulk-search-${tabId}" placeholder="Buscar en la selección" aria-label="Buscar entre los archivos seleccionados" autocomplete="off" data-bulk-search="1" data-tab-id="${tabId}">
                            <span class="bulk-search-count" id="pd-bulk-search-count-${tabId}" style="font-size:var(--fs-sm);color:var(--text-secondary);white-space:nowrap;"></span>
                        </div>
                        <span class="bulk-count" id="pd-bulk-count-${tabId}">0 seleccionados</span>
                        <div class="bulk-actions">
                            <button class="btn btn-secondary btn-sm" data-action="files-bulk-edit" data-tab-id="${tabId}">Editar</button>
                            <button class="btn btn-danger btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="delete">Eliminar</button>
                            <button class="btn btn-primary btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="persistent">Persistente</button>
                            <button class="btn btn-secondary btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="project_file">Proyecto</button>
                        </div>
                    </div>
                </div>
                <!-- Drop zone retirado: la gestión de archivos se hace desde la carpeta de sync -->
                <div class="file-drop-overlay hidden" id="pd-drop-overlay-${tabId}">Suelta los archivos</div>
                <table class="table"><thead><tr><th><input type="checkbox" id="pd-check-all-${tabId}" data-action="files-toggle-select-all" data-tab-id="${tabId}" aria-label="Seleccionar todos"></th><th>Nombre</th><th>Tipo</th><th>Tamaño</th><th>Fecha</th><th>Acciones</th></tr></thead><tbody id="pd-file-list-${tabId}"></tbody></table>
                <!-- 22.11-05 (D-06): Exclusiones y Papelera viven en sus ventanas
                     propias (toolbar Exclusiones/Papelera -> #exclusions-modal /
                     #trash-modal), nunca como secciones inline. -->
            </div>
            <aside class="pd-sidebar" id="pd-sidebar-${tabId}">
                <h3>Miembros</h3>
                <button class="btn btn-primary btn-sm" id="pd-btn-invite-${tabId}" onclick="showInviteToProjectModal()" style="padding:2px 8px;margin-bottom:6px;">Invitar miembro</button>
                <div id="pd-members-${tabId}" class="pd-sidebar-members" aria-label="Miembros del proyecto"></div>
                <!-- 23.19-fix (owner 2026-11-29): las reglas por extensión se
                     funden en la ventana «Reglas» junto a los archivos
                     persistentes. La sidebar conserva solo miembros y cambios. -->
                <div class="pd-sidebar-cambios">
                    <button class="btn btn-primary w-full" id="pd-btn-cambios-${tabId}" onclick="openChangesModal(${projectId})">⚖️ Cambios</button>
                    <button class="btn btn-secondary w-full" id="pd-btn-corona-${tabId}" onclick="openCrownTransfer(${projectId})" title="Transferir la propiedad a un colaborador">👑 Corona</button>
                </div>
            </aside>
        </div>
    `;
    container.appendChild(div);
    return div;
}

// F-22.10-28: vista de detalle para tabs `project-remote-<rp.id>` (tipo
// `remote-project`). Reutiliza las acciones remotas existentes (push/pull,
// Revisar, Copias, cambiar ubicacion, quitar conexion) y NO pinta ninguna
// accion de propietario: sin Invitar/Eliminar/Pendientes ni explorador local.
// 22.12-03 (D-11): el panel Entrantes legacy se jubilo — la revision vive en
// el sentenciador (rol colaborador).
export function createRemoteProjectTabContent(tabId) {
    const container = document.getElementById('main-content');
    if (!container) return null;

    const remoteId = parseInt(tabId.replace('project-remote-', ''), 10);

    const div = document.createElement('div');
    div.className = 'tab-content';
    div.dataset.tabContent = tabId;
    div.id = `tab-content-${tabId}`;
    // 23.17-05: same ARIA tab pattern as local project panels; tabId carries
    // the remote id so the generated ids stay unique across two projects.
    div.setAttribute('role', 'tabpanel');
    div.setAttribute('aria-labelledby', `tab-${tabId}`);
    div.setAttribute('tabindex', '0');
    div.innerHTML = `
        <div class="project-detail-layout">
            <div class="pd-explorer">
                <h2 id="rp-name-${tabId}"></h2>
                <p id="rp-server-${tabId}" class="dash-card-meta"></p>
                <p id="rp-local-${tabId}" class="dash-card-meta"></p>
                <div id="rp-conn-${tabId}" class="dash-card-meta">Estado de conexión: ver bloques de conexión del dashboard.</div>
                <div class="toolbar">
                    <button class="btn btn-primary btn-sm" id="rp-btn-push-${tabId}" onclick="pushRemoteChanges(${remoteId})">Enviar cambios</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-pull-${tabId}" onclick="pullRemoteChanges(${remoteId})">Actualizar / Recibir</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-review-${tabId}" onclick="openRemoteChangesModal(${remoteId})" title="Revisar cambios con el propietario en el sentenciador">⚖️ Revisar</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-backup-${tabId}" onclick="showBackupWindow(${remoteId})">Copias</button>
                </div>
                <div style="margin-top:var(--space-3);display:flex;gap:var(--space-2);flex-wrap:wrap;">
                    <button class="btn btn-secondary btn-sm" id="rp-btn-relocate-${tabId}" onclick="changeRemoteLocation(${remoteId})">Cambiar ubicación</button>
                    <button class="btn btn-danger btn-sm" id="rp-btn-remove-${tabId}" onclick="removeRemoteProject(${remoteId})">Quitar conexión</button>
                </div>
            </div>
        </div>
    `;
    container.appendChild(div);
    return div;
}

export function renderRemoteProjectTab(tabId, rp) {
    const remoteId = parseInt(tabId.replace('project-remote-', ''), 10);
    const title = (rp.project_name || '').trim() || `Proyecto remoto #${rp.project_id}`;
    const nameEl = document.getElementById(`rp-name-${tabId}`);
    const serverEl = document.getElementById(`rp-server-${tabId}`);
    const localEl = document.getElementById(`rp-local-${tabId}`);
    if (nameEl) nameEl.textContent = title;
    if (serverEl) serverEl.textContent = `${rp.server_url || ''}${rp.revoked_at ? ' · Revocado' : ''}`;
    if (localEl) localEl.textContent = rp.local_path ? `Carpeta local: ${rp.local_path}` : 'Sin ubicación asignada';
    const hasSync = rp.local_path && !rp.revoked_at;
    ['push', 'pull', 'review', 'backup'].forEach(k => {
        const btn = document.getElementById(`rp-btn-${k}-${tabId}`);
        if (btn) btn.style.display = hasSync ? '' : 'none';
    });
}

export function addTabToBar(tab, deps = {}) {
    const bar = document.getElementById('tab-bar');
    if (!bar || document.querySelector(`.tab[data-tab="${tab.id}"]`)) return;

    const btn = document.createElement('button');
    btn.className = 'tab';
    btn.dataset.tab = tab.id;
    // 23.17-05: dynamic tabs expose the same role/id/aria-selected contract as
    // the static dashboard tab; ids derive from tab.id to stay unique.
    btn.id = `tab-${tab.id}`;
    btn.setAttribute('role', 'tab');
    btn.setAttribute('aria-controls', `tab-content-${tab.id}`);
    btn.setAttribute('aria-selected', 'false');
    btn.onclick = () => switchTab(tab.id, deps);

    const label = document.createElement('span');
    label.textContent = tab.label;
    btn.appendChild(label);

    // F-22.10-28: los tabs remotos tambien se pueden cerrar.
    if (tab.type === 'project' || tab.type === 'remote-project') {
        const close = document.createElement('button');
        close.className = 'tab-close';
        close.innerHTML = '&times;';
        close.onclick = (e) => { e.stopPropagation(); closeTab(tab.id, deps); };
        btn.appendChild(close);
    }

    bar.appendChild(btn);
}

export function removeTabFromBar(tabId) {
    const btn = document.querySelector(`.tab-bar .tab[data-tab="${tabId}"]`);
    if (btn) btn.remove();
}

export function openProjectTab(id, name, deps = {}) {
    const existing = openTabs.find(t => t.type === 'project' && t.projectId === id);
    if (existing) {
        switchTab(existing.id, deps);
        return;
    }

    const tab = { id: `project-${id}`, type: 'project', label: name, projectId: id };
    openTabs.push(tab);
    tabStates[tab.id] = { currentProject: null, filesCurrentPath: '/' };
    addTabToBar(tab, deps);
    switchTab(tab.id, deps);
    saveTabs();
}

// F-22.10-28: las pastillas remotas abren un tab namespaced `project-remote-<rp.id>`
// de tipo `remote-project`. El id de la tabla remota (autoincrement local de la
// tabla remota) NUNCA debe entrar en openProjectTab ni en /api/projects?id=:
// los ids pequenos colisionan con proyectos locales y el colaborador veria (y
// podria destruir) un proyecto ajeno con UI de propietario.
export function openRemoteProjectTab(id, name, deps = {}) {
    const existing = openTabs.find(t => t.type === 'remote-project' && t.remoteId === id);
    if (existing) {
        switchTab(existing.id, deps);
        return;
    }

    const tab = { id: `project-remote-${id}`, type: 'remote-project', label: name, remoteId: id };
    openTabs.push(tab);
    tabStates[tab.id] = { remoteProject: null, filesCurrentPath: '/' };
    addTabToBar(tab, deps);
    switchTab(tab.id, deps);
    saveTabs();
}

export function closeTab(tabId, deps = {}) {
    if (tabId === 'dashboard' || tabId === 'conexion') return;

    openTabs = openTabs.filter(t => t.id !== tabId);
    delete tabStates[tabId];

    const content = document.querySelector(`[data-tab-content="${tabId}"]`);
    if (content) content.remove();
    removeTabFromBar(tabId);

    if (activeTabId === tabId) {
        const last = openTabs[openTabs.length - 1];
        switchTab(last ? last.id : 'dashboard', deps);
    }
    // Stop ping polling if the closed tab was a project tab
    if (tabId.startsWith('project-')) {
        if (deps.stopPingStatusPolling) deps.stopPingStatusPolling();
    }
    saveTabs();
}

export function saveTabs() {
    try {
        const data = openTabs.map(t => ({ id: t.id, type: t.type, label: t.label, projectId: t.projectId, remoteId: t.remoteId }));
        localStorage.setItem('espejosync_tabs', JSON.stringify(data));
        localStorage.setItem('espejosync_active_tab', activeTabId);
    } catch (_) {}
}

export function loadTabs(deps = {}) {
    try {
        const raw = localStorage.getItem('espejosync_tabs');
        const savedActive = localStorage.getItem('espejosync_active_tab');
        if (raw) {
            // 22.8-03 Task 4: la pestana del Sentenciador ya no existe. Si una
            // sesion anterior dejo `sentenciador-*` en localStorage, esos tabs
            // se descartan al restaurar (si no, switchTab los trataria como un
            // proyecto y pediria /api/projects/sentenciador-<id> -> 404).
            // F-22.10-28: se acepta `remote-project` (tabs `project-remote-<id>`).
            // Los tabs `project-<id>` guardados por sesiones antiguas que en
            // realidad se abrieron desde una pastilla remota siguen restaurando
            // la vista de propietario: es una entrada stale tolerada (ver
            // SUMMARY del fix), no se rompe el arranque por ella.
            const KNOWN_TAB_TYPES = ['project', 'remote-project', 'dashboard', 'conexion', 'actividad'];
            openTabs = JSON.parse(raw).filter(t => t && KNOWN_TAB_TYPES.includes(t.type));
            openTabs.forEach(tab => {
                addTabToBar(tab, deps);
                if (tab.type === 'project') {
                    tabStates[tab.id] = { currentProject: null, filesCurrentPath: '/' };
                } else if (tab.type === 'remote-project') {
                    tabStates[tab.id] = { remoteProject: null, filesCurrentPath: '/' };
                }
            });
        }
        return savedActive && !savedActive.startsWith('sentenciador-') ? savedActive : 'dashboard';
    } catch (_) { return 'dashboard'; }
}

export function navigateTo(page, deps = {}) {
    switchTab(page, deps);
}

export function loadPageData(page, deps = {}) {
    loadTabData(page, deps);
}
