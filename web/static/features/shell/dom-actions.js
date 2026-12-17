// 24.14-07: central delegated data-action registry, moved verbatim from
// app.js (act_N keys of the static shell markup). Bodies are imported
// from their owning modules; keys/callees unchanged.
import { toggleMobileUserMenu, closeMobileUserMenu, showCreateProjectModal } from '../ui/app-modals.js';
import { toggleDropdown, closeDropdown } from '../../ui/modal-dropdown.js';
import { openPendingPanel, loadPendingInboxPanel, closePendingPanel, loadPendingShipments } from '../sync/inbox-parking.js';
import { onCancel } from '../sync/transfer-panel-actions.js';
import { closeChangesModal } from './changes-close.js';
import { t } from '../../lib/i18n.js';

export const DOM_ACTIONS = new Map([
    ["act_0", function invoke_toggleMobileUserMenu_0(ev) {
        const _this = ev && ev.target;
        toggleMobileUserMenu();
    }],
    ["act_3", function invoke_closeMobileUserMenu_3(ev) {
        const _this = ev && ev.target;
        closeMobileUserMenu();
    }],
    ["act_6", function invoke_toggleDropdown_6(ev) {
        const _this = ev && ev.target;
        toggleDropdown('new-project-dropdown');
    }],
    ["act_7", function invoke_closeDropdown_7(ev) {
        const _this = ev && ev.target;
        closeDropdown('new-project-dropdown');showCreateProjectModal();
    }],
    ["act_12", function invoke_openPendingPanel_12(ev) {
        const _this = ev && ev.target;
        openPendingPanel();
    }],
    ["act_17", function invoke_loadPendingInboxPanel_17(ev) {
        const _this = ev && ev.target;
        loadPendingInboxPanel();
    }],
    
    
    ["act_127", function invoke_closePendingPanel_127(ev) {
        const _this = ev && ev.target;
        closePendingPanel();
    }],
    ["act_128", function invoke_loadPendingShipments_128(ev) {
        const _this = ev && ev.target;
        loadPendingShipments();
    }],
    ["act_129", function invoke_onCancel_129(ev) {
        const _this = ev && ev.target;
        onCancel();
    }],
    ["act_130", function invoke_onKeepBoth_130(ev) {
        const _this = ev && ev.target;
        // 24.14-06 Task 2: conflict-modal.js is a separate entry bundle and
        // no longer publishes window.on*; the shell crosses over the DOM
        // bridge (names duplicated on purpose in conflict-modal.js), whose
        // receiver runs its own onKeepBoth (resolve + close).
        document.dispatchEvent(new CustomEvent('espejo:conflict-keep-both'));
    }],
    ["act_131", function invoke_onOverwrite_131(ev) {
        const _this = ev && ev.target;
        document.dispatchEvent(new CustomEvent('espejo:conflict-overwrite'));
    }],
    ["act_132", function invoke_closeChangesModal_132(ev) {
        const _this = ev && ev.target;
        closeChangesModal();
    }],
    // D-31: one delegated eye action reveals a credential in place. The value
    // is never read or logged here — only the input's type and the button's
    // accessible name change. act_131 is owned by the conflict modal and is
    // deliberately not reused.
    ["act_133", function invoke_revealCredential_133(ev) {
        const _this = ev && ev.target;
        const btn = _this && _this.closest ? _this.closest('[data-reveal-target]') : null;
        if (!btn) return;
        const field = document.getElementById(btn.dataset.revealTarget);
        if (!field || (field.type !== 'password' && field.type !== 'text')) return;
        const wasHidden = field.type === 'password';
        field.type = wasHidden ? 'text' : 'password';
        const label = wasHidden ? t('common.hide') : t('common.show');
        btn.setAttribute('aria-label', label);
        btn.setAttribute('title', label);
        btn.setAttribute('aria-pressed', wasHidden ? 'true' : 'false');
    }],
    
    ["act_135", function invoke_this_135(ev) {
        const _this = ev && ev.target;
        _this.parentElement.remove();
    }],
]);
