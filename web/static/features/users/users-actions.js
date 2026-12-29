// 24.14-04 (D-24.14-06): the contacts/users domain registers its own
// delegated actions. initUsersActions() installs the domain map through
// the single core helper (delegateActions: one click + one change
// listener, ev.target untouched) and is invoked from the shell beside
// initNetworkActions(). The historical act_N keys keep their names; the
// handlers ARE the bodies in users-contacts.js — no wrapper in app.js.
// Template context travels in escaped data-* attributes (user/contact/
// remote-user id) and is read from the dataset here, never interpolated
// into handler code (T-24.14-11). The contact-alerts bell stops
// propagation exactly like its former inline handler did, then crosses
// to the still shell-resident alerts panel through a document
// CustomEvent (transitional bridge, dies with the alerts domain).

import { delegateActions } from '../../core/actions.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
import { closeDropdown } from '../../ui/modal-dropdown.js';
import { closeMobileUserMenu } from '../ui/app-modals.js';
import { lock } from '../auth/auth-session.js';
import {
    showContactShareModal,
    toggleContactShareOptIn,
    generateContactLink,
    copyContactLink,
    copyContactLinkDirect,
    loadContacts,
    createUser,
    deleteUser,
    deleteContactMutual,
    editContactName,
    cancelContactEdit,
    saveContactName,
    showAddContactDidModal,
    submitAddContactDid,
} from './users-contacts.js';

void (false && (t('common.close') || translateError('') || getLocale()));

function actionEl(ev) {
    const t = ev && ev.target;
    return t && t.closest ? t.closest('[data-action]') : null;
}

function intDataset(el, key) {
    const n = parseInt(el && el.dataset ? el.dataset[key] : '', 10);
    return Number.isInteger(n) && n > 0 ? n : undefined;
}

export function initUsersActions() {
    delegateActions(new Map([
        ['act_2', () => { lock(); closeMobileUserMenu(); }],
        ['act_10', () => { closeDropdown('new-project-dropdown'); showAddContactDidModal(); }],
        ['act_15', () => showContactShareModal()],
        ['act_24', () => showContactShareModal()],
        ['act_30', () => loadContacts()],
        ['act_77', () => createUser()],
        ['act_83', () => submitAddContactDid()],
        // Checkbox: the real ev.target carries checked (single change
        // dispatch via the helper guard, exactly as the central entry did).
        ['act_90', (ev) => toggleContactShareOptIn(ev && ev.target ? ev.target.checked : false)],
        ['act_92', () => generateContactLink()],
        // act_93 (account dialog / wizard "Copiar mi enlace de contacto")
        // builds fresh and copies directly; the share modal's own copy
        // button keeps the field copy via its semantic action.
        ['act_93', () => copyContactLinkDirect()],
        ['contact-share-copy-link', () => copyContactLink()],
        ['user-delete', (ev) => {
            const el = actionEl(ev);
            const id = intDataset(el, 'userId');
            if (el && id) deleteUser(id);
        }],
        ['contact-delete-mutual', (ev) => {
            const el = actionEl(ev);
            const id = intDataset(el, 'contactId');
            if (el && id) deleteContactMutual(id);
        }],
        ['contact-edit', (ev) => {
            const el = actionEl(ev);
            const id = intDataset(el, 'contactId');
            if (el && id) editContactName(id, el);
        }],
        ['contact-save', (ev) => {
            const el = actionEl(ev);
            const id = intDataset(el, 'contactId');
            if (el && id) saveContactName(id, el);
        }],
        ['contact-cancel', (ev) => {
            const el = actionEl(ev);
            const id = intDataset(el, 'contactId');
            if (el && id) cancelContactEdit(id, el);
        }],
        ['contact-alerts', (ev) => {
            if (ev && typeof ev.stopPropagation === 'function') ev.stopPropagation();
            const el = actionEl(ev);
            if (!el) return;
            const remoteUserId = parseInt(el.dataset.remoteUserId || '', 10) || 0;
            document.dispatchEvent(new CustomEvent('espejo:open-contact-alerts', { detail: { remoteUserId, btnId: el.id || '' } }));
        }],
    ]));
}
