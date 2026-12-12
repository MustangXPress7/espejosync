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
// First resident: filesCurrentPath (moved here with the files domain in
// 24.14-02 Task 2, together with currentProject, which the explorer reads
// on every loadDir). Later plans lower their own state the same way
// instead of rebuilding a *_Deps bag (Pitfall 4).

export let filesCurrentPath = '/';

export function setFilesCurrentPath(v) {
	filesCurrentPath = v;
}
