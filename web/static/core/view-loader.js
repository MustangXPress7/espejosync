// 23.17-05: the three static view blocks moved out of index.html into local
// fragments. internal/server/routes.go serves /static/* from the embedded
// web/static subtree, so these URLs need no new Go route or embed.FS change.
const VIEW_URLS = {
    dashboard: '/static/views/dashboard.html',
    conexion: '/static/views/conexion.html',
    actividad: '/static/views/actividad.html',
};

const boundRoots = new WeakSet();

// app.js installs a single document-level click/change delegation, so a freshly
// inserted fragment is already operable. bindActions validates the mount and
// marks it as bound; it never re-registers listeners (no duplicates, INV-13).
export function bindActions(root) {
    if (!root || boundRoots.has(root)) return root;
    root.querySelectorAll('[data-action]').forEach(el => {
        if (!el.dataset.action) console.warn('[view-loader] empty data-action:', el);
    });
    root.querySelectorAll('[id]').forEach(el => {
        const sameId = document.querySelectorAll('[id="' + el.id + '"]');
        if (sameId.length > 1) console.warn('[view-loader] duplicate id after mount:', el.id);
    });
    boundRoots.add(root);
    return root;
}

// Mount every fragment before app.js calls switchTab for the first time.
export async function loadViews() {
    for (const [name, url] of Object.entries(VIEW_URLS)) {
        const mount = document.querySelector('[data-view-mount="' + name + '"]');
        if (!mount) throw new Error('view mount missing: ' + name);
        const resp = await fetch(url, { credentials: 'same-origin' });
        if (!resp.ok) throw new Error('view fragment failed: ' + url + ' (' + resp.status + ')');
        mount.innerHTML = await resp.text();
        bindActions(mount);
    }
}
