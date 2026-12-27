// Pending-share card renderer (22.12-review BL-03, D-09/D-10).
//
// BL-03: the card MUST NOT build inline onclick handlers from untrusted
// data. The old template interpolated invite project_name/from_name (LAN
// input, owner-controlled over the join flow) into a double-quoted HTML
// attribute while escaping only single quotes — a `"` closed the attribute
// and a trailing `\` defeated the quote escaping (stored XSS on render, no
// click needed). Names now travel in data-* attributes (escapeAttr) and the
// modal opens through addEventListener; values reach showAcceptShareModal
// via dataset (entities decoded) and paint through textContent there.
//
// Pure string builder plus a DOM-thin binder: the builder is vitest-covered
// in node; the binder needs only querySelectorAll/addEventListener/dataset.

import { escapeText, escapeAttr } from '../../lib/escape.js';
import { t } from '../../lib/i18n.js';

export function pendingShareCardHtml(s, _legacyUnknownSender) {
    const id = Number((s && s.id) || 0) || 0;
    // 23.17.1 (bug 2): el nombre del emisor viaja en la fila del share y debe
    // verse aunque aún no exista un contacto local — es justo el caso de una
    // solicitud entrante. El badge de origen desconocido queda reservado para
    // shares sin from_name. El argumento legado (_legacyUnknownSender) era
    // `!matchShareToContact`, que ocultaba un nombre perfectamente válido.
    const fromRaw = String((s && s.from_name) || '').trim();
    const from = escapeText(fromRaw);
    const senderUnknown = !fromRaw;
    // D-23.5-09: a contact-request share (project_id=0 / project_name="Contacto")
    // is an address-book entry, not a project folder. It must never render the
    // "Carpeta remota: /" line that produced the spurious "/" prompt.
    const isContactRequest = s && (s.isContactRequest || (s.project_id === 0 && s.project_name === 'Contacto'));

    if (isContactRequest) {
        const status = String((s && s.status) || 'pending').toLowerCase();
        let stateLabel = t('network.share_state_pending');
        let showActions = true;
        if (status === 'accepted') { stateLabel = t('network.share_state_accepted'); showActions = false; }
        else if (status === 'rejected') { stateLabel = t('network.share_state_rejected'); showActions = false; }
        else if (status === 'sent') { stateLabel = t('network.share_state_sent'); showActions = false; }

        const fromHtml = senderUnknown ? `<span class="badge-pending">${escapeText(t('network.share_unknown_origin'))}</span>` : from;
        const contactLabel = escapeText(t('network.contact_request'));
        const acceptLabel = escapeText(t('network.accept_request'));
        const rejectLabel = escapeText(t('network.reject_request'));
        const actions = showActions ? `
                <div class="dash-card-actions">
                    <button class="btn btn-primary btn-icon dash-icon-btn" data-testid="accept-share-btn" data-accept-share="${id}" data-project-name="Contacto" data-from-name="${escapeAttr((s && s.from_name) || '')}" title="${acceptLabel}" aria-label="${acceptLabel}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg></button>
                    <span class="dash-action-sep" aria-hidden="true"></span>
                    <button class="btn btn-danger btn-icon dash-icon-btn" data-testid="reject-share-btn" data-reject-share="${id}" title="${rejectLabel}" aria-label="${rejectLabel}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>
                </div>` : '';
        return `
            <div class="contact-pending-share contact-request dash-card-head" data-share-id="${id}" style="padding:4px 0;">
                <div class="dash-card-head-main">
                    <div class="dash-card-identity">
                        <span class="contact-pending-share-title" style="font-weight:600;">${contactLabel}</span>
                    </div>
                    <div class="dash-card-status">
                        <span>${escapeText(t('network.share_from'))} ${fromHtml}</span>
                        <span class="contact-request-state">${escapeText(stateLabel)}</span>
                    </div>
                </div>
                ${actions}
            </div>`;
    }

    const project = escapeText((s && s.project_name) || t('network.project_fallback'));
    const folder = escapeText((s && s.folder_path) || '');
    const acceptInviteLabel = escapeText(t('network.accept_invite'));
    const rejectInviteLabel = escapeText(t('network.reject_invite'));
    return `
        <div class="contact-pending-share dash-card-head" data-share-id="${id}" style="padding:4px 0;">
            <div class="dash-card-head-main">
                <div class="dash-card-identity">
                    <span class="contact-pending-share-title" style="font-weight:600;" title="${project}">${project}</span>
                </div>
                <div class="dash-card-status">
                    <span>${escapeText(t('network.share_from'))} ${senderUnknown ? `<span class="badge-pending">${escapeText(t('network.share_unknown_origin'))}</span>` : from}</span>
                    ${folder ? `<span title="${folder}">${folder}</span>` : ''}
                </div>
            </div>
            <div class="dash-card-actions">
                <button class="btn btn-primary btn-icon dash-icon-btn" data-testid="accept-share-btn" data-accept-share="${id}" data-project-name="${escapeAttr((s && s.project_name) || '')}" data-from-name="${escapeAttr((s && s.from_name) || '')}" title="${acceptInviteLabel}" aria-label="${acceptInviteLabel}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg></button>
                <span class="dash-action-sep" aria-hidden="true"></span>
                <button class="btn btn-danger btn-icon dash-icon-btn" data-testid="reject-share-btn" data-reject-share="${id}" title="${rejectInviteLabel}" aria-label="${rejectInviteLabel}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg></button>
            </div>
        </div>`;
}

export function bindShareCardActions(root, onAccept, onReject) {
    if (!root || typeof root.querySelectorAll !== 'function') return;
    root.querySelectorAll('[data-accept-share]').forEach((btn) => {
        btn.addEventListener('click', () =>
            onAccept(
                parseInt(btn.dataset.acceptShare, 10) || 0,
                btn.dataset.projectName || '',
                btn.dataset.fromName || '',
            ),
        );
    });
    root.querySelectorAll('[data-reject-share]').forEach((btn) => {
        btn.addEventListener('click', () =>
            onReject(parseInt(btn.dataset.rejectShare, 10) || 0),
        );
    });
}
