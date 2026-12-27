/**
 * Toast - single notification sink (INV-12)
 * BL-02: message and title are escaped AT THE SINK (parity-twin escapeText),
 * so peer-controlled strings can never execute. No caller may pre-escape.
 */
import { escapeText } from '../lib/escape.js';
import { t } from '../lib/i18n.js';

const ICONS = {
    success: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>`,
    error: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>`,
    warning: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>`,
    info: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>`
};

function titleFor(type) {
    const key = `toast.${type}`;
    return t(key);
}

export function showToast(message, type = 'info', title = '', duration = 4000) {
    const container = document.getElementById('toast-container');
    if (!container) return;

    const resolvedType = ICONS[type] ? type : 'info';
    const toast = document.createElement('div');
    toast.className = `toast toast-${resolvedType}`;
    if (resolvedType === 'error') {
        toast.setAttribute('role', 'alert');
        toast.setAttribute('aria-live', 'assertive');
    } else {
        toast.setAttribute('aria-live', 'polite');
    }
    toast.innerHTML = `
        <span class="toast-icon" aria-hidden="true">${ICONS[resolvedType]}</span>
        <div class="toast-content">
            <div class="toast-title">${escapeText(title || titleFor(resolvedType))}</div>
            <div class="toast-message">${escapeText(message)}</div>
        </div>
        <button class="toast-close" aria-label="${escapeText(t('toast.close'))}" data-action="act_135">×</button>
    `;

    container.appendChild(toast);

    if (duration > 0) {
        setTimeout(() => {
            toast.style.animation = 'toast-out 0.3s ease forwards';
            setTimeout(() => toast.remove(), 300);
        }, duration);
    }
}

export const showSuccess = (message, title = '', duration = 4000) => showToast(message, 'success', title, duration);
export const showError = (message, title = '', duration = 4000) => showToast(message, 'error', title, duration);
export const showWarning = (message, title = '', duration = 4000) => showToast(message, 'warning', title, duration);
export const showInfo = (message, title = '', duration = 4000) => showToast(message, 'info', title, duration);

export function dismissToasts() {
    const container = document.getElementById('toast-container');
    if (!container) return;
    container.querySelectorAll('.toast').forEach(t => t.remove());
}
