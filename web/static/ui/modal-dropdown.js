/**
 * UI Components - Modal / Dropdown / Focus trap.
 *
 * Pure DOM helpers for accessible modal dialogs and non-modal popovers,
 * extracted from web/static/app.js (phase 24.8, G-24.8-06) to reduce the
 * app.js god node surface.
 *
 * Contract:
 * - Every modal instance is a <dialog> opened with showModal(); the browser
 *   makes the background inert, keeps Tab inside the dialog and restores
 *   focus to the invoker on close (23.17-02).
 * - Dropdowns are non-modal popovers; the browser owns showing and
 *   light-dismissing them (23.17-05).
 */

/** @type {HTMLElement|null} Previously focused element before a modal opened. */
let previousActiveElement = null;

/**
 * Trap Tab focus inside a modal element. Escape closes the modal via
 * closeModalFromElement.
 */
export function trapFocus(element) {
	previousActiveElement = document.activeElement;
	const focusableSelectors = 'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])';
	const focusable = Array.from(element.querySelectorAll(focusableSelectors));
	if (!focusable.length) return;
	const first = focusable[0];
	const last = focusable[focusable.length - 1];
	function handler(e) {
		if (e.key === 'Tab') {
			if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
			else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
		}
		if (e.key === 'Escape') {
			closeModalFromElement(element);
		}
	}
	element._trapHandler = handler;
	element.addEventListener('keydown', handler);
	// Initial focus: if the caller doesn't focus manually, focus the first
	// interactive element of the modal.
	if (!element.contains(document.activeElement)) {
		try { first.focus(); } catch (e) {}
	}
}

/**
 * Remove a focus trap from a modal element.
 */
export function releaseFocusTrap(element) {
	if (element && element._trapHandler) {
		element.removeEventListener('keydown', element._trapHandler);
		element._trapHandler = null;
	}
}

/**
 * Restore focus to the element that was focused before a modal opened.
 */
export function restoreFocus() {
	if (previousActiveElement && typeof previousActiveElement.focus === 'function') {
		try { previousActiveElement.focus(); } catch (e) {}
	}
	previousActiveElement = null;
}

/**
 * Close a modal element: release focus trap, hide it, restore focus to the
 * trigger if data-trigger-id is set, otherwise restore previous focus.
 */
export function closeModalFromElement(modal) {
	if (!modal) return;
	if (modal instanceof HTMLDialogElement) {
		const content = modal.querySelector ? modal.querySelector('.modal-content') : modal;
		const triggerId = (content || modal).dataset && (content || modal).dataset.triggerId;
		try { releaseFocusTrap(modal); } catch {}
		if (modal.open) modal.close();
		if (triggerId) {
			const trigger = document.getElementById(triggerId);
			if (trigger) { trigger.focus(); return; }
		}
		restoreFocus();
		return;
	}
	releaseFocusTrap(modal);
	modal.classList.remove('active');
	const content = modal.querySelector ? modal.querySelector('.modal-content') : modal;
	const triggerId = (content || modal).dataset && (content || modal).dataset.triggerId;
	if (triggerId) {
		const trigger = document.getElementById(triggerId);
		if (trigger) { trigger.focus(); return; }
	}
	restoreFocus();
}

/**
 * Close a modal by its element id.
 */
export function closeModal(id) {
	const modal = document.getElementById(id);
	if (!modal) return;
	closeModalFromElement(modal);
}

/**
 * Toggle a non-modal popover dropdown. Keeps aria-expanded in sync.
 */
export function toggleDropdown(id) {
	const container = document.getElementById(id);
	if (!container) return;
	// 23.17-05: the dropdown is a non-modal popover; the browser owns showing
	// and light-dismissing it. aria-expanded is synced by the toggle listener
	// in setupDropdowns() so Escape/outside-click cannot leave a stale state.
	const menu = container.querySelector('.dropdown-menu[popover]') || container.querySelector('.dropdown-menu');
	if (!menu || typeof menu.showPopover !== 'function') return;
	const trigger = container.querySelector('[aria-controls="' + menu.id + '"]');
	const opening = !menu.matches(':popover-open');
	document.querySelectorAll('.dropdown-menu[popover]:popover-open').forEach(m => {
		if (m !== menu) m.hidePopover();
	});
	if (opening) {
		// Passing the trigger as `source` creates the implicit anchor used by
		// the CSS anchor-positioning rule for .dropdown-menu[popover].
		if (trigger) menu.showPopover({ source: trigger });
		else menu.showPopover();
		if (trigger) trigger.setAttribute('aria-expanded', 'true');
		// 22.11-04 (D-04): el estado conectado vive en el menú tras la salida del
		// banner — al abrir +Nuevo se refleja el texto del indicador del topbar.
		if (id === 'new-project-dropdown') syncMenuConnectionState();
	} else {
		menu.hidePopover();
		if (trigger) trigger.setAttribute('aria-expanded', 'false');
	}
}

/**
 * Wire up beforeToggle/toggle listeners on all popover dropdowns so
 * aria-expanded stays correct for browser-initiated closes (Escape, outside
 * click) and focus returns to the trigger.
 */
export function setupDropdowns() {
	document.querySelectorAll('.dropdown-menu[popover]').forEach(menu => {
		const trigger = document.querySelector('[aria-controls="' + menu.id + '"]');
		if (!trigger) return;
		menu.addEventListener('beforetoggle', (e) => {
			if (e.newState === 'open') trigger.setAttribute('aria-expanded', 'true');
		});
		menu.addEventListener('toggle', (e) => {
			if (e.newState === 'closed') {
				trigger.setAttribute('aria-expanded', 'false');
				trigger.focus();
			}
		});
	});
}

/**
 * Copy the topbar network status text into the +New menu state line.
 * No fetch or timers: point-in-time copy when the menu opens.
 */
export function syncMenuConnectionState() {
	const menuState = document.getElementById('menu-connection-state');
	const topText = document.getElementById('topbar-net-status-text');
	if (!menuState || !topText) return;
	menuState.textContent = topText.textContent;
}

/**
 * Hide an open popover dropdown by container id.
 */
export function closeDropdown(id) {
	const container = document.getElementById(id);
	if (!container) return;
	const menu = container.querySelector('.dropdown-menu[popover]') || container.querySelector('.dropdown-menu');
	if (menu && typeof menu.hidePopover === 'function' && menu.matches(':popover-open')) {
		menu.hidePopover();
	}
}

// Light-dismiss: close any open popover when clicking outside a dropdown.
document.addEventListener('click', (e) => {
	if (!e.target.closest('.dropdown')) {
		document.querySelectorAll('.dropdown-menu[popover]:popover-open').forEach(m => m.hidePopover());
	}
});
