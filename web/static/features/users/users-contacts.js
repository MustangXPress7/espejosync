// 24.14-04 (D-24.14-06): contacts/users bodies moved verbatim out of
// app.js — same endpoints/payloads via apiRaw, same toast texts after ack
// (INV-12), same visible text/classes/styles (zero semantic change,
// D-24.14-07). No dependency bag: session/dashboard state comes from
// features/shell/app-state.js live bindings, HTTP/DOM helpers from
// core/ui/lib, and the still shell-resident server callees cross
// through synchronous document CustomEvents answered by the shell
// (transitional bridges, they die with the server domain in P6;
// removeRemoteProject is imported directly from sync-actions.js —
// CR-01 review fix: the deleted window.* shell left the old
// Promise.resolve() bridge a silent no-op).
//
// Contacts' separate store bundle (contacts.js) is untouched: its
// 'contacts-updated' event and reactive sync keep their own home; this
// module owns the shell surfaces (config list, connection hub, users).

import { apiRaw, contactsApi } from '../../core/api.js';
import { t, getLocale, translateError } from '../../lib/i18n.js';
import { copyToClipboard } from '../../core/clipboard.js';
import { escapeHtml } from '../../lib/escape.js';
import { confirmDangerous } from '../../ui/confirm.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { showToast } from '../../ui/toast.js';
import { closeModal, trapFocus } from '../../ui/modal-dropdown.js';
import { renderEmptyState, renderSkeletonCards, formatLastChecked, formatContactActivity, shortContactDID, shortContactURL } from '../../ui/render-helpers.js';
import { submitDidContact } from './did_dialog.js';
import { displayContactName } from './contact-name.js';
import { parseContactLink, CONTACT_SHARE_PREFIX } from './contact-link.js';
import { encodeBase64Url } from '../server/server-connections.js';
import { pendingSharesStore } from '../sync/shares-store.js';
import { renderPendingSharesInConexiones, renderPendingProjectShares } from '../sync/inbox-parking.js';
import { removeRemoteProject } from '../sync/sync-actions.js';
import { serverMode, currentUser, lastContactsCache, lastConnectionsCache, setLastContactsCache, setLastConnectionsCache } from '../shell/app-state.js';

// Transitional bridges to shell-resident loaders (die in P6). The shell
// answers these CustomEvents synchronously when they are dispatched.
function loadDashboardBridge() {
    document.dispatchEvent(new CustomEvent('espejo:load-dashboard'));
}

function loadServerDashboardBridge() {
    document.dispatchEvent(new CustomEvent('espejo:load-server-dashboard'));
}

let users = [];

// 23.10-02 T1: generar/copiar el enlace de contacto personal desde la tarjeta
// de identidad. Solo se genera tras opt-in del usuario (no se publica la
// dirección sin consentimiento).
export function showContactShareModal() {
    const modal = document.getElementById('contact-share-modal');
    if (!modal) return;
    const trigger = document.activeElement;
    const content = modal.querySelector('.modal-content');
    if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
    const optIn = document.getElementById('contact-share-optin');
    const cta = document.getElementById('contact-share-generate');
    const output = document.getElementById('contact-share-output');
    const copyBtn = document.getElementById('contact-share-copy');
    const link = document.getElementById('contact-share-link');
    if (optIn) optIn.checked = false;
    if (cta) cta.disabled = true;
    if (output) output.style.display = 'none';
    if (copyBtn) copyBtn.style.display = 'none';
    if (link) link.value = '';
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); trapFocus(modal); }
}

export function toggleContactShareOptIn(checked) {
    const cta = document.getElementById('contact-share-generate');
    if (cta) cta.disabled = !checked;
}

// Builds a fresh contact link from live identity + network status. Returns
// '' (after toasting the reason) on failure; never reads the share modal's
// field, so account-dialog/wizard callers always copy current data (INV-12).
export async function buildContactLink() {
    let did = '';
    let name = '';
    try {
        const ir = await apiRaw('/api/identity');
        if (ir.ok) {
            const ij = await ir.json().catch(() => ({}));
            did = ij.user_id || '';
            name = ij.display_name || ij.name || '';
        }
    } catch (e) { /* handled below */ }
    if (!did) {
        showToast(t('users.identity_read_error'), 'error');
        return '';
    }

    let tailcatAddr = '';
    let serverUrl = window.location.origin;
    try {
        const nr = await apiRaw('/api/network/status');
        if (nr.ok) {
            const nj = await nr.json().catch(() => ({}));
            tailcatAddr = (nj.details && nj.details.tailcat_addr) || nj.tailcat_addr || '';
            // Usa la IP de LAN para que el enlace sea alcanzable desde otros equipos.
            const lanIp = nj.lan_ip || (nj.details && nj.details.lan_ip) || '';
            const port = window.location.port || '9091';
            if (lanIp) {
                serverUrl = window.location.protocol + '//' + lanIp + ':' + port;
            }
        }
    } catch (e) { /* optional */ }

    // Tailcat debe estar activo para que el enlace lleve una dirección alcanzable
    // entre redes distintas. Sin tailcat_addr, el enlace no sirve fuera de LAN.
    if (!tailcatAddr) {
        showToast(t('users.tailcat_required_for_contact_link'), 'error');
        return '';
    }

    // tailcat_port: puerto real al que sirve el servidor HTTP de esta app
    // (el túnel tailcat reenvía a este mismo puerto).
    const tailcatPort = window.location.port || '9091';

    const payload = {
        v: 1,
        role: 'Contacto',
        did,
        name,
        server_url: serverUrl,
        tailcat_addr: tailcatAddr,
        tailcat_port: tailcatPort,
    };
    return CONTACT_SHARE_PREFIX + encodeBase64Url(JSON.stringify(payload));
}

