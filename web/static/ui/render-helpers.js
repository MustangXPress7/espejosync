// 24.14-02: shared render/format helpers, moved verbatim from app.js.
// Pure string builders (no state). renderEmptyState escapes every field
// it interpolates (CR-02 review fix) and accepts only a delegated
// action.dataAction — there is no legacy inline-handler action shape,
// so callers must not pre-escape (that would double-escape).

import { escapeHtml } from '../lib/escape.js';
import { t, getLocale } from '../lib/i18n.js';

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
    const { message = t('common.no_data'), hint = '', icon = '', action = null, colspan = null } = options;
    let html = '<div class="empty-state">';
    if (icon) html += `<span class="empty-state-icon">${escapeHtml(icon)}</span>`;
    html += `<span>${escapeHtml(message)}</span>`;
    // 25.4-01 (D-05 micro-fusion): hint styling lives in `.empty-state-hint`
    // in style.css instead of an inline style attribute on every call site.
    if (hint) html += `<span class="empty-state-hint">${escapeHtml(hint)}</span>`;
    if (action) {
        const cls = action.variant === 'primary' ? 'btn btn-primary' : 'btn btn-secondary';
        const actionAttr = action.dataAction ? ` data-action="${escapeHtml(action.dataAction)}"` : '';
        html += `<span class="empty-state-action"><button class="${cls}"${actionAttr}>${escapeHtml(action.text)}</button></span>`;
    }
    html += '</div>';
    if (colspan) return `<tr><td colspan="${escapeHtml(colspan)}">${html}</td></tr>`;
    return html;
}

export function renderSkeletonGrid(cards = 6) {
    let html = '';
    for (let i = 0; i < cards; i++) {
        html += '<div class="file-grid-card skeleton-card"><div class="skeleton skeleton-thumb"></div><div class="skeleton skeleton-text" style="width:70%"></div><div class="skeleton skeleton-text" style="width:45%"></div></div>';
    }
    return `<div class="file-grid">${html}</div>`;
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

// 24.14-04: pure contact format helpers lowered here (single home) from
// projects-dashboard.js, where they had landed in 24.14-03 — the contacts
// domain now imports them from this shared UI module instead of keeping a
// feature-to-feature edge. Bodies verbatim.

export function formatLastChecked(iso) {
    if (!iso) return '';
    const ts = Date.parse(iso);
    if (Number.isNaN(ts)) return '';
    const secs = Math.max(0, Math.floor((Date.now() - ts) / 1000));
    if (secs < 60) return t('time.seconds_ago', { count: secs });
    if (secs < 3600) return t('users.minutes_ago', { count: Math.floor(secs / 60) });
    return t('users.hours_ago', { count: Math.floor(secs / 3600) });
}

const CONTACT_ACTIVE_THRESHOLD_MINUTES = 5;

export function formatContactActivity(lastPingAt) {
    if (!lastPingAt) return { text: t('common.no_data'), active: false };
    const diffMinutes = Math.floor((Date.now() - new Date(lastPingAt).getTime()) / 60000);
    if (diffMinutes < CONTACT_ACTIVE_THRESHOLD_MINUTES) return { text: t('users.active_now'), active: true };
    if (diffMinutes < 60) return { text: t('users.minutes_ago', { count: diffMinutes }), active: false };
    const diffHours = Math.floor(diffMinutes / 60);
    if (diffHours < 24) return { text: t('users.hours_ago', { count: diffHours }), active: false };
    return { text: t('users.days_ago', { count: Math.floor(diffHours / 24) }), active: false };
}

export function shortContactDID(did) {
    const d = did || '';
    if (d.length <= 28) return d;
    return d.slice(0, 20) + '…' + d.slice(-6);
}

export function shortContactURL(url) {
    const u = url || '';
    if (u.length <= 28) return u;
    return u.slice(0, 20) + '…' + u.slice(-6);
}
