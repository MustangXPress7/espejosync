// 24.14-04 (D-24.14-06): the network/readiness/TLS domain registers its
// own delegated actions. initNetworkActions() installs the domain map
// through the single core helper (delegateActions: one click + one change
// listener, ev.target untouched) and is invoked from the shell beside
// initProjectsActions(). The historical act_N keys keep their names; the
// handlers ARE the bodies in network-polling.js — no wrapper in app.js.

import { delegateActions } from '../../core/actions.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
// i18n module wired for D-24.17-04 consistency; no user-visible strings in this action map.
void (0 && t('') && translateError('') && getLocale());
import { closeModal } from '../../ui/modal-dropdown.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import {
    showNetworkStatusModal,
    copyTailcatAddr,
    toggleTailcat,
    saveLanInviteHost,
    networkAction,
    regenerateTLSCert,
    downloadCACert,
    saveCustomTLSCerts,
    refreshNetworkStatus,
    forceNetworkReconnect,
} from './network-polling.js';

export function initNetworkActions() {
    delegateActions(new Map([
        ['act_5', () => showNetworkStatusModal()],
        ['act_27', () => copyTailcatAddr()],
        ['act_28', () => toggleTailcat()],
        ['act_52', () => saveLanInviteHost()],
        ['act_53', () => networkAction('firewall')],
        ['act_54', async () => {
            // D-25.5-13: regenerating invalidates cert_fp-signed invites and installed CAs.
            const ok = await ConfirmationModal.show(t('network.regenerate_tls_confirm'));
            if (!ok) return;
            await regenerateTLSCert();
        }],
        ['act_55', () => downloadCACert()],
        ['act_56', () => networkAction('tls_enable')],
        ['act_57', () => networkAction('tls_disable')],
        ['act_58', (ev) => saveCustomTLSCerts(ev && ev.target)],
        ['act_120', () => refreshNetworkStatus()],
        ['act_121', () => forceNetworkReconnect()],
        ['act_123', () => closeModal('network-status-modal')],
    ]));
}