export async function generateContactLink() {
    const optIn = document.getElementById('contact-share-optin');
    if (!optIn || !optIn.checked) return;

    const linkValue = await buildContactLink();
    if (!linkValue) return;
    const link = document.getElementById('contact-share-link');
    if (link) link.value = linkValue;
    const output = document.getElementById('contact-share-output');
    if (output) output.classList.remove('u-js-hidden'); output.style.display = '';
    const copyBtn = document.getElementById('contact-share-copy');
    if (copyBtn) copyBtn.classList.remove('u-js-hidden'); copyBtn.style.display = '';
    const cta = document.getElementById('contact-share-generate');
    if (cta) cta.disabled = true;
}

// Modal's own copy: copies exactly the generated field the user can see,
// then closes the share modal. Never called from account/wizard entries.
export function copyContactLink() {
    const input = document.getElementById('contact-share-link');
    if (!input || !input.value) {
        showToast(t('server.link_copy_error'), 'error');
        return;
    }
    const doClose = () => { setTimeout(() => closeModal('contact-share-modal'), 300); };
    copyToClipboard(input.value)
        .then(() => { showToast(t('users.contact_link_copied'), 'success'); doClose(); })
        .catch(() => { input.select(); showToast(t('server.link_copy_error'), 'error'); });
}

// Direct copy for the account dialog / wizard (act_93): builds fresh every
// time, never reads the modal field, and never returns silently —
// buildContactLink already toasted the reason when it returns ''.
export async function copyContactLinkDirect() {
    const linkValue = await buildContactLink();
    if (!linkValue) return;
    await copyToClipboard(linkValue)
        .then(() => showToast(t('users.contact_link_copied'), 'success'))
        .catch(() => showToast(t('server.link_copy_error'), 'error'));
}

export function bindTailcatRowActions(root) {
    if (!root) return;
    root.querySelectorAll('[data-action="contacts-copy-tailcat"]').forEach((btn) => {
        btn.addEventListener('click', async (e) => {
            e.stopPropagation();
            const fullAddr = e.currentTarget.dataset.tailcatAddr || '';
            if (!fullAddr) {
                showToast(t('users.tailcat_copy_failed'), 'error');
                return;
            }
            try {
                await copyToClipboard(fullAddr);
                showToast(t('users.tailcat_copied'), 'success');
            } catch {
                showToast(t('users.tailcat_copy_failed'), 'error');
            }
        });
    });
    root.querySelectorAll('[data-action="contacts-toggle-tailcat"]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
            e.stopPropagation();
            const row = e.currentTarget.closest('.contact-tailcat-row');
            if (!row) return;
            const valueEl = row.querySelector('.contact-tailcat-value');
            if (!valueEl) return;
            const willShow = valueEl.hasAttribute('hidden');
            if (willShow) {
                valueEl.removeAttribute('hidden');
                e.currentTarget.setAttribute('aria-pressed', 'true');
                e.currentTarget.textContent = t('users.tailcat_hide');
            } else {
                valueEl.setAttribute('hidden', '');
                e.currentTarget.setAttribute('aria-pressed', 'false');
                e.currentTarget.textContent = t('users.tailcat_reveal');
            }
        });
    });
}

// Users (unified: my contacts + all users)
export async function loadUsers() {
    try {
        const myGrid = document.getElementById('my-users-grid');
        const allGrid = document.getElementById('all-users-grid');
        if (myGrid) myGrid.innerHTML = renderSkeletonCards(3);
        if (allGrid) allGrid.innerHTML = renderSkeletonCards(3);
        const [allRes, contactsRes] = await Promise.all([apiRaw('/api/users'), apiRaw('/api/contacts')]);
        users = await allRes.json();
        const contacts = await contactsRes.json();
        renderMyUsers(contacts);
        renderAllUsers();
    } catch (e) { console.error('Users error:', e); }
}

