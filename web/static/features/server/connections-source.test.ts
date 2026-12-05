import { describe, it, expect } from 'vitest';
import {
    selectConnectionContacts,
    buildConnectionCardModel,
    buildConnectionsViewModel,
    presenceStateFor,
    buildCollaboratorModel,
    buildContactSharedModel,
    contactIdentityKey,
    PRESENCE_WINDOW_MS,
} from './connections-source.js';

const nameFor = (c) => c.display_name || c.username || `Usuario ${c.remote_user_id ?? '?'}`;

describe('selectConnectionContacts', () => {
    it('filtra contactos con id > 0 preservando el orden y descartando nulos', () => {
        const contacts = [
            null,
            { id: 0, display_name: 'Cero' },
            { id: 3, display_name: 'Tres' },
            { id: 1, display_name: 'Uno' },
            { id: 2, display_name: 'Dos', remote_user_id: -5 },
        ];
        expect(selectConnectionContacts(contacts)).toEqual([
            { id: 3, display_name: 'Tres' },
            { id: 1, display_name: 'Uno' },
            { id: 2, display_name: 'Dos', remote_user_id: -5 },
        ]);
    });

    it('no filtra por DID ni por proyectos compartidos (contacto sin actividad sigue)', () => {
        const contacts = [
            { id: 9, did: 'did:ed25519:x', remote_user_id: -1 },
            { id: 4, did: null, remote_user_id: 1 },
        ];
        expect(selectConnectionContacts(contacts)).toHaveLength(2);
    });
});

describe('buildConnectionCardModel', () => {
    it('contacto de propietario tras join: displayName, isOwnerContact, hasServerURL', () => {
        const contact = {
            id: 7,
            did: 'did:ed25519:owner',
            remote_user_id: 2,
            display_name: 'Owner',
            server_url: 'https://owner',
            tailcat_addr: 'tc…',
        };
        const shared = { owner_contact: true };
        const model = buildConnectionCardModel(contact, shared, undefined, undefined, nameFor);
        expect(model.displayName).toBe('Owner');
        expect(model.isOwnerContact).toBe(true);
        expect(model.hasServerURL).toBe(true);
    });

    it('contacto sin proyectos compartidos sigue apareciendo (no se filtra por actividad)', () => {
        const contact = { id: 5, display_name: 'Solo' };
        const model = buildConnectionCardModel(contact, undefined, undefined, undefined, nameFor);
        expect(model.id).toBe(5);
        expect(model.sharedProjectCount).toBe(0);
    });

    it('sharedProjectCount suma ambas direcciones y tolera undefined', () => {
        const contact = { id: 1 };
        const shared = {
            their_projects_where_i_collaborate: [1, 2],
            my_projects_where_they_collaborate: undefined,
        };
        const model = buildConnectionCardModel(contact, shared, undefined, undefined, nameFor);
        expect(model.sharedProjectCount).toBe(2);
    });

    it('peerAddress concatena host y puerto solo cuando hay host', () => {
        const contact = { id: 1 };
        const m1 = buildConnectionCardModel(contact, undefined, undefined, { hostname: 'lan.local', port: 5000 }, nameFor);
        expect(m1.peerAddress).toBe('lan.local:5000');

        const m2 = buildConnectionCardModel(contact, undefined, undefined, { hostname: 'lan.local' }, nameFor);
        expect(m2.peerAddress).toBe('lan.local');

        const m3 = buildConnectionCardModel(contact, undefined, undefined, { ip: '10.0.0.1', port: 5000 }, nameFor);
        expect(m3.peerAddress).toBe('10.0.0.1:5000');

        const m4 = buildConnectionCardModel(contact, undefined, undefined, {}, nameFor);
        expect(m4.peerAddress).toBe('');
    });

    it('isOwnerContact true también via connection.is_owner', () => {
        const contact = { id: 1, did: 'did:ed25519:x' };
        const model = buildConnectionCardModel(contact, undefined, { is_owner: true }, undefined, nameFor);
        expect(model.isOwnerContact).toBe(true);
    });

    it('isOwnerContact false sin did aunque shared diga owner_contact', () => {
        const contact = { id: 1, display_name: 'Normal' };
        const model = buildConnectionCardModel(contact, { owner_contact: true }, undefined, undefined, nameFor);
        expect(model.isOwnerContact).toBe(false);
    });
});

