/**
 * Conexiones — modelo puro de tarjetas a partir de contactos + proyectos compartidos.
 *
 * Replica el contrato de buildConnectionsCards (app.js) sin DOM ni fetch,
 * para que las tres verdades de la fase 23.2 sean testeables bajo vitest:
 *  (1) el contacto del propietario tras join aparece como tarjeta de Conexiones,
 *  (2) un contacto sin proyectos compartidos sigue apareciendo en el modelo,
 *  (3) los campos de tarjeta (displayName, isOwnerContact, peerAddress, …)
 *      se resuelven de forma determinista.
 *
 * esbuild inlines this module into dist/app.js (no second runtime copy).
 */

import { displayContactName } from '../users/contact-name.js';
import { isAcceptedContact } from './contact-state.js';

/**
 * Devuelve una copia filtrada de los contactos con id > 0, preservando el
 * orden recibido y descartando entradas nulas. No filtra por DID, por
 * remote_user_id negativo ni por tener proyectos compartidos: el propietario
 * recién unido debe aparecer aunque todavía no tenga actividad.
 */
export function selectConnectionContacts(contacts) {
    if (!Array.isArray(contacts)) return [];
    return contacts.filter(c => c && typeof c.id === 'number' && c.id > 0);
}

/**
 * peerAddress: hostname || ip || ''; añade ':port' solo si hay host y puerto.
 */
export function buildPeerAddress(peer) {
    if (!peer) return '';
    const host = (peer.hostname || peer.ip || '').trim();
    if (!host) return '';
    const port = peer.port ? ':' + peer.port : '';
    return host + port;
}

/**
 * sharedProjectCount: suma ambas direcciones tolerando undefined.
 */
export function countSharedProjects(shared) {
    if (!shared) return 0;
    const a = Array.isArray(shared.their_projects_where_i_collaborate)
        ? shared.their_projects_where_i_collaborate.length : 0;
    const b = Array.isArray(shared.my_projects_where_they_collaborate)
        ? shared.my_projects_where_they_collaborate.length : 0;
    return a + b;
}

/**
 * 23.19-09 (D-09): identity key of a contact — tailcat_addr then DID, never
 * server_url (which carries D-08 metadata, not an address). Null when the
 * contact has no usable identity.
 */
export function contactIdentityKey(contact) {
    if (!contact) return null;
    const tc = String(contact.tailcat_addr || '').trim();
    if (tc) return tc;
    const did = String(contact.did || '').trim();
    if (did) return did;
    return null;
}

/**
 * 23.19-09: pure model of the shared-projects payload for one contact. Both
 * directions merge and dedupe by project + identity (D-09), whether the caller
 * is an owner or a collaborator. A pending contact is hidden (returns null,
 * D-11). An empty result still reports hasProjects:false so the dropdown can
 * say "Sin proyectos" (D-10).
 */
export function buildContactSharedModel(contact, shared) {
    if (!contact || !isAcceptedContact(contact)) return null;
    const identity = contactIdentityKey(contact);
    const keyPrefix = identity || `contact:${contact.id}`;
    const seen = new Set();
    const projects = [];
    const append = (list) => {
        (Array.isArray(list) ? list : []).forEach(p => {
            if (!p) return;
            const key = `${p.id != null ? p.id : p.name}|${keyPrefix}`;
            if (seen.has(key)) return;
            seen.add(key);
            projects.push(p);
        });
    };
    append(shared && shared.their_projects_where_i_collaborate);
    append(shared && shared.my_projects_where_they_collaborate);
    return {
        peerKey: keyPrefix,
        contactId: contact.id,
        displayName: displayContactName(contact),
        hostedCount: projects.length,
        projects,
        hasProjects: projects.length > 0,
        isServer: (contact.kind || '') === 'server',
        isPending: false,
    };
}

/**
 * Construye el modelo de una tarjeta de conexión para un contacto.
 *
 * isOwnerContact es true cuando contact.did está presente y el contacto
 * proviene de un join: shared.owner_contact === true o connection.is_owner === true.
 */