function renderMyUsers(contacts) {
    const grid = document.getElementById('my-users-grid');
    if (!grid) return;
    if (!contacts || contacts.length === 0) {
        grid.innerHTML = renderEmptyState({ message: t('users.no_connected_users') });
        return;
    }
    grid.innerHTML = contacts.map(c =>
        `<div class="dash-card">
            <div class="dash-card-title">${escapeHtml(String(c.display_name || c.username || ''))}</div>
            <div class="dash-card-meta">${escapeHtml(t('users.direct_contact'))}</div>
        </div>`
    ).join('');
}

function renderAllUsers() {
    const grid = document.getElementById('all-users-grid');
    if (!grid) return;
    if (!users || users.length === 0) {
        grid.innerHTML = renderEmptyState({ message: t('users.no_registered_users') });
        return;
    }
    grid.innerHTML = users.map(u =>
        `<div class="dash-card">
            <div class="dash-card-title">${escapeHtml(String(u.username || ''))}</div>
            <div class="dash-card-meta"><span class="badge ${u.confirmed ? 'badge-success' : 'badge-warning'}">${u.confirmed ? t('users.status_active') : t('users.status_pending')}</span></div>
            <div style="margin-top:var(--space-3);display:flex;gap:var(--space-2);">
                ${currentUser && Number(u.id) === Number(currentUser.id) ? '' : `<button class="btn btn-danger btn-sm" data-action="user-delete" data-user-id="${escapeHtml(String(u.id))}">${escapeHtml(t('users.delete'))}</button>`}
            </div>
        </div>`
    ).join('');
}

export async function createUser() {
    const username = document.getElementById('new-username').value;
    const password = document.getElementById('new-password').value;
    if (!username || !password) { showToast(t('users.name_password_required'), 'warning'); return; }
    try {
        const response = await apiRaw('/api/users/create', {
            method: 'POST',
            body: JSON.stringify({ username, password }),
        });
        if (response.ok) {
            closeModal('create-user-modal');
            document.getElementById('new-username').value = '';
            document.getElementById('new-password').value = '';
            await loadUsers();
        } else {
            const error = await response.json().catch(() => ({}));
            showToast(translateError(error.error || error) || t('users.create_error'), 'error');
        }
    } catch (e) { showToast(translateError(e) || t('error.connection'), 'error'); }
}

export async function deleteUser(id) {
    if (!await ConfirmationModal.show(t('users.delete_confirm'))) return;
    try {
        const response = await apiRaw(`/api/users/delete?id=${id}`, { method: 'DELETE' });
        if (response.ok) await loadUsers();
        else {
            const error = await response.json().catch(() => ({}));
            showToast(translateError(error.error || error) || t('users.delete_error'), 'error');
        }
    } catch (e) { showToast(translateError(e) || t('error.connection'), 'error'); }
}

// 22.8-02 R4: los dos lados de lo que compartís con un contacto.
export function renderSharedProjects(data, contact) {
    const theirs = (data && data.their_projects_where_i_collaborate) || [];
    const mine = (data && data.my_projects_where_they_collaborate) || [];
    const isServer = !!(contact && (contact.kind === 'server'));

    // D-10: absence is stated explicitly instead of omitting the section.
    // One canonical label replaces the two former per-kind empty messages.
    if (theirs.length === 0 && mine.length === 0) {
        return '<div class="contact-shared-projects-empty"><em>' + escapeHtml(t('users.no_projects')) + '</em></div>';
    }

    const section = (title, items, role, actionFor) => `
        <div class="shared-projects-section">
            <div class="shared-projects-section-title">${title}</div>
            <ul class="shared-projects-list">
                ${items.length === 0
                    ? '<li class="shared-project-item"><span class="shared-project-name text-secondary">' + escapeHtml(t('users.none')) + '</span></li>'
                    : items.map(p => {
                        const activity = formatContactActivity(p.last_ping_at);
                        const action = actionFor ? actionFor(p) : '';
                        return `
                            <li class="shared-project-item" data-project-id="${p.id}">
                                <span class="shared-project-name">${escapeHtml(p.name || t('projects.project_number', { id: p.id }))}</span>
                                ${role ? `<span class="shared-project-role">${escapeHtml(role)}</span>` : ''}
                                <span class="shared-project-status${activity.active ? ' active' : ''}">${escapeHtml(activity.text)}</span>
                                ${action}
                            </li>`;
                    }).join('')}
            </ul>
        </div>`;

    // 22.10-03 (F-11, D-13): Desvincularse lives only on the contact-as-owner
    // side. Mine-side rows keep no button (that's Revocar's surface, F-17).
    // data-project-name is attribute-escaped at write and decoded back to raw
    // on read; every consumer re-escapes for its own sink.
    const leaveAction = (p) => `<button class="btn btn-secondary btn-sm" data-action="leave-shared-project" data-project-id="${p.id}" data-contact-id="${escapeHtml(String(contact.id || ''))}" data-project-name="${escapeHtml(p.name || '')}" title="${escapeHtml(t('users.leave_project_title'))}">${escapeHtml(t('users.leave_project'))}</button>`;

    if (isServer) {
        // 23.19-10 (Task 2): el servidor distingue entre proyectos que aloja
        // (el contacto es propietario) y proyectos a los que damos acceso.
        const revokeHostedAction = (p) => `<button class="btn btn-danger btn-sm" data-action="revoke-hosted-project" data-project-id="${p.id}" data-contact-id="${escapeHtml(String(contact.id || ''))}" data-project-name="${escapeHtml(p.name || '')}" title="${escapeHtml(t('server.remove_confirm_action') + ' ' + t('users.from_server_suffix'))}">${escapeHtml(t('server.remove_confirm_action'))}</button>`;
        return `<div class="contact-shared-projects">
            ${section(t('users.projects_they_own'), theirs, t('users.role_owner'), revokeHostedAction)}
            ${section(t('users.projects_they_access'), mine, t('users.role_collaborator'))}
        </div>`;
    }

    // 23.19-10 (Task 2): nombres de sección explícitos — pertenencia y propiedad
    // se dicen, no se infieren del orden de las listas.
    return `<div class="contact-shared-projects">
        ${section(t('users.owner_of_collab'), theirs, t('users.role_owner'), leaveAction)}
        ${section(t('users.collaborator_in'), mine, t('users.role_collaborator'))}
    </div>`;
}