describe('buildConnectionsViewModel', () => {
    const contacts = [
        { id: 1, did: 'did:ed25519:a', display_name: 'Uno', server_url: 'https://a' },
        { id: 2, did: 'did:ed25519:b', display_name: 'Dos' },
        { id: 0, did: 'did:ed25519:zero', display_name: 'Cero' },
        null,
    ];
    const sharedByContactId = new Map([
        [1, { their_projects_where_i_collaborate: [1], my_projects_where_they_collaborate: [] }],
    ]);
    const connectionsByUserId = new Map([
        [2, { last_activity: '2026-01-01T00:00:00Z', is_owner: true }],
    ]);
    const peersByDid = new Map([
        ['did:ed25519:a', { hostname: 'peer-a', port: 9091 }],
    ]);
    const peerByContactId = new Map([
        [2, { hostname: 'peer-b-fallback', port: 9092 }],
    ]);

    it('descarta contactos con id 0 y nulos', () => {
        const models = buildConnectionsViewModel({
            contacts, sharedByContactId, connectionsByUserId, peersByDid, peerByContactId, nameFor,
        });
        expect(models.map(m => m.id)).toEqual([1, 2]);
    });

    it('resuelve peer primero por DID y luego por id (fallback)', () => {
        const models = buildConnectionsViewModel({
            contacts, sharedByContactId, connectionsByUserId, peersByDid, peerByContactId, nameFor,
        });
        const byId = new Map(models.map(m => [m.id, m]));
        expect(byId.get(1)?.peerAddress).toBe('peer-a:9091');
        expect(byId.get(2)?.peerAddress).toBe('peer-b-fallback:9092');
    });

    it('isOwnerContact via connection.is_owner y sharedProjectCount suma ambas direcciones', () => {
        const models = buildConnectionsViewModel({
            contacts, sharedByContactId, connectionsByUserId, peersByDid, peerByContactId, nameFor,
        });
        const byId = new Map(models.map(m => [m.id, m]));
        expect(byId.get(2)?.isOwnerContact).toBe(true);
        expect(byId.get(1)?.sharedProjectCount).toBe(1);
        expect(byId.get(2)?.sharedProjectCount).toBe(0);
    });
});

describe('presenceStateFor', () => {
    const now = 1_700_000_000_000; // 2023-11-14T22:13:20.000Z

    it('sin datos -> nunca', () => {
        expect(presenceStateFor(null, now, PRESENCE_WINDOW_MS)).toEqual({ state: 'nunca', lastSeen: null });
        expect(presenceStateFor(undefined, now, PRESENCE_WINDOW_MS)).toEqual({ state: 'nunca', lastSeen: null });
        expect(presenceStateFor('', now, PRESENCE_WINDOW_MS)).toEqual({ state: 'nunca', lastSeen: null });
        expect(presenceStateFor('not-a-date', now, PRESENCE_WINDOW_MS)).toEqual({ state: 'nunca', lastSeen: null });
    });

    it('dentro de la ventana (<= windowMs) -> alcanzable, incluido el borde exacto', () => {
        const iso = new Date(now - PRESENCE_WINDOW_MS).toISOString(); // exactamente windowMs atras
        expect(presenceStateFor(iso, now, PRESENCE_WINDOW_MS).state).toBe('alcanzable');

        const unoMsAntes = new Date(now - (PRESENCE_WINDOW_MS - 1)).toISOString();
        expect(presenceStateFor(unoMsAntes, now, PRESENCE_WINDOW_MS).state).toBe('alcanzable');
    });

    it('fuera de la ventana (> windowMs, un ms despues del borde) -> sin-senal', () => {
        const iso = new Date(now - PRESENCE_WINDOW_MS - 1).toISOString();
        expect(presenceStateFor(iso, now, PRESENCE_WINDOW_MS).state).toBe('sin-senal');
    });

    it('devuelve lastSeen como Date cuando hay dato valido', () => {
        const iso = '2026-10-27T10:00:00.000Z';
        const { lastSeen } = presenceStateFor(iso, now, PRESENCE_WINDOW_MS);
        expect(lastSeen).toBeInstanceOf(Date);
        expect(lastSeen!.toISOString()).toBe(iso);
    });
});

