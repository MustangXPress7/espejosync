/**
 * UI Components - Modal
 * Accessible modal dialogs backed by the native <dialog> element.
 *
 * Contract (23.17-02): every instance is a <dialog> opened with showModal(),
 * so the browser makes the background inert, keeps Tab inside the dialog and
 * restores focus to the invoker on close. The title id is per instance, so two
 * dialogs open at the same time never share aria-labelledby. Escape and
 * backdrop close go through the native `cancel`/`close` events: there is no
 * manual focus trap and no global Escape keydown listener.
 *
 * `onClose` runs only when the *user* closes the dialog (X, Escape, backdrop).
 * Programmatic closeModal()/closeAllModals() suppress it so callers such as
 * confirm.ts can resolve their own promise.
 */

import { escapeHtml } from '../lib/escape.js';
import { t } from '../lib/i18n.js';

/**
 * @typedef {Object} ModalOptions
 * @property {string} title
 * @property {string | HTMLElement} content
 * @property {Array<{ label: string; variant: 'primary' | 'secondary' | 'danger'; onClick: () => void }>} [actions]
 * @property {() => void} [onClose]
 * @property {'sm' | 'md' | 'lg' | 'xl'} [size]
 */

/**
 * @typedef {Object} ModalHandle
 * @property {() => void} [userOnClose]
 * @property {boolean} notifyClose
 * @property {boolean} cleaned
 * @property {() => void} cancel
 * @property {() => void} closeEvent
 */

const openModals = [];

function createModalElement(options) {
	const modal = document.createElement("dialog");
	// Per-instance ids: a shared "modal-title" id broke aria-labelledby and
	// getElementById whenever two modals were open at the same time.
	const modalId = 'modal-' + Date.now() + '-' + Math.random().toString(36).slice(2);
	const titleId = `${modalId}-title`;
	modal.className = 'modal';
	modal.setAttribute('aria-labelledby', titleId);

	const sizeClass = options.size ? `modal-${options.size}` : 'modal-md';

	modal.innerHTML = `
		<div class="modal-content ${sizeClass}" role="document">
			<div class="modal-header">
				<h3 id="${titleId}" class="modal-title">${escapeHtml(options.title)}</h3>
				<button type="button" class="modal-close" aria-label="${escapeHtml(t('common.close'))}" title="${escapeHtml(t('common.close'))}">
					<svg aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
				</button>
			</div>
			<div class="modal-body"></div>
			<div class="modal-footer"></div>
		</div>
	`;

	const body = modal.querySelector('.modal-body');
	if (typeof options.content === 'string') {
		body.innerHTML = options.content;
	} else {
		body.appendChild(options.content);
	}

	const footer = modal.querySelector('.modal-footer');
	if (options.actions && options.actions.length > 0) {
		for (const action of options.actions) {
			const btn = document.createElement('button');
			btn.type = 'button';
			btn.className = `btn btn-${action.variant}`;
			btn.textContent = action.label;
			btn.addEventListener('click', () => {
				action.onClick();
			});
			footer.appendChild(btn);
		}
	}

	// Pointer close on the backdrop. closedby="any" handles native backdrops
	// where supported; the click fallback is always attached because this
	// dialog keeps a full-viewport transparent layout, so clicks on the dimmed
	// area target the dialog element instead of the ::backdrop pseudo-element.
	if ("closedby" in modal) modal.setAttribute("closedby", "any");
	modal.addEventListener("click", (e) => {
		if (e.target === modal) removeModal(modal, true);
	});
	modal.querySelector('.modal-close')?.addEventListener('click', () => removeModal(modal, true));

	const handle = {
		userOnClose: options.onClose,
		notifyClose: true,
		cleaned: false,
		// Escape fires `cancel` before `close`. Keep the user-close default in
		// case a platform closes without emitting `close` only after `cancel`.
		cancel: () => { handle.notifyClose = true; },
		closeEvent: () => finalizeModal(modal),
	};
	(modal).__handle = handle;
	modal.addEventListener("cancel", handle.cancel);
	modal.addEventListener("close", handle.closeEvent);

	openModals.push({ id: modalId, close: () => removeModal(modal, true), modal });

	return modal;
}