// 22.11-05 (D-15 render, D-16): Mis conexiones inside the contact
// card/dropdown — no separate section. Dropdown content: the connection hub
// (shared projects via renderSharedProjects, pending Aceptar/Rechazar rows
// matched to this contact, connection origins/invite targets when the
// connections endpoint knows them) plus the info block (DID, tunnel
// server_url/tailcat, presence/last-seen, status with sin verificar until
// verified_at is set). Renders for every contact, including for a
// collaborator without own projects — bound to their contacts, never gated
// on ownership. Backend-carried fields only, escapeHtml on every string,
// full values in titles (T-22.11-11).
// 22.12-02 (D-05): the single hub paints the union Identidad/Servidor/
// Tailcat/Estado + proyectos on both sides. `shared` is the
// GET /api/contacts/:id/shared-projects payload (or null when the caller
// has none yet); the owner field set prevails with the Tailcat row always
// present when a tailcat address exists.
export function renderContactHub(contact, shared) {
    if (!contact) return '';
    const verifyBadge = contact.did
        ? (contact.verified_at
            ? ' <span class="badge-verified">' + escapeHtml(t('users.verified')) + '</span>'
            : ' <span class="badge-pending">' + escapeHtml(t('users.not_verified')) + '</span>')
        : '';
    const didRow = contact.did
        ? `<div class="contact-hub-row"><span class="label">${escapeHtml(t('users.identity_label'))}</span> <code title="${escapeHtml(contact.did)}">${escapeHtml(shortContactDID(contact.did))}</code>${verifyBadge}</div>`
        : '';
    const serverRow = contact.server_url
        ? `<div class="contact-hub-row"><span class="label">${escapeHtml(t('users.server_label'))}</span> <code title="${escapeHtml(contact.server_url)}">${escapeHtml(shortContactURL(contact.server_url))}</code></div>`
        : '';
    const tailcatAddr = typeof contact.tailcat_addr === 'string' ? contact.tailcat_addr.trim() : '';
    const tailcatRow = tailcatAddr
        ? `<div class="contact-hub-row contact-tailcat-row"><span class="label">${escapeHtml(t('users.tailcat_label'))}</span> <span class="contact-tailcat-state">${escapeHtml(t('users.tailcat_configured'))}</span><span class="contact-tailcat-actions"><button type="button" class="btn btn-secondary btn-sm" data-action="contacts-copy-tailcat" data-tailcat-addr="${escapeHtml(tailcatAddr)}">${escapeHtml(t('common.copy'))}</button><button type="button" class="btn btn-secondary btn-sm" data-action="contacts-toggle-tailcat" aria-pressed="false">${escapeHtml(t('users.tailcat_reveal'))}</button></span><code class="contact-tailcat-value" hidden>${escapeHtml(tailcatAddr)}</code></div>`
        : '';
    // presence is rendered inline in the card title row (compact single-line base)
    // Connections endpoint match is by real user id. Negative placeholder
    // remote_user_id rows (DID-pasted contacts) never match a local user —
    // their DID reconciliation is the LAN peer auto-cross, not this lookup.
    const conn = (contact.remote_user_id > 0) ? lastConnectionsCache.get(contact.remote_user_id) : undefined;
    let connRows = '';
    if (conn) {
        const origins = (conn.origin_projects || []).map(p => escapeHtml(p.name));
        const targets = (conn.targets || []).map(p => escapeHtml(p.name));
        if (origins.length) connRows += `<div class="contact-hub-row"><span class="label">${escapeHtml(t('users.collaborates_in'))}</span> ${origins.join(', ')}</div>`;
        if (targets.length) connRows += `<div class="contact-hub-row"><span class="label">${escapeHtml(t('users.invitable_to'))}</span> ${targets.join(', ')}</div>`;
        if (conn.last_activity) connRows += `<div class="contact-hub-row"><span class="label">${escapeHtml(t('users.last_activity'))}</span> ${escapeHtml(formatLastChecked(conn.last_activity))}</div>`;
    }
    // 22.12-02 (D-05): the projects section is part of the hub union, not a
    // second render. Absent payload (caller has none yet) renders no section.
    const isServerContact = !!(contact && (contact.kind === 'server'));
    let projectsHtml = '';
    if (shared && typeof shared === 'object') {
        projectsHtml = renderSharedProjects(shared, contact);
    }
    // "Doble desplegador": proyectos en común/alojados y red/dirección son dos
    // secciones colapsables independientes, cada una con su título.
    const proyectosContent = [connRows, projectsHtml].filter(Boolean).join('');
    const redContent = [didRow, serverRow, tailcatRow].filter(Boolean).join('');
    const projectsTitle = isServerContact ? t('users.hosted_projects') : t('users.shared_projects');
    let out = '';
    if (proyectosContent) {
        out += `<details style="margin-top:4px;"><summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">${escapeHtml(projectsTitle)}</summary><div style="margin-top:2px;">${proyectosContent}</div></details>`;
    }
    if (redContent) {
        out += `<details style="margin-top:4px;"><summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">${escapeHtml(t('users.network_and_address'))}</summary><div style="margin-top:2px;">${redContent}</div></details>`;
    }
    return out;
}