describe('23.19-09 — buildContactSharedModel: proyectos en común para colaboradores', () => {
    const accepted = { id: 12, display_name: 'Companero', tailcat_addr: 'tc-comp-1', did: 'did:ed25519:comp', verified_at: '2026-01-01T00:00:00Z' };

    it('un colaborador ve el proyecto en común con hostingCount y clave por tailcat_addr (nunca server_url)', () => {
        const shared = {
            their_projects_where_i_collaborate: [{ id: 7, name: 'Proyecto comun', server_url: 'https://10.0.0.1:9091' }],
            my_projects_where_they_collaborate: [],
        };
        const model = buildContactSharedModel(accepted, shared)!;
        expect(model.hasProjects).toBe(true);
        expect(model.hostedCount).toBe(1);
        expect(model.contactId).toBe(12);
        expect(model.peerKey).toBe('tc-comp-1');
        expect(model.peerKey).not.toContain('https://');
        expect(model.peerKey).not.toContain('10.0.0.1');
        expect(model.isServer).toBe(false);
        expect(model.isPending).toBe(false);
    });

    it('contacto servidor con proyectos alojados los agrupa por identidad', () => {
        const server = { ...accepted, kind: 'server', display_name: 'Servidor', tailcat_addr: 'tc-srv-1', did: 'did:ed25519:srv' };
        const shared = {
            their_projects_where_i_collaborate: [
                { id: 1, name: 'Alojado A', server_url: 'https://srv-a' },
                { id: 2, name: 'Alojado B', server_url: 'https://srv-b' },
            ],
            my_projects_where_they_collaborate: [],
        };
        const model = buildContactSharedModel(server, shared)!;
        expect(model.isServer).toBe(true);
        expect(model.hostedCount).toBe(2);
        expect(model.peerKey).toBe('tc-srv-1');
    });

    it('D-09: deduplica por proyecto + identidad aunque llegue en ambas direcciones', () => {
        const shared = {
            their_projects_where_i_collaborate: [{ id: 7, name: 'Comun' }],
            my_projects_where_they_collaborate: [{ id: 7, name: 'Comun' }, { id: 8, name: 'Otro' }],
        };
        const model = buildContactSharedModel(accepted, shared)!;
        expect(model.hostedCount).toBe(2);
        expect(model.projects.map(p => p.id)).toEqual([7, 8]);
    });

    it('D-11: contacto pendiente queda oculto aunque traiga proyectos', () => {
        const pending = { ...accepted, verified_at: '' };
        const shared = { their_projects_where_i_collaborate: [{ id: 7, name: 'Comun' }], my_projects_where_they_collaborate: [] };
        expect(buildContactSharedModel(pending, shared)).toBeNull();
    });

    it('D-10: sin proyectos reporta hasProjects false en lugar de omitir', () => {
        const model = buildContactSharedModel(accepted, {
            their_projects_where_i_collaborate: [],
            my_projects_where_they_collaborate: [],
        })!;
        expect(model.hasProjects).toBe(false);
        expect(model.hostedCount).toBe(0);
        expect(model.projects).toEqual([]);
    });

    it('contactIdentityKey usa tailcat_addr y DID, jamas server_url', () => {
        expect(contactIdentityKey({ server_url: 'https://x', tailcat_addr: '', did: 'did:ed25519:z' })).toBe('did:ed25519:z');
        expect(contactIdentityKey({ server_url: 'https://x', tailcat_addr: 'tc-1', did: 'did:ed25519:z' })).toBe('tc-1');
        expect(contactIdentityKey({ server_url: 'https://x' })).toBeNull();
    });
});

describe('buildCollaboratorModel con proyectos compartidos del colaborador', () => {
    const now = 1_700_000_000_000;
    const contact = { id: 12, display_name: 'Companero', tailcat_addr: 'tc-only-shared', did: 'did:ed25519:only', verified_at: '2026-01-01T00:00:00Z' };

    it('agrega un par que solo aparece via shared-projects con la misma identidad y hostedCount', () => {
        const shared = new Map([[12, {
            their_projects_where_i_collaborate: [{ id: 3, name: 'Comun' }],
            my_projects_where_they_collaborate: [],
        }]]);
        const model = buildCollaboratorModel([contact], [], now, PRESENCE_WINDOW_MS, shared);
        const peer = model.find(m => m.peerKey === 'tc-only-shared');
        expect(peer).toBeDefined();
        expect(peer!.contactId).toBe(12);
        expect(peer!.hostedCount).toBe(1);
        expect(peer!.presence.state).toBe('nunca');
    });

    it('no agrega contactos pendientes (D-11)', () => {
        const pending = { ...contact, verified_at: '' };
        const shared = new Map([[12, { their_projects_where_i_collaborate: [{ id: 3 }], my_projects_where_they_collaborate: [] }]]);
        expect(buildCollaboratorModel([pending], [], now, PRESENCE_WINDOW_MS, shared)).toHaveLength(0);
    });
});