/**
 * Run the close cleanup exactly once: detach listeners, drop the element,
 * clear the registry entry and notify only for user-initiated closes.
 */
function finalizeModal(modal) {
	const handle = (modal).__handle;
	if (!handle || handle.cleaned) return;
	handle.cleaned = true;
	modal.removeEventListener("cancel", handle.cancel);
	modal.removeEventListener("close", handle.closeEvent);
	if (modal.parentNode) modal.remove();
	const idx = openModals.findIndex(m => m.modal === modal);
	if (idx >= 0) openModals.splice(idx, 1);
	if (handle.notifyClose && typeof handle.userOnClose === 'function') handle.userOnClose();
}

/**
 * Close a dialog created by this helper. The native close() emits `close`,
 * which performs the actual cleanup; notifyClose is recorded on the handle
 * beforehand so the event handler can decide whether to call onClose.
 */
function removeModal(modal, notifyClose) {
	const handle = (modal).__handle;
	if (handle) handle.notifyClose = notifyClose;
	if (modal.open) {
		modal.close();
	} else {
		finalizeModal(modal);
	}
}

function resolveModalTarget(modal) {
	if (!modal) return openModals[openModals.length - 1]?.modal || null;
	if (typeof modal === 'string') {
		const byId = document.getElementById(modal);
		if (byId) return byId;
		return openModals.find(m => m.id === modal)?.modal || null;
	}
	return modal;
}

/**
 * Close a modal programmatically. Callers resolve their own promise right
 * after, so unlike a user-initiated close this path never fires `onClose`.
 *
 * No modal argument means "close whatever is on top". Accepts a modal
 * element, a modal id string, or no argument.
 */
export const closeModal = (modal) => {
	const target = resolveModalTarget(modal);
	if (!target) return;
	// Static modals use <dialog class="modal"> and are closed via dialog.close().
	if (!(target instanceof HTMLDialogElement)) {
		target.classList.remove('active');
		target.removeAttribute('open');
		return;
	}
	removeModal(target, false);
};

/**
 * Open a modal dialog
 */
export function openModal(options) {
	const modal = createModalElement(options);
	document.body.appendChild(modal);
	modal.showModal();

	// Deterministic initial focus inside the dialog. showModal() already
	// confines Tab to the dialog; focusing the first control keeps the
	// behaviour of the previous helper without a manual trap.
	const firstFocusable = modal.querySelector(
		'.modal-content button, .modal-content [href], .modal-content input, .modal-content select, .modal-content textarea, .modal-content [tabindex]:not([tabindex="-1"])'
	);
	(firstFocusable || modal).focus();

	return {
		close: () => removeModal(modal, true),
	};
}

/**
 * Close all open modals
 */
export function closeAllModals() {
	for (const { close } of [...openModals]) close();
}

/**
 * Check if any modal is open
 */
export function isModalOpen() {
	return openModals.length > 0;
}

/**
 * Alert modal (simple message with OK button)
 */
export function alertModal(title, message) {
	return new Promise(resolve => {
		openModal({
			title,
			content: message,
			actions: [{ label: t('common.ok'), variant: 'primary', onClick: resolve }],
		});
	});
}

/**
 * Confirm modal (message with OK/Cancel buttons)
 */
export function confirmModal(title, message, options = {}) {
	return new Promise(resolve => {
		openModal({
			title,
			content: message,
			actions: [
				{ label: options.cancelLabel || t('common.cancel'), variant: 'secondary', onClick: () => resolve(false) },
				{ label: options.confirmLabel || t('common.confirm'), variant: 'primary', onClick: () => resolve(true) },
			],
		});
	});
}