// 22.12-02 (D-18): the config-card dropdown (toggleContactSharedProjects /
// refreshContactSharedProjects / renderContactPendingRows) is retired with
// the trim — Configuración>Contactos is list + delete, and the Conexiones
// column cards render hub + projects inline (no expandable dropdown).

// 22.8-02 R4: Contacts management

export function bindLeaveSharedProjectButtons(root, contactId) {
    root.querySelectorAll('[data-action="leave-shared-project"]').forEach(btn => {
        btn.addEventListener('click', (e) => {
            leaveSharedProject(contactId, e.currentTarget);
        });
    });
    root.querySelectorAll('[data-action="revoke-hosted-project"]').forEach(btn => {
        btn.addEventListener('click', async (e) => {
            e.stopPropagation();
            const projectId = parseInt(e.currentTarget.dataset.projectId, 10);
            const projectName = e.currentTarget.dataset.projectName || t('users.this_project');
            if (isNaN(projectId)) return;
            if (!await ConfirmationModal.show(
                t('users.revoke_hosted_confirm', { name: projectName }),
                { title: t('server.remove_confirm_title'), confirmText: t('server.remove_confirm_action'), variant: 'danger' }
            )) return;
            document.dispatchEvent(new CustomEvent('espejo:revoke-from-server', { detail: { projectId } }));
        });
    });
}

// 22.10-03 (F-11, D-13/D-14): collaborator leave from the contact card.
// F-28 guard: theirs p.id is the OWNER's project id — it must NEVER travel
// as project_id to /api/projects/members (local table). The local handle is
// the hosted row, resolved with the backend's own match rule
// (project_id + tailcat_addr). Membership rows are untouched and the contact
// row is never deleted (two-level rule); the unlink reuses the existing
// removeRemoteProject flow (preview + purge modal + DELETE), no new endpoint.
async function leaveSharedProject(contactId, btn) {
    const ownerProjectId = parseInt(btn.dataset.projectId, 10);
    const projectName = btn.dataset.projectName || t('users.this_project');
    if (isNaN(ownerProjectId)) return;
    if (!await ConfirmationModal.show(
        t('users.leave_shared_confirm', { name: projectName }),
        { title: t('users.leave_project'), confirmText: t('users.leave_project'), variant: 'primary' }
    )) return;
    const contact = (lastContactsCache || []).find(c => c.id === contactId);
    const contactTailcat = contact ? (contact.tailcat_addr || '') : '';
    if (!contactTailcat) {
        showToast(t('users.no_contact_address'), 'warning');
        return;
    }
    let rows = [];
    try {
        const resp = await apiRaw('/api/remote-projects');
        if (resp.ok) rows = await resp.json().catch(() => []);
    } catch (e) { /* fall through to the no-match toast */ }
    const matches = (rows || []).filter(rp => !rp.revoked_at && rp.project_id === ownerProjectId && rp.tailcat_addr === contactTailcat);
    if (matches.length === 0) {
        showToast(t('users.remote_project_not_found_local'), 'warning');
        return;
    }
    if (matches.length > 1) {
        showToast(t('users.multiple_remote_matches'), 'warning');
        return;
    }
    await removeRemoteProject(matches[0].id);
    // Repaint the column: the row is gone (or the user cancelled, in
    // which case the repaint is a harmless no-op). The contact row stays —
    // deletion is a separate explicit action (two-level rule, D-14).
    try {
        loadDashboardBridge();
    } catch (e) { /* column refresh is best-effort */ }
}