export function buildConnectionCardModel(contact, shared, connection, peer, nameFor) {
    const isOwnerContact = !!contact.did &&
        (!!shared?.owner_contact || !!connection?.is_owner);
    const hasServerURL = !!contact.server_url;
    const peerAddress = buildPeerAddress(peer);
    const sharedProjectCount = countSharedProjects(shared);
    // 23.19-09: the same DID/tailcat identity grouping feeds the card and the
    // dropdown, whether the caller is an owner or just a collaborator.
    const sharedModel = buildContactSharedModel(contact, shared);
    const connectionLastActivity = connection && connection.last_activity
        ? new Date(connection.last_activity) : null;
    return {
        id: contact.id,
        displayName: nameFor ? nameFor(contact) : String(contact.display_name || contact.username || ''),
        hasServerURL,
        isOwnerContact,
        peerAddress,
        sharedProjectCount,
        // Deduped identity count; distinct from the raw two-direction sum.
        hostedCount: sharedModel ? sharedModel.hostedCount : 0,
        sharedIdentityKey: sharedModel ? sharedModel.peerKey : null,
        hasSharedProjects: !!(sharedModel && sharedModel.hasProjects),
        isServerContact: (contact.kind || '') === 'server',
        isPendingContact: !isAcceptedContact(contact),
        lastActivity: connectionLastActivity,
        peer,
    };
}

/**
 * Construye el view model de tarjetas: uno por contacto seleccionado,
 * resolviendo shared/connection/peer por id y por DID con los mismos
 * fallbacks que app.js (peersByDid.get(contact.did) luego
 * peerByContactId.get(contact.id)).
 */
export function buildConnectionsViewModel({ contacts, sharedByContactId, connectionsByUserId, peersByDid, peerByContactId, nameFor }) {
    const selected = selectConnectionContacts(contacts);
    return selected.map(contact => {
        const shared = sharedByContactId ? sharedByContactId.get(contact.id) : undefined;
        const connection = connectionsByUserId ? connectionsByUserId.get(contact.id) : undefined;
        let peer = undefined;
        if (contact.did && peersByDid) peer = peersByDid.get(contact.did);
        if (!peer && peerByContactId) peer = peerByContactId.get(contact.id);
        return buildConnectionCardModel(contact, shared, connection, peer, nameFor);
    });
}

/**
 * 23.5-01: ventana de presencia (D-23.5-02). 5 min de tráfico real sin
 * latidos: la presencia se deriva únicamente de last_seen_at.
 */
export const PRESENCE_WINDOW_MS = 5 * 60 * 1000;

/**
 * presenceStateFor: deriva el estado de alcanzabilidad de un last_seen_at.
 *
 *   - sin dato (null/undefined/vacío/inválido)  →  'nunca'      (— Nunca)
 *   - dentro de la ventana (<= windowMs)        →  'alcanzable' (● Alcanzable)
 *   - fuera de la ventana (> windowMs)          →  'sin-senal'  (○ Sin señal)
 *
 * Devuelve { state, lastSeen } con lastSeen como Date|null.
 */
export function presenceStateFor(lastSeenIso, nowMs, windowMs) {
    if (!lastSeenIso) return { state: 'nunca', lastSeen: null };
    const t = Date.parse(lastSeenIso);
    if (Number.isNaN(t)) return { state: 'nunca', lastSeen: null };
    return {
        state: (nowMs - t) <= windowMs ? 'alcanzable' : 'sin-senal',
        lastSeen: new Date(t),
    };
}

// 23.17.1 (D-08/A3): the address regex classifier is gone. The single active
// route is published by the backend as active_route.label; a remote_project
// address is display-only metadata and must never be turned into a transport
// guess in the client. No replacement helper: nothing to classify.

/**
 * D-09: the identity of a hosted-project peer is tailcat_addr (or DID),
 * never server_url — one owner can appear under several URLs over time.
 */
function findContactForRemoteProject(rp, contacts) {
    const list = Array.isArray(contacts) ? contacts : [];
    const contactId = rp.contact_id != null ? rp.contact_id
        : (rp.contactId != null ? rp.contactId : rp.contactID);
    if (contactId != null) {
        const byId = list.find(c => c && c.id === contactId);
        if (byId) return byId;
    }
    const tc = String(rp.tailcat_addr || '').trim();
    if (tc) {
        const byTc = list.find(c => c && String(c.tailcat_addr || '').trim() === tc);
        if (byTc) return byTc;
    }
    const did = String(rp.owner_did || '').trim();
    if (did) {
        const byDid = list.find(c => c && String(c.did || '').trim() === did);
        if (byDid) return byDid;
    }
    return null;
}

/**
 * Grouping key: tailcat_addr first, owner_did second, then the resolved
 * contact's own identity. Rows with no identity at all stay distinct with a
 * synthetic key; server_url is never used as an identity (D-09).
 */
