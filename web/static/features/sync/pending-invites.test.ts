/**
 * Flujo de invitaciones: una fila de `/api/network/shares` debe acabar en la
 * columna correcta y con las acciones correctas.
 *
 *  - solicitud de contacto entrante -> Conexiones, con Aceptar/Rechazar;
 *  - invitación de proyecto entrante -> Proyectos (aceptarla crea el remoto);
 *  - solicitud saliente (`direction="out"`) -> nunca accionable en local, y su
 *    transición a aceptada/rechazada es la señal de repintar contactos.
 */

import { describe, it, expect } from 'vitest';
import {
	isContactRequestShare,
	partitionPendingShares,
	outgoingRequestForDid,
	outgoingStatusChanges,
} from './pending-invites.js';

const contactIn = { id: 1, status: 'pending', direction: 'in', project_id: 0, project_name: 'Contacto', from_name: 'Maria', to_did: '' };
const projectIn = { id: 2, status: 'pending', direction: 'in', project_id: 42, project_name: 'Docu', from_name: 'Joan', folder_path: '/docu' };
const contactOut = { id: 3, status: 'pending', direction: 'out', project_id: 0, project_name: 'Contacto', from_name: 'Yo', to_did: 'did:ed25519:abc' };
const acceptedOut = { ...contactOut, status: 'accepted' };

describe('pending invitation classification', () => {
	it('detects the contact-request sentinel', () => {
		expect(isContactRequestShare(contactIn)).toBe(true);
		expect(isContactRequestShare(projectIn)).toBe(false);
		expect(isContactRequestShare(null)).toBe(false);
	});

	it('splits incoming contact requests from incoming projects', () => {
		const { contactRequests, incomingProjects, outgoing } = partitionPendingShares([contactIn, projectIn, contactOut, acceptedOut]);
		expect(contactRequests.map((s) => s.id)).toEqual([1]);
		expect(incomingProjects.map((s) => s.id)).toEqual([2]);
		expect(outgoing.map((s) => s.id)).toEqual([3]);
	});

	it('never offers actions on an outgoing request', () => {
		const { contactRequests, incomingProjects } = partitionPendingShares([contactOut]);
		expect(contactRequests).toEqual([]);
		expect(incomingProjects).toEqual([]);
	});

	it('finds the waiting request for a DID', () => {
		expect(outgoingRequestForDid([contactOut], 'did:ed25519:abc')).toBe(contactOut);
		expect(outgoingRequestForDid([contactOut], 'did:ed25519:other')).toBeNull();
		expect(outgoingRequestForDid([contactOut], '')).toBeNull();
		// A resolved request is no longer "waiting".
		expect(outgoingRequestForDid([acceptedOut], 'did:ed25519:abc')).toBeNull();
	});

	it('reports only the outgoing requests that stopped being pending', () => {
		const changed = outgoingStatusChanges([contactOut], [acceptedOut]);
		expect(changed).toHaveLength(1);
		expect(changed[0].status).toBe('accepted');
		// Still pending, or already resolved in both polls: no repaint trigger.
		expect(outgoingStatusChanges([contactOut], [{ ...contactOut }])).toEqual([]);
		expect(outgoingStatusChanges([acceptedOut], [acceptedOut])).toEqual([]);
		// Incoming rows never trigger the requester refresh.
		expect(outgoingStatusChanges([contactIn], [])).toEqual([]);
	});
});