// 22.8-02 R4: Contacts management
export async function loadContacts() {
    const listEl = document.getElementById('contacts-list');
    const countEl = document.getElementById('contacts-count');
    if (!listEl) return;

    try {
        const response = await apiRaw('/api/contacts');
        if (!response.ok) throw new Error('Failed to load contacts');
        const contacts = await response.json();
        // 22.10-03: share→contact matching renders from this payload.
        setLastContactsCache(contacts || []);
        try { document.dispatchEvent(new CustomEvent('espejo:refresh-server-toggles')); } catch (e) { /* best effort */ }

        if (countEl) countEl.textContent = t('users.contacts_count', { count: contacts.length });

        if (!contacts || contacts.length === 0) {
            listEl.innerHTML = renderEmptyState({ message: t('users.no_contacts_yet'), hint: t('users.no_contacts_hint') });
            return;
        }

        // 22.12-02 (D-18): Configuración>Contactos is list + delete ONLY.
        // Every operational action (hub, invite, accept/reject, rename,
        // alerts) lives in the Conexiones column. The connections fetch
        // below only keeps the shared hub cache warm for that column.
        let connByUser = new Map();
        try {
            const connResp = await apiRaw('/api/projects/connections');
            if (connResp.ok) {
                const conns = await connResp.json().catch(() => []);
                (conns || []).forEach(cn => {
                    connByUser.set(cn.user_id, cn);
                });
            }
        } catch (e) { /* cache stays as-is; the column refetches anyway */ }
        setLastConnectionsCache(connByUser);

        listEl.innerHTML = contacts.map(c => {
            // 22.12-02 (D-06): one clean user-identity name — a set human
            // name wins, a username-shaped or empty one falls back to the
            // short DID, never to a bare operator/collab id.
            const displayName = displayContactName(c);
            // 23.4-04 (D-6.1): use mutual delete with ConfirmationModal requiring typed input
            return `
                <div class="contact-card" data-contact-id="${c.id}">
                    <div class="contact-header">
                        <input type="text" class="contact-name-input" value="${escapeHtml(displayName)}" readonly data-original="${escapeHtml(displayName)}" />
                        <button class="btn btn-danger btn-sm contact-delete-btn" data-action="contact-delete-mutual" data-contact-id="${escapeHtml(String(c.id))}" title="${escapeHtml(t('users.delete_mutual_contact'))}">🗑</button>
                    </div>
                </div>
            `;
        }).join('');

        // 22.10-03: paint pending shares from the store after the cards
        // exist (the card paint above wipes previously injected nodes).
        renderPendingSharesInConexiones(pendingSharesStore.state);
        renderPendingProjectShares(pendingSharesStore.state);
    } catch (e) {
        console.error('Load contacts error:', e);
        listEl.innerHTML = renderEmptyState({ message: t('users.load_contacts_error'), hint: t('users.load_contacts_hint'), action: { variant: 'outline', dataAction: 'act_30', text: t('common.retry') } });
    }
}

// 22.12-02 (D-18): rename lives on the Conexiones card now — the helpers
// below work on both card kinds (config list keeps no edit button, but the
// functions stay shared). Every optional button is null-guarded: the
// dashboard card has no delete button and the config list has no edit one.
function contactCardOf(btn) {
    return btn ? btn.closest('.contact-card, .connection-card') : null;
}

function setCardBtnHidden(card, sel, hidden) {
    if (!card) return;
    const el = card.querySelector(sel);
    if (el) el.classList.toggle('hidden', hidden);
}

export function editContactName(contactId, btn) {
    const card = contactCardOf(btn);
    if (!card) return;
    const input = card.querySelector('.contact-name-input');
    const saveBtns = card.querySelector('.contact-save-btns');
    if (!input || !saveBtns) return;
    input.readOnly = false;
    input.focus();
    btn.classList.add('hidden');
    setCardBtnHidden(card, '.contact-alerts-btn', true);
    setCardBtnHidden(card, '.contact-delete-btn', true);
    saveBtns.classList.remove('hidden');
}

export function cancelContactEdit(contactId, btn) {
    const card = contactCardOf(btn);
    if (!card) return;
    const input = card.querySelector('.contact-name-input');
    const saveBtns = card.querySelector('.contact-save-btns');
    const editBtn = card.querySelector('.contact-edit-btn');
    if (!input || !saveBtns || !editBtn) return;
    input.value = input.dataset.original;
    input.readOnly = true;
    saveBtns.classList.add('hidden');
    editBtn.classList.remove('hidden');
    setCardBtnHidden(card, '.contact-alerts-btn', false);
    setCardBtnHidden(card, '.contact-delete-btn', false);
}

