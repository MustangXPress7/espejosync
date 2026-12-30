// 24.14-07: FileBrowserModal moved verbatim from features/ui/ui-misc-actions.js
// to its real ui/ home (PromptModal already lives in ui/dialogs.js since
// 24.14-02). Imports are explicit here: trapFocus/releaseFocusTrap were
// used without import in the old home (Rule 1 fix, same bundle).

import { apiRaw } from '../core/api.js';
import { escapeHtml } from '../lib/escape.js';
import { trapFocus, releaseFocusTrap } from './modal-dropdown.js';
import { renderEmptyState } from './render-helpers.js';
import { t, translateError } from '../lib/i18n.js';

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

            this._overlay = document.createElement('dialog');
            this._overlay.className = 'modal';
            this._overlay.style.zIndex = '250';
            this._overlay.setAttribute('aria-labelledby', 'browse-title');

            this._overlay.innerHTML = `
                <div class="modal-content" style="max-width:500px;max-height:70vh;display:flex;flex-direction:column;">
                    <h3 id="browse-title">${t('file_browser.select_folder')}</h3>
                    <div class="browse-breadcrumb" id="browse-breadcrumb" style="font-size:var(--fs-sm);color:var(--text-secondary);margin:var(--space-2) 0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;"></div>
                    <div id="browse-list" style="flex:1;overflow-y:auto;min-height:200px;max-height:400px;border:1px solid var(--border);border-radius:var(--radius);padding:var(--space-1);"></div>
                    <div class="modal-actions" style="margin-top:var(--space-3);">
                        <button class="btn btn-secondary" data-action="cancel">${t('common.cancel')}</button>
                        <button class="btn btn-primary" data-action="select" disabled>${t('common.select')}</button>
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
            if (typeof this._overlay.showModal === 'function') { if (!this._overlay.open) this._overlay.showModal(); }
            else { this._overlay.classList.add('active'); try { trapFocus(this._overlay); } catch {} }
            this._overlay.addEventListener('cancel', (e) => { e.preventDefault(); this.hide(null); });

            this._loadBrowse(initialPath || '');
        });
    },

    async _loadBrowse(path) {
        const list = this._overlay.querySelector('#browse-list');
        const breadcrumb = this._overlay.querySelector('#browse-breadcrumb');
        const selectBtn = this._overlay.querySelector('[data-action="select"]');
        list.innerHTML = '<p style="color:var(--text-secondary);padding:var(--space-2);"></p>';
        list.querySelector('p').textContent = t('app.loading');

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
                html = renderEmptyState({ message: t('file_browser.no_subfolders'), hint: t('file_browser.no_subfolders_hint') });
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
            list.innerHTML = renderEmptyState({ message: t('file_browser.load_error'), hint: translateError(e), action: { variant: 'outline', text: t('common.retry') } });
            // Local retry binding: the browser modal instance is not global (T-23.1-13).
            const retryBtn = list.querySelector('.empty-state-action button');
            if (retryBtn) retryBtn.onclick = () => this._loadBrowse(path);
        }
    },

    hide(result) {
        if (this._overlay) {
            try { releaseFocusTrap(this._overlay); } catch {}
            const overlay = this._overlay;
            if (typeof overlay.close === 'function' && overlay.open) overlay.close();
            overlay.classList.remove('active');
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