describe('23.19-09 — tres nodos: colaborador ve servidor y persona en el desplegable', () => {
    it('ambas tarjetas del colaborador muestran proyectos compartidos con agrupacion por identidad', () => {
        const contacts = [
            { id: 1, display_name: 'Servidor custodio', kind: 'server', tailcat_addr: 'tc-custodian', did: 'did:ed25519:srv3', verified_at: '2026-01-01T00:00:00Z' },
            { id: 2, display_name: 'Companero', tailcat_addr: 'tc-companion', did: 'did:ed25519:person3', verified_at: '2026-01-01T00:00:00Z' },
        ];
        const serverShared = { their_projects_where_i_collaborate: [{ id: 77, name: 'Alojado' }], my_projects_where_they_collaborate: [] };
        const personShared = { their_projects_where_i_collaborate: [{ id: 77, name: 'Alojado' }, { id: 81, name: 'Comun' }], my_projects_where_they_collaborate: [] };

        const serverModel = buildConnectionCardModel(contacts[0], serverShared, undefined, undefined, nameFor);
        const personModel = buildConnectionCardModel(contacts[1], personShared, undefined, undefined, nameFor);

        expect(serverModel.isServerContact).toBe(true);
        expect(serverModel.hasSharedProjects).toBe(true);
        expect(serverModel.hostedCount).toBe(1);
        expect(serverModel.sharedIdentityKey).toBe('tc-custodian');
        expect(personModel.isServerContact).toBe(false);
        expect(personModel.hasSharedProjects).toBe(true);
        expect(personModel.hostedCount).toBe(2);
        expect(personModel.sharedIdentityKey).toBe('tc-companion');
        expect(personModel.sharedIdentityKey).not.toContain('https://');
    });
});