export async function saveContactName(contactId, btn) {
    const card = contactCardOf(btn);
    if (!card) return;
    const input = card.querySelector('.contact-name-input');
    if (!input) return;
    const newName = input.value.trim();
    if (!newName) {
        showToast(t('users.name_empty_warning'), 'warning');
        return;
    }
    try {
        const response = await apiRaw(`/api/contacts/${contactId}/name`, {
            method: 'PUT',
            body: JSON.stringify({ display_name: newName }),
        });
        if (response.ok) {
            input.dataset.original = newName;
            input.readOnly = true;
            card.querySelector('.contact-save-btns').classList.add('hidden');
            // HIGH-02 (code review): al guardar el nombre, editContactName()
            // habia ocultado el boton de alertas y solo cancelContactEdit() lo
            // restauraba. El flujo feliz del guardado dejaba el 🔔 invisible
            // hasta recargar. Mismo patron que cancelContactEdit: restaurarlo.
            setCardBtnHidden(card, '.contact-edit-btn', false);
            setCardBtnHidden(card, '.contact-alerts-btn', false);
            setCardBtnHidden(card, '.contact-delete-btn', false);
            showToast(t('users.name_updated'), 'success');
        } else {
            const err = await response.json().catch(() => ({}));
            showToast(translateError(err.error || err) || t('users.save_error'), 'error');
        }
    } catch (e) {
        showToast(translateError(e) || t('error.connection'), 'error');
    }
}

// 22.10-04 (F-20, D-04/D-25): +Nuevo Contacto DID paste dialog.
// 22.12-14 (G-22.12-2-2): the dialog is now DID-only — the name field was
// removed (rename stays on the contact itself via the existing PUT path), so
// the create payload carries no name key and the server derives the stored
// name itself (D-06 guard / DID-suffix default). Offline verifyUserId gate
// first — zero network calls before local validation. Creation goes through
// contactsApi (never raw api) on the Conexiones surface.
export function showAddContactDidModal() {
    const modal = document.getElementById('add-contact-did-modal');
    if (!modal) return;
    const didEl = document.getElementById('add-contact-did');
    const errEl = document.getElementById('add-contact-did-error');
    if (didEl) {
        didEl.value = '';
        didEl.removeAttribute('aria-invalid');
    }
    if (errEl) { errEl.textContent = ''; errEl.classList.add('hidden'); }
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    modal.classList.add('active');
    trapFocus(modal);
    if (didEl) didEl.focus();
}

export async function submitAddContactDid() {
    const didEl = document.getElementById('add-contact-did');
    const errEl = document.getElementById('add-contact-did-error');
    const fail = (msg) => {
        if (errEl) { errEl.textContent = msg; errEl.classList.remove('hidden'); }
        if (didEl) didEl.setAttribute('aria-invalid', 'true');
        showToast(msg, 'error');
    };
    // 22.12-14: refresh the pre-check cache before merging — a stale list used
    // to pre-warn (or worse, miss) a duplicate the server had already merged.
    let contacts = (typeof lastContactsCache !== 'undefined' && lastContactsCache) || [];
    try {
        const fresh = await contactsApi.list();
        if (Array.isArray(fresh)) {
            setLastContactsCache(fresh);
            contacts = fresh;
        }
    } catch (e) { /* refresh is best-effort; fall back to the cache */ }
    let result;
    try {
        const rawDid = didEl ? didEl.value : '';
        // 23.10-02 T2: un enlace de contacto (espejosync://contacto/...) lleva
        // DID + nombre + server_url + tailcat_addr + tailcat_port; un DID suelto
        // sigue yendo por el camino de Capa 1 sin cambios.
        const linkData = parseContactLink(rawDid);
        const did = linkData ? linkData.did : rawDid;
        const displayName = linkData ? (linkData.name || '') : '';
        result = await submitDidContact({
            did,
            displayName,
            existingContacts: contacts,
            createContact: (payload) => contactsApi.create(
                payload.remote_user_id,
                payload.display_name,
                linkData ? linkData.tailcat_addr : payload.tailcat_addr,
                payload.did,
                linkData ? linkData.server_url : '',
                linkData && linkData.tailcat_port ? parseInt(linkData.tailcat_port, 10) : 0
            ),
            inviteContact: async (created) => {
                if (created && created.id) {
                    try { await loadContacts(); } catch (e) { /* best effort */ }
                }
                // R3 (D-23.5-08): the backend delivers the contact request
                // (best-effort, async) — never call the project-invite
                // inviteContact() here: it requires an open project, so for
                // DID-only adds it was a silent no-op whose swallowed error
                // also defeated the dialog's honest-warning branch. Surface
                // the backend's own verdict instead: 'deferred' means no
                // reachable address is known yet.
                if (created && created.delivery === 'deferred') {
                    return {
                        ok: false,
                        delivered: false,
                        message: t('users.contact_saved_deferred'),
                    };
                }
                return { ok: true, delivered: true };
            },
        });
    } catch (e) {
        const msg = translateError((e && e.data && e.data.error) || e) || t('error.connection');
        fail(msg);
        return;
    }
    if (result.outcome === 'invalid') {
        // D-24: rejected with message plus example, nothing stored.
        fail(result.message);
        return;
    }
    closeModal('add-contact-did-modal');
    // 22.12-14: tone comes from the pure core (duplicate-merged is a notice,
    // never an error) so the copy and its styling cannot drift apart.
    showToast(result.message, result.tone || 'info');
    try {
        await loadContacts();
    } catch (e) { /* repaint is best-effort */ }
    // In server mode the dashboard owns the contact column; repaint it so a
    // DID added from the +Nuevo menu is visible and can be invited.
    if (serverMode) {
        try { loadServerDashboardBridge(); } catch (e) { /* best-effort */ }
    }
}

