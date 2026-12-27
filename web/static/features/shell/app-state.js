// 24.14-02 (D-24.14-06): single home for the app bundle's shared mutable
// state. esbuild inlines this module into the app.js bundle, so every
// importer shares one live binding — no module imports app.js (no cycle),
// and no dependency bag has to carry this state across domains.
//
// Mold: the live bindings of features/ui/app-tabs.js (openTabs /
// activeTabId / tabStates). Primitive state cannot be assigned through an
// imported binding, so each resident exposes a setter; readers import the
// binding directly and always see the current value.
//
// Residents: filesCurrentPath and currentProject (moved here with the files
// domain in 24.14-02 Task 2 — the explorer reads both on every loadDir, and
// the shell writes both when a project tab loads). Later plans lower their
// own state the same way instead of rebuilding a *_Deps bag (Pitfall 4).

export let currentProject = null;

export function setCurrentProject(v) {
	currentProject = v;
}

export let filesCurrentPath = '/';

export function setFilesCurrentPath(v) {
	filesCurrentPath = v;
}

// 24.14-03: projects/tabs/dashboard state lowered here with its domain.
// currentUser/serverMode/serverModeKnown were app.js module lets consumed
// through getters in several *_Deps bags; dashboardProjectsCache and the
// contacts caches are written by the dashboard/contacts loaders. All
// cross through these live bindings + setters (no bag rebuilt for them).
// serverModeKnown tracks whether syncServerMode has published a verdict.
export let currentUser = null;

export function setCurrentUser(v) {
	currentUser = v;
}

export let serverMode = false;

export function setServerModeState(v) {
	serverMode = v;
}

export let serverModeKnown = false;

export function setServerModeKnownState(v) {
	serverModeKnown = v;
}

export let dashboardProjectsCache = [];

export function setDashboardProjectsCache(v) {
	dashboardProjectsCache = v;
}

export let lastContactsCache = [];

export function setLastContactsCache(v) {
	lastContactsCache = v;
}

export let lastConnectionsCache = new Map();

export function setLastConnectionsCache(v) {
	lastConnectionsCache = v;
}