describe('buildCollaboratorModel', () => {
    const now = 1_700_000_000_000;
    const withinWindow = new Date(now - 60_000).toISOString(); // 1 min atras
    const outsideWindow = new Date(now - 600_000).toISOString(); // 10 min atras

    it('agrupa remote_projects por tailcat_addr (identidad unica) y agrega max(last_seen_at)', () => {
        const contacts = [];
        const remoteProjects = [
            { id: 1, server_url: 'https://lan-a', tailcat_addr: 'tc-a', owner_did: 'did:ed25519:a', last_seen_at: outsideWindow, revoked_at: null },
            { id: 2, server_url: 'https://tunnel-a', tailcat_addr: 'tc-a', owner_did: 'did:ed25519:a', last_seen_at: withinWindow, revoked_at: null },
            { id: 3, server_url: 'https://peer-b', tailcat_addr: 'tc-b', owner_did: 'did:ed25519:b', last_seen_at: outsideWindow, revoked_at: null },
        ];
        const model = buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS);
        expect(model).toHaveLength(2);
        const a = model.find(m => m.peerKey === 'tc-a')!;
        expect(a.hostedCount).toBe(2);
        expect(a.presence.state).toBe('alcanzable'); // max gana: uno dentro de ventana
        const b = model.find(m => m.peerKey === 'tc-b')!;
        expect(b.hostedCount).toBe(1);
        expect(b.presence.state).toBe('sin-senal');
    });

    it('D-09: mismo propietario con filas de distinto server_url pinta una sola tarjeta con hostedCount agregado', () => {
        const contacts = [{
            id: 12,
            display_name: 'Propietario unico',
            tailcat_addr: 'tc-owner-1',
            did: 'did:ed25519:owner-1',
            verified_at: '2026-01-01T00:00:00Z',
        }];
        const remoteProjects = [
            { id: 1, server_url: 'https://10.0.0.1:9091', tailcat_addr: 'tc-owner-1', last_seen_at: withinWindow, revoked_at: null },
            { id: 2, server_url: 'https://tunnel.example/proj', tailcat_addr: 'tc-owner-1', last_seen_at: outsideWindow, revoked_at: null },
        ];
        const model = buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS);
        expect(model).toHaveLength(1);
        expect(model[0].peerKey).toBe('tc-owner-1');
        expect(model[0].hostedCount).toBe(2);
        expect(model[0].contactId).toBe(12);
        expect(model[0].displayName).toBe('Propietario unico');
        expect(model[0].presence.state).toBe('alcanzable');
        // Nunca se agrupa ni se rotula por server_url (las filas crudas siguen
        // llevando esa metadata, pero la clave de la tarjeta es la identidad).
        expect(model[0].peerKey).not.toContain('https://');
        expect(model[0].peerKey).not.toContain('tunnel.example');
    });

    it('D-11: contacto pendiente no aparece como propietario ni colaborador', () => {
        const contacts = [{
            id: 9,
            display_name: 'Solicitud pendiente',
            tailcat_addr: 'tc-pending',
            did: 'did:ed25519:pending',
            verified_at: '',
        }];
        const remoteProjects = [
            { id: 1, server_url: 'https://peer-pending', tailcat_addr: 'tc-pending', last_seen_at: withinWindow, revoked_at: null },
        ];
        expect(buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS)).toHaveLength(0);
    });

    it('salta filas revoked_at', () => {
        const contacts = [];
        const remoteProjects = [
            { server_url: 'https://peer-x', tailcat_addr: '', last_seen_at: withinWindow, revoked_at: '2026-01-01T00:00:00Z' },
        ];
        expect(buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS)).toHaveLength(0);
    });

    it('une contacto por tailcat_addr exacto, nunca por server_url (D-08 metadata)', () => {
        const contacts = [
            {
                id: 42,
                display_name: 'Peer Uno',
                tailcat_addr: 'tc-addr-1',
                verified_at: '2026-01-01T00:00:00Z',
                server_url: 'share_id:99|origen:invitacion|fecha:2026-01-01T00:00:00Z', // D-08 metadato, no una URL real
            },
        ];
        const remoteProjects = [
            { server_url: 'https://10.0.0.1/project', tailcat_addr: 'tc-addr-1', last_seen_at: withinWindow, revoked_at: null },
        ];
        const model = buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS);
        expect(model).toHaveLength(1);
        expect(model[0].contactId).toBe(42);
        expect(model[0].displayName).toBe('Peer Uno');
        // El join NO uso server_url (el contacto tiene metadatos D-08 alla, no una direccion)
    });

    it('contacto sin tailcat_addr coincide nada: la clave sintetica nunca es server_url', () => {
        const contacts = [{ id: 1, display_name: 'Sin Tailcat', tailcat_addr: '', verified_at: '2026-01-01T00:00:00Z' }];
        const remoteProjects = [
            { id: 7, server_url: 'https://192.168.1.5/proj', tailcat_addr: '', last_seen_at: withinWindow, revoked_at: null },
        ];
        const model = buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS);
        expect(model).toHaveLength(1);
        expect(model[0].contactId).toBeNull();
        expect(model[0].displayName).toBe('');
        expect(model[0].peerKey).toBe('remote:7');
        expect(model[0].peerKey).not.toContain('https://');
    });

    it('sin datos en ningun proyecto -> nunca', () => {
        const contacts = [];
        const remoteProjects = [
            { server_url: 'https://peer-z', tailcat_addr: '', last_seen_at: null, revoked_at: null },
        ];
        const model = buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS);
        expect(model[0].presence.state).toBe('nunca');
    });

    it('salida del modelo no contiene contadores de bytes (D-23.5-03)', () => {
        const contacts = [{ id: 1, display_name: 'Uno', tailcat_addr: 'tc-1', verified_at: '2026-01-01T00:00:00Z' }];
        const remoteProjects = [
            { server_url: 'https://10.0.0.1/proj', tailcat_addr: 'tc-1', last_seen_at: withinWindow, revoked_at: null },
        ];
        const model = buildCollaboratorModel(contacts, remoteProjects, now, PRESENCE_WINDOW_MS);
        const json = JSON.stringify(model);
        expect(json).not.toContain('bytesUploaded');
        expect(json).not.toContain('bytesDownloaded');
        expect(json).not.toContain('bytes');
        expect(model[0].hostedCount).toBe(1);
        // 23.17.1 (D-08/A3): no transport is inferred from addresses.
        expect(model[0]).not.toHaveProperty('transport');
        expect(typeof model[0].presence).toBe('object');
    });
});