export async function deleteContact(contactId) {
    // La advertencia tiene que nombrar lo que se rompe de verdad, así que antes
    // de preguntar se le piden al backend los proyectos que comparten.
    let shared = null;
    try {
        const resp = await apiRaw('/api/contacts/' + contactId + '/shared-projects');
        if (resp.ok) shared = await resp.json();
    } catch (e) {
        // Sin el listado la advertencia sigue siendo explícita, solo menos concreta.
    }

    const names = shared
        ? [...(shared.my_projects_where_they_collaborate || []), ...(shared.their_projects_where_i_collaborate || [])].map(p => escapeHtml(p.name))
        : [];
    const affected = names.length ? ' ' + t('users.affected_projects', { names: names.join(', ') }) : '';

    const confirmed = await confirmDangerous({
        title: t('users.delete_contact_title'),
        message: t('users.delete_contact_message'),
        step2Title: t('users.delete_contact_confirm_title'),
        step2Message: t('users.delete_contact_confirm_message', { affected }),
        confirmLabel: t('users.delete_confirm_action'),
        cancelLabel: t('common.cancel'),
    });
    if (!confirmed) return;

    try {
        const response = await apiRaw(`/api/contacts?id=${contactId}`, { method: 'DELETE' });
        if (response.ok) {
            // 22.12-13 (G-22.12-2-5): el backend devuelve ahora la verdad por
            // superficie (proyectos remotos desvinculados, miembros revocados,
            // invitaciones canceladas); se muestra SU mensaje en lugar de un
            // texto de éxito fijo.
            let msg = t('users.contact_deleted');
            try {
                const body = await response.json();
                if (body && body.message) msg = translateError(body.message) || body.message;
            } catch (e) { /* sin cuerpo JSON: texto por defecto */ }
            showToast(msg, 'success');
            await loadContacts();
        } else {
            const err = await response.json().catch(() => ({}));
            showToast(translateError(err.error || err) || t('users.delete_error'), 'error');
        }
    } catch (e) {
        showToast(translateError(e) || t('error.connection'), 'error');
    }
}

// 23.4-04 (D-6.1): Mutual contact deletion with confirmation modal requiring typed input.
export async function deleteContactMutual(contactId) {
    // Fetch contact details for the confirmation message
    let contact = null;
    try {
        const contacts = (await apiRaw('/api/contacts/')).ok ? await (await apiRaw('/api/contacts/')).json() : [];
        contact = contacts.find(c => c.id === contactId);
    } catch (e) {
        // Continue without contact details
    }

    const serverName = contact ? escapeHtml(contact.display_name || t('users.this_server')) : t('users.this_contact');
    const hasServerUrl = contact && contact.server_url;

    const confirmed = await ConfirmationModal.show(
        t('users.delete_mutual_confirm', { suffix: hasServerUrl ? ' (' + t('users.server_prefix') + ': ' + serverName + ')' : '' }),
        { title: t('users.delete_mutual_title'), confirmText: t('users.delete'), requireInput: t('files.bulk_delete_confirm_word') }
    );
    if (!confirmed) return;

    try {
        const response = await apiRaw('/api/contacts?id=' + contactId, { method: 'DELETE' });
        if (response.ok) {
            let msg = t('users.contact_deleted_synced');
            try {
                const body = await response.json();
                if (body && body.message) msg = translateError(body.message) || body.message;
            } catch (e) { /* sin cuerpo JSON: texto por defecto */ }
            showToast(msg, 'success');
            await loadContacts();
            loadDashboardBridge();
            loadServerDashboardBridge();
        } else {
            const err = await response.json().catch(() => ({}));
            showToast(translateError(err.error || err) || t('users.delete_error'), 'error');
        }
    } catch (e) {
        showToast(translateError(e) || t('error.connection'), 'error');
    }
}
