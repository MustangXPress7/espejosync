// 24.14-02: shared render/format helpers, moved verbatim from app.js.
// Pure string builders (no state). renderEmptyState additionally accepts
// action.dataAction, rendered as a delegated data-action instead of an
// inline handler string; legacy action.onclick callers render unchanged.

export function formatBytes(bytes) {
    if (bytes === 0) return '0 B';
    const k = 1024, sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
}

export function renderEmptyState(options = {}) {
    // 22.10-05: optional `hint` renders a secondary explanatory line under
    // the message (used by the alerts panel quiet states). Absent by default,
    // so every existing call site renders exactly as before.
    const { message = 'No hay datos', hint = '', icon = '', action = null, colspan = null } = options;
    let html = '<div class="empty-state">';
    if (icon) html += `<span class="empty-state-icon">${icon}</span>`;
    html += `<span>${message}</span>`;
    if (hint) html += `<span class="empty-state-hint" style="font-size:var(--fs-sm);font-style:normal;opacity:0.85;max-width:420px;">${hint}</span>`;
    if (action) {
        const cls = action.variant === 'primary' ? 'btn btn-primary' : 'btn btn-outline';
        const actionAttr = action.dataAction ? ` data-action="${action.dataAction}"` : ` onclick="${action.onclick}"`;
        html += `<span class="empty-state-action"><button class="${cls}"${actionAttr}>${action.text}</button></span>`;
    }
    html += '</div>';
    if (colspan) return `<tr><td colspan="${colspan}">${html}</td></tr>`;
    return html;
}

export function renderSkeletonTable(rows = 5, cols = 4) {
    let html = '';
    for (let r = 0; r < rows; r++) {
        html += '<tr class="skeleton-table-row">';
        for (let c = 0; c < cols; c++) {
            html += `<td><div class="skeleton skeleton-text" style="width:${60 + Math.random() * 30}%"></div></td>`;
        }
        html += '</tr>';
    }
    return html;
}
export function renderSkeletonCards(count = 3) {
    let html = '';
    for (let i = 0; i < count; i++) {
        html += '<div class="dash-card skeleton-card"><div class="skeleton skeleton-text" style="width:70%;height:1.2rem;margin-bottom:var(--space-3);"></div><div class="skeleton skeleton-text" style="width:90%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
    }
    return html;
}
export function renderSkeletonList(items = 5) {
    let html = '';
    for (let i = 0; i < items; i++) {
        html += '<div style="padding:var(--space-3) var(--space-4);border-bottom:1px solid var(--border)"><div class="skeleton skeleton-text" style="width:80%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
    }
    return html;
}