function collaboratorIdentityKey(rp, contact, index) {
    const tc = String(rp.tailcat_addr || '').trim();
    if (tc) return tc;
    const did = String(rp.owner_did || '').trim();
    if (did) return did;
    if (contact) {
        const cTc = String(contact.tailcat_addr || '').trim();
        if (cTc) return cTc;
        const cDid = String(contact.did || '').trim();
        if (cDid) return cDid;
    }
    return rp.id != null ? `remote:${rp.id}` : `row:${index}`;
}

/**
 * buildCollaboratorModel: aggregates remote_projects by unique peer identity
 * (tailcat_addr / DID, never server_url), joins the contact by that same
 * identity and aggregates max(last_seen_at) for presence. Revoked rows and
 * rows matched to a pending contact are skipped (D-11).
 *
 * Returns one { peerKey, contactId, displayName, hostedCount, projects,
 * presence } per peer with at least one non-revoked hosted project. There is
 * no `transport` field: the active route is published by the backend.
 */
export function buildCollaboratorModel(contacts, remoteProjects, nowMs, windowMs, sharedByContactId) {
    const byPeer = new Map(); // key: unique identity (tailcat_addr or DID)
    (remoteProjects || []).forEach((rp, index) => {
        if (!rp || rp.revoked_at) return;
        const contact = findContactForRemoteProject(rp, contacts);
        // D-11: a pending contact is neither a member nor an owner.
        if (contact && !isAcceptedContact(contact)) return;
        const key = collaboratorIdentityKey(rp, contact, index);
        const prev = byPeer.get(key) || {
            projects: [],
            lastSeenMs: -Infinity,
            tailcatAddr: '',
            contact: null,
        };
        prev.projects.push(rp);
        if (rp.last_seen_at) {
            const t = Date.parse(rp.last_seen_at);
            if (!Number.isNaN(t) && t > prev.lastSeenMs) prev.lastSeenMs = t;
        }
        if (rp.tailcat_addr) prev.tailcatAddr = rp.tailcat_addr;
        if (contact) prev.contact = contact;
        byPeer.set(key, prev);
    });
    const models = [...byPeer.entries()].map(([key, v]) => {
        const contact = v.contact;
        const lastSeenIso = v.lastSeenMs === -Infinity ? null : new Date(v.lastSeenMs).toISOString();
        return {
            peerKey: key,
            contactId: contact ? contact.id : null,
            displayName: contact ? displayContactName(contact) : '',
            hostedCount: v.projects.length,
            projects: v.projects,
            presence: presenceStateFor(lastSeenIso, nowMs, windowMs),
        };
    });

    // 23.19-09: a collaborator's shared projects use the same identity key and
    // hostedCount as hosted rows. Add peers that only appear through the
    // shared-projects payload (accepted contacts only — D-11). Existing callers
    // pass no map, so the server dashboard is unchanged.
    const knownKeys = new Set(models.map(m => m.peerKey));
    const sharedEntries = sharedByContactId instanceof Map ? [...sharedByContactId.entries()] : [];
    sharedEntries.forEach(([id, shared]) => {
        const contact = (Array.isArray(contacts) ? contacts : []).find(c => c && c.id === id);
        const sm = buildContactSharedModel(contact, shared);
        if (!sm || knownKeys.has(sm.peerKey)) return;
        knownKeys.add(sm.peerKey);
        models.push({
            peerKey: sm.peerKey,
            contactId: sm.contactId,
            displayName: sm.displayName,
            hostedCount: sm.hostedCount,
            projects: sm.projects,
            presence: presenceStateFor(null, nowMs, windowMs),
        });
    });
    return models;
}

/**
 * isServerContact: true when the given contact is a hosted-project peer
 * (i.e. at least one remote_projects row belongs to this peer).
 *
 * Match is by tailcat_addr exact (primary) — never by contacts.server_url,
 * which holds D-08 metadata (share_id:...|origen:...|fecha:...) and is not
 * a real address. A trailing fallback matches a remote_project that carries
 * an explicit contact_id equal to contact.id, if present.
 *
 * Revoked (revoked_at) rows do not count: the peer is no longer hosted.
 */
export function isServerContact(contact, remoteProjects) {
    if (!contact || !Array.isArray(remoteProjects)) return false;
    return remoteProjects.some((rp) => {
        if (!rp || rp.revoked_at) return false;
        const cTc = String(contact.tailcat_addr || '').trim();
        const rTc = String(rp.tailcat_addr || '').trim();
        if (cTc && rTc && cTc === rTc) return true;
        if (contact.id != null && (rp.contact_id === contact.id || rp.contactId === contact.id || rp.contactID === contact.id)) return true;
        return false;
    });
}
