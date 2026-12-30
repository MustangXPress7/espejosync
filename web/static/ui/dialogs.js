// 24.14-02: PromptModal + ConfirmationModal, moved verbatim from app.js.
// Async dialogs over document.body; they depend only on escapeHtml,
// trapFocus/releaseFocusTrap and showToast (all imported here).

import { escapeHtml } from '../lib/escape.js';
import { trapFocus, releaseFocusTrap } from './modal-dropdown.js';
import { showToast } from './toast.js';
import { t } from '../lib/i18n.js';

// PromptModal — reusable async prompt dialog (replaces native prompt())
export const PromptModal = {
    _resolve: null,
    _overlay: null,
    _triggerId: null,

    show(message, options = {}) {
        return new Promise((resolve) => {
            const { title = t('dialog.input_required'), placeholder = '', defaultValue = '', confirmText = t('common.accept'), cancelText = t('common.cancel'), inputType = 'text' } = options;

            this.hide();

            // Store trigger for focus return
            const active = document.activeElement;
            if (active && active.id) this._triggerId = active.id;
            else this._triggerId = null;

            this._resolve = resolve;

            this._overlay = document.createElement('dialog');
            this._overlay.className = 'modal';
            this._overlay.style.zIndex = '200';
            this._overlay.setAttribute('aria-labelledby', 'prompt-title');

            const contentEl = document.createElement('div');
            contentEl.className = 'modal-content';
            contentEl.innerHTML = `
                <h3 id="prompt-title">${escapeHtml(message)}</h3>
                <div class="form-group" style="margin-top:var(--space-4);">
                    <input type="${inputType}" id="prompt-input" class="w-full" placeholder="${escapeHtml(placeholder)}" value="${escapeHtml(defaultValue)}" autocomplete="off">
                </div>
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="cancel">${escapeHtml(cancelText)}</button>
                    <button class="btn btn-primary" data-action="confirm">${escapeHtml(confirmText)}</button>
                </div>
            `;
            this._overlay.appendChild(contentEl);

            const confirmBtn = this._overlay.querySelector('[data-action="confirm"]');
            const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');

            confirmBtn.addEventListener('click', () => {
                const val = this._overlay.querySelector('#prompt-input').value;
                this.hide(val);
            });
            cancelBtn.addEventListener('click', () => this.hide(null));
            this._overlay.addEventListener('click', (e) => {
                if (e.target === this._overlay) this.hide(null);
            });

            document.body.appendChild(this._overlay);
            requestAnimationFrame(() => {
                if (!this._overlay) return;
                if (typeof this._overlay.showModal === 'function') { if (!this._overlay.open) this._overlay.showModal(); }
                else this._overlay.classList.add('active');
            });

            // Focus and select input
            const input = this._overlay.querySelector('#prompt-input');
            input.focus();
            input.select();

            // Enter confirms, Escape cancels
            input.addEventListener('keydown', (e) => {
                if (e.key === 'Enter') confirmBtn.click();
                if (e.key === 'Escape') this.hide(null);
            });
            this._overlay.addEventListener('cancel', (e) => { e.preventDefault(); this.hide(null); });
        });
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
        // Return focus to trigger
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

// ConfirmationModal — reusable async confirmation dialog
export const ConfirmationModal = {
    _resolve: null,
    _overlay: null,
    _triggerId: null,
    _noteMode: false,

    show(message, options = {}) {
        return new Promise((resolve) => {
            const { title = t('dialog.confirm_title'), confirmText = t('dialog.confirm_title'), cancelText = t('common.cancel'), variant = 'danger', requireInput, inputPlaceholder, noteField } = options;

            this.hide();
            this._noteMode = !!noteField;

            // Store trigger for focus return
            const active = document.activeElement;
            if (active && active.id) this._triggerId = active.id;
            else this._triggerId = null;

            this._resolve = resolve;

            this._overlay = document.createElement('dialog');
            this._overlay.className = 'modal';
            this._overlay.style.zIndex = '200';
            this._overlay.setAttribute('aria-labelledby', 'confirm-title');

            const titleEl = document.createElement('div');
            titleEl.className = 'modal-content';
            let inputHtml = '';
            if (requireInput) {
                inputHtml = `
                    <div class="form-group" style="margin-top:var(--space-4);">
                        <input type="text" id="confirm-input" class="w-full" placeholder="${escapeHtml(inputPlaceholder || '')}" autocomplete="off" aria-describedby="confirm-input-hint">
                        <p id="confirm-input-hint" class="text-secondary text-xs mt-1">Debes escribir exactamente "${escapeHtml(requireInput)}" para confirmar</p>
                    </div>
                `;
            }
            let noteHtml = '';
            if (noteField) {
                const noteLabel = typeof noteField === 'object' && noteField.label ? noteField.label : t('common.note_optional');
                const notePlaceholder = typeof noteField === 'object' && noteField.placeholder ? noteField.placeholder : '';
                noteHtml = `
                    <div class="form-group" style="margin-top:var(--space-3);">
                        <label for="confirm-note" style="display:block;margin-bottom:var(--space-1);color:var(--text-secondary);font-size:0.9em;">${escapeHtml(noteLabel)}</label>
                        <textarea id="confirm-note" class="w-full" rows="2" placeholder="${escapeHtml(notePlaceholder)}" style="resize:vertical;"></textarea>
                    </div>
                `;
            }
            titleEl.innerHTML = `
                <h3 id="confirm-title">${escapeHtml(title)}</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">${escapeHtml(message)}</p>
                ${inputHtml}
                ${noteHtml}
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="cancel">${escapeHtml(cancelText)}</button>
                    <button class="btn btn-${variant}" data-action="confirm" ${requireInput ? 'disabled' : ''}>${escapeHtml(confirmText)}</button>
                </div>
            `;
            this._overlay.appendChild(titleEl);

            const confirmBtn = this._overlay.querySelector('[data-action="confirm"]');
            const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');

            if (!confirmBtn || !cancelBtn) {
                this._overlay = null;
                this._resolve(false);
                this._resolve = null;
                showToast(t('dialog.render_error'), 'error');
                return;
            }

            if (requireInput) {
                const input = this._overlay.querySelector('#confirm-input');
                input.addEventListener('input', () => {
                    confirmBtn.disabled = input.value !== requireInput;
                });
                input.addEventListener('keydown', (e) => {
                    if (e.key === 'Enter' && !confirmBtn.disabled) confirmBtn.click();
                    if (e.key === 'Escape') this.hide(false, null);
                });
            }

            const readNote = () => {
                if (!this._noteMode) return undefined;
                const noteEl = this._overlay ? this._overlay.querySelector('#confirm-note') : null;
                return noteEl ? String(noteEl.value || '').trim() : '';
            };
            confirmBtn.addEventListener('click', () => this.hide(true, readNote()));
            cancelBtn.addEventListener('click', () => this.hide(false, null));
            this._overlay.addEventListener('click', (e) => {
                if (e.target === this._overlay) this.hide(false, null);
            });

            document.body.appendChild(this._overlay);
            requestAnimationFrame(() => {
                if (!this._overlay) return;
                if (typeof this._overlay.showModal === 'function') { if (!this._overlay.open) this._overlay.showModal(); }
                else this._overlay.classList.add('active');
            });

            this._overlay._confirmTimer = setTimeout(() => {
                if (this._resolve) {
                    showToast(t('dialog.timeout_cancelled'), 'warning');
                    this.hide(false, null);
                }
            }, 15000);

            if (requireInput) {
                const input = this._overlay.querySelector('#confirm-input');
                input.focus();
            } else {
                confirmBtn.focus();
            }
            this._overlay.addEventListener('cancel', (e) => { e.preventDefault(); this.hide(false, null); });
        });
    },

    hide(result, noteValue) {
        if (this._overlay) {
            if (this._overlay._confirmTimer) {
                clearTimeout(this._overlay._confirmTimer);
                this._overlay._confirmTimer = null;
            }
            try { releaseFocusTrap(this._overlay); } catch {}
            const overlay = this._overlay;
            if (typeof overlay.close === 'function' && overlay.open) overlay.close();
            overlay.classList.remove('active');
            setTimeout(() => overlay.remove(), 150);
            this._overlay = null;
        }
        // Return focus to trigger
        if (this._triggerId) {
            const trigger = document.getElementById(this._triggerId);
            if (trigger) trigger.focus();
            this._triggerId = null;
        }
        if (this._resolve) {
            if (this._noteMode) {
                // note mode: null = cancelled, string = confirmed (nota opcional)
                this._resolve(result ? String(noteValue ?? '') : null);
            } else {
                this._resolve(!!result);
            }
            this._resolve = null;
        }
        this._noteMode = false;
    }
};
