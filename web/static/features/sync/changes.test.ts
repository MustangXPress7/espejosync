/**
 * 22.12-11 (tracer, Task 1): routing regression proof for the collaborator
 * sentenciador action leg (G-22.12-2-3 / G-22.12-2-4).
 *
 * Fails before the fix: source 'incoming' rows hit /api/sync/review then
 * /api/sync/decide (owner-only endpoints). After the fix they POST to
 * /api/remote-projects/incoming/decide and never touch the owner chain.
 * Source 'pending' rows keep the review->decide chain byte-identical.
 */

import { describe, it, expect, beforeEach, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
	apiPost: vi.fn(),
	apiGet: vi.fn().mockResolvedValue({ ok: true, json: async () => ({ changes: [] }) }),
	incomingDecide: vi.fn(),
	emitToast: vi.fn(),
	membersList: vi.fn().mockResolvedValue([]),
	transferOwnership: vi.fn(),
}));

vi.mock('../../core/api.js', () => ({
	api: { post: mocks.apiPost, get: mocks.apiGet },
	syncApi: {
		decide: (projectId: number, data: any) => mocks.apiPost('/sync/decide', { project_id: projectId, ...data }),
		review: (projectId: number) => mocks.apiGet(`/sync/review?project_id=${projectId}`),
		decisionMatrix: mocks.apiGet,
	},
	projectsApi: { members: { list: mocks.membersList }, transferOwnership: mocks.transferOwnership },
	remoteProjectsApi: { incomingDecide: mocks.incomingDecide, incomingDecideAll: mocks.apiPost },
}));

vi.mock('../../core/events.js', () => ({
	events: { on: vi.fn(), off: vi.fn(), emit: vi.fn() },
	EventType: { SYNC_INCOMING_CHANGES: 'SYNC_INCOMING_CHANGES' },
	emitToast: mocks.emitToast,
}));

vi.mock('../../core/store.js', () => {
	const sig = (initial: any) => {
		let value = initial;
		const s = () => value;
		s.set = (v: any) => { value = v; };
		return s;
	};
	return {
		signal: sig,
		computed: (fn: any) => fn,
		effect: vi.fn(),
	};
});

vi.mock('../../ui/confirm.js', () => ({ confirmDangerous: vi.fn() }));
// 23.19-07: changes.js now imports the modal helper for the read-only preview.
// modal.js is TypeScript-flavoured JS that only esbuild's `.js: ts` loader
// transpiles, so this suite (which never opens a modal) stubs the seam instead
// of asking vitest to parse interface declarations.
vi.mock('../../ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
// 24.14-03: changes.js imports trapFocus from modal-dropdown.js for the
// espejo:open-changes receiver; that module registers a document listener
// at import time, so this node-env suite stubs the seam like modal.js above.
vi.mock('../../ui/modal-dropdown.js', () => ({ trapFocus: vi.fn() }));

// Minimal DOM stub so panelContainer()/render() don't blow up under node
Object.defineProperty(globalThis, 'document', {
	value: {
		addEventListener: vi.fn(),
		getElementById: () => null,
		createElement: () => {
			let html = '';
			return {
				set textContent(v) {
					html = String(v ?? '')
						.replace(/&/g, '&amp;')
						.replace(/</g, '&lt;')
						.replace(/>/g, '&gt;')
						.replace(/"/g, '&quot;')
						.replace(/'/g, '&#39;');
				},
				get innerHTML() {
					return html;
				},
			};
		},
	},
	writable: true,
});

import { routeIncomingOrPending } from './route-incoming-or-pending.js';
import { executeAction, initSentenciador, selectAllVisible, toggleChangeSelection, getSelectedChanges, clearSelection, allowedRowActions, rejectionReasonLabel, sendNoteLabel, getMatrix } from './changes.js';

const incomingChange = {
	change_id: 42,
	type: 'upload' as const,
	path: 'scene.prproj',
	status: 'pending' as const,
	conflict: false,
	source: 'incoming' as const,
	allowed_actions: ['accept', 'reject'],
};

const pendingChange = {
	change_id: 7,
	type: 'upload' as const,
	path: 'notes.txt',
	status: 'pending' as const,
	conflict: false,
	source: 'pending' as const,
	allowed_actions: ['accept', 'reject'],
};

beforeEach(async () => {
	vi.clearAllMocks();
	mocks.apiGet.mockResolvedValue({ ok: true, json: async () => ({ changes: [] }) });
	mocks.membersList.mockResolvedValue([]);
	// Set up project context as initSentenciador would
	await initSentenciador(1, 'collaborator');
});

describe('routeIncomingOrPending', () => {
	it('returns "incoming" for source="incoming" rows', () => {
		expect(routeIncomingOrPending(incomingChange)).toBe('incoming');
	});

	it('returns "pending" for source="pending" rows', () => {
		expect(routeIncomingOrPending(pendingChange)).toBe('pending');
	});

	it('defaults to "pending" when source is absent (owner rows)', () => {
		const noSource = { ...pendingChange, source: undefined };
		expect(routeIncomingOrPending(noSource)).toBe('pending');
	});
});

describe('executeAction routing', () => {
	it('incoming row: calls incomingDecide, never /sync/review or /sync/decide', async () => {
		await executeAction(incomingChange, 'accept');

		expect(mocks.incomingDecide).toHaveBeenCalledTimes(1);
		expect(mocks.incomingDecide).toHaveBeenCalledWith({ id: 42, decision: 'accept' });
		// api.post is used for /sync/review and /sync/decide — neither may fire for incoming rows
		expect(mocks.apiPost).not.toHaveBeenCalled();
	});

	it('incoming row reject: sends decision=reject', async () => {
		await executeAction(incomingChange, 'reject');

		expect(mocks.incomingDecide).toHaveBeenCalledWith({ id: 42, decision: 'reject' });
	});

	it('pending row: calls /sync/decide only (definitive in one call), never the retired /sync/review or incomingDecide', async () => {
		await initSentenciador(1, 'owner');
		await executeAction(pendingChange, 'approve');

		// /api/sync/review was retired (24.7-10, DELETE.md): its 404 meant
		// the owner's decision was never sent. Decide now applies/rejects
		// a pending row in a single POST.
		expect(mocks.apiPost).not.toHaveBeenCalledWith('/sync/review', expect.anything());
		expect(mocks.apiPost).toHaveBeenCalledTimes(1);
		expect(mocks.apiPost).toHaveBeenCalledWith(
			'/sync/decide',
			{ project_id: 1, change_id: 7, decision: 'approve' },
		);
		expect(mocks.incomingDecide).not.toHaveBeenCalled();
	});

	it('pending row reject: sends decision=reject', async () => {
		await initSentenciador(1, 'owner');
		await executeAction(pendingChange, 'reject');

		expect(mocks.apiPost).toHaveBeenCalledWith(
			'/sync/decide',
			{ project_id: 1, change_id: 7, decision: 'reject' },
		);
		expect(mocks.incomingDecide).not.toHaveBeenCalled();
	});
});

describe('transfer_ownership accept-only (D-03/INV-13)', () => {
	// Virtual crown row: no DB row; change_id=-1; only `accept` offered.
	const crownChange = {
		change_id: -1,
		type: 'transfer_ownership' as const,
		path: 'Transferir propiedad del proyecto',
		status: 'offered' as const,
		conflict: false,
		source: 'pending' as const,
		allowed_actions: ['accept'],
		new_owner_user_id: '2',
	};

	it('allowedRowActions returns exactly [accept]; no reject rendered', () => {
		expect(allowedRowActions(crownChange)).toEqual(['accept']);
	});

	it('accept -> projectsApi.transferOwnership -> /api/projects/transfer-ownership, NOT /sync/decide', async () => {
		await initSentenciador(1, 'owner');
		await executeAction(crownChange, 'accept');

		// projectsApi.transferOwnership POSTs /api/projects/transfer-ownership
		// (core/api.ts); accept-only crown row; gateMW.
		expect(mocks.transferOwnership).toHaveBeenCalledTimes(1);
		expect(mocks.transferOwnership).toHaveBeenCalledWith(1, '2');

		// syncApi.decide NOT called; no change_id=-1 POST; no /sync/decide
		expect(mocks.apiPost).not.toHaveBeenCalledWith('/sync/decide', expect.anything());
		expect(mocks.apiPost).not.toHaveBeenCalledWith('/sync/decide', expect.objectContaining({ change_id: -1 }));
		expect(mocks.apiPost).not.toHaveBeenCalledWith('/api/sync/decide', expect.anything());
		expect(mocks.incomingDecide).not.toHaveBeenCalled();
	});

	it('no change_id=-1 + reject path: reject is not offered and never POSTs /sync/decide', async () => {
		await initSentenciador(1, 'owner');

		// `reject` is not in allowed_actions and no reject branch exists;
		// a stale caller cannot reach /api/sync/decide for change_id=-1.
		expect(allowedRowActions(crownChange)).not.toContain('reject');
		await executeAction(crownChange, 'reject');

		expect(mocks.transferOwnership).not.toHaveBeenCalled();
		expect(mocks.apiPost).not.toHaveBeenCalledWith('/sync/decide', expect.objectContaining({ change_id: -1, decision: 'reject' }));
		expect(mocks.apiPost).not.toHaveBeenCalledWith('/sync/decide', expect.anything());
		expect(mocks.incomingDecide).not.toHaveBeenCalled();
	});
});

describe('composite selection key (G-22.12-3-1)', () => {
	// pendingChange (id 7) and incomingChange (id 42) carry distinct sources;
	// the colliding-id case below reuses id 42 in both sources.
	const collidingPending = { ...incomingChange, change_id: 42, source: 'pending' as const, default_action: 'cancel' as const, allowed_actions: ['cancel'] };
	const collidingIncoming = { ...incomingChange, change_id: 42, source: 'incoming' as const, default_action: 'accept' as const };

	it('selectAllVisible selects every visible row when change_id collides across sources', async () => {
		mocks.apiGet.mockResolvedValue({ changes: [collidingPending, collidingIncoming] });
		await initSentenciador(1, 'collaborator');

		selectAllVisible();
		expect(getSelectedChanges()().size).toBe(2);
	});

	it('toggleChangeSelection keys by change_id|source so colliding ids coexist', () => {
		clearSelection();
		toggleChangeSelection('42|pending');
		toggleChangeSelection('42|incoming');
		expect(getSelectedChanges()().size).toBe(2);
		expect(getSelectedChanges()().has('42|pending')).toBe(true);
		expect(getSelectedChanges()().has('42|incoming')).toBe(true);

		toggleChangeSelection('42|pending');
		expect(getSelectedChanges()().size).toBe(1);
		expect(getSelectedChanges()().has('42|incoming')).toBe(true);
	});

	it('apply-default resolves each selected row by change_id+source and applies its own default_action', async () => {
		mocks.apiGet.mockResolvedValue({ changes: [collidingPending, collidingIncoming] });
		await initSentenciador(1, 'collaborator');

		selectAllVisible();
		const selected = Array.from(getSelectedChanges()());
		for (const key of selected) {
			const [rawId, rawSource] = key.split('|');
			const change = [collidingPending, collidingIncoming].find(c => String(c.change_id) === rawId && c.source === rawSource);
			if (change) {
				await executeAction(change, change.default_action);
			}
		}
		// pending (own upload): default cancel is a local toast, no API call
		// incoming: default accept routes to the collaborator's own endpoint
		expect(mocks.incomingDecide).toHaveBeenCalledTimes(1);
		expect(mocks.incomingDecide).toHaveBeenCalledWith({ id: 42, decision: 'accept' });
		expect(mocks.apiPost).not.toHaveBeenCalled();
	});
});

describe('loadMatrix parameterization (G-22.12-3-11)', () => {
	it('initSentenciador passes projectId/role straight through to loadMatrix — project A then B each open their own matrix', async () => {
		await initSentenciador(1, 'owner');
		expect(mocks.apiGet).toHaveBeenLastCalledWith(1, 'owner', undefined);

		await initSentenciador(2, 'collaborator', 'gid-b');
		expect(mocks.apiGet).toHaveBeenLastCalledWith(2, 'collaborator', 'gid-b');
	});

	// Owner UAT: rejecting a change in project A, then opening the panel as
	// collaborator in project B, painted A's stale rejected row. Every open
	// now clears the previous matrix/selection first, so while B loads (or
	// if B fails) nothing of A is on screen.
	it('reopening for another project clears the previous matrix before loading', async () => {
		mocks.apiGet.mockResolvedValueOnce({
			project_id: 1, role: 'owner', user_id: 'owner',
			changes: [{ ...pendingChange, status: 'rejected', allowed_actions: [] }],
			capabilities: {},
		});
		await initSentenciador(1, 'owner');
		expect(getMatrix()()).not.toBeNull();

		let resolveB: (v: any) => void = () => {};
		mocks.apiGet.mockImplementationOnce(() => new Promise((res) => { resolveB = res; }));
		const opening = initSentenciador(1, 'collaborator', 'gid-b');
		expect(getMatrix()()).toBeNull();
		resolveB({ project_id: 1, role: 'collaborator', user_id: 'yo', changes: [], capabilities: {} });
		await opening;
		expect(getMatrix()()?.changes).toEqual([]);
	});
});

// 23.17.1-12 (WR-02 / INV-12): the decision toast names the canonical state
// only when the backend actually published one from /api/sync/decide.
describe('decision toast state', () => {
	beforeEach(() => {
		mocks.apiPost.mockImplementation((url: string) => {
			if (url === '/sync/decide') return Promise.resolve({ status: 'applied', message: 'change approved' });
			return Promise.resolve({ ok: true });
		});
	});

	it('names applied from the state returned by /sync/decide', async () => {
		await initSentenciador(1, 'owner');
		await executeAction(pendingChange, 'approve');

		expect(mocks.emitToast).toHaveBeenCalledWith(
			'success',
			expect.stringContaining('Cambio registrado: En el árbol canónico del custodio'),
		);
	});

	it('names rejected from the state returned by /sync/decide', async () => {
		mocks.apiPost.mockImplementation((url: string) => {
			if (url === '/sync/decide') return Promise.resolve({ status: 'rejected', message: 'change rejected' });
			return Promise.resolve({ ok: true });
		});
		await initSentenciador(1, 'owner');
		await executeAction(pendingChange, 'reject');

		expect(mocks.emitToast).toHaveBeenCalledWith(
			'success',
			expect.stringContaining('Cambio registrado: Rechazado por la autoridad; el workspace conserva la copia'),
		);
	});

	it('keeps the honest generic ack when the response carries no status', async () => {
		mocks.apiPost.mockImplementation((url: string) => {
			if (url === '/sync/decide') return Promise.resolve({ message: 'change approved' });
			return Promise.resolve({ ok: true });
		});
		await initSentenciador(1, 'owner');
		await executeAction(pendingChange, 'approve');

		expect(mocks.emitToast).toHaveBeenCalledWith('success', 'Cambio registrado por el custodio');
	});
});

// 23.17.1-12 (IN-01): the action->capability intersection holds no inert
// entries. allowed_actions is the row gate and cancel is the only filtered
// action; no exclude/host/manage_rules buttons can be rendered.
describe('allowed_actions row intersection', () => {
	it('offers the valid actions and never offers cancel', async () => {
		await initSentenciador(1, 'owner');
		const row = { ...pendingChange, allowed_actions: ['accept', 'reject', 'cancel'] };

		expect(allowedRowActions(row)).toEqual(['accept', 'reject']);
	});
});

describe('decide verb + honest state (C-13/D-24.3-02)', () => {
	it('decides with a single POST /sync/decide; the retired /sync/review never fires (no GET either)', async () => {
		await initSentenciador(1, 'owner');
		await executeAction(pendingChange, 'approve');

		expect(mocks.apiPost).toHaveBeenCalledWith('/sync/decide', { project_id: 1, change_id: 7, decision: 'approve' });
		expect(mocks.apiPost).not.toHaveBeenCalledWith(expect.stringContaining('/sync/review'), expect.anything());
		expect(mocks.apiGet).not.toHaveBeenCalledWith(expect.stringContaining('/sync/review'));
	});
});

// 24.7-12: la UI muestra al colaborador el motivo del rechazo cuando su
// cambio es rechazado, para que sepa que no fue aprobado y pueda volver a
// plantearlo (sin crear un cambio nuevo observable).
describe('rejectionReasonLabel (24.7-12)', () => {
	it('devuelve el motivo de rechazo cuando el cambio está rechazado y tiene motivo', () => {
		const rejected = {
			...pendingChange,
			status: 'rejected',
			rejection_reason: 'no encaja en el alcance del proyecto',
		};
		expect(rejectionReasonLabel(rejected)).toContain('no encaja en el alcance del proyecto');
	});

	it('devuelve cadena vacía cuando el cambio no está rechazado aunque tenga motivo', () => {
		const pending = { ...pendingChange, rejection_reason: 'algún motivo' };
		expect(rejectionReasonLabel(pending)).toBe('');
	});

	it('devuelve cadena vacía cuando el cambio está rechazado sin motivo', () => {
		const rejected = { ...pendingChange, status: 'rejected', rejection_reason: '' };
		expect(rejectionReasonLabel(rejected)).toBe('');
	});

	it('devuelve cadena vacía para entrada vacía', () => {
		expect(rejectionReasonLabel(null)).toBe('');
		expect(rejectionReasonLabel(undefined)).toBe('');
	});
});

describe('sendNoteLabel (24.19-03)', () => {
	it('muestra la nota de envío cuando existe', () => {
		const change = { ...pendingChange, details: 'nuevo etalonaje, escena 3' };
		expect(sendNoteLabel(change)).toContain('Nota de envío:');
		expect(sendNoteLabel(change)).toContain('nuevo etalonaje, escena 3');
	});

	it('no muestra nota cuando details está vacío', () => {
		expect(sendNoteLabel({ ...pendingChange, details: '' })).toBe('');
		expect(sendNoteLabel({ ...pendingChange, details: '   ' })).toBe('');
	});

	it('no confunde descripciones automáticas con nota del colaborador', () => {
		expect(sendNoteLabel({ ...pendingChange, details: 'Subir clips/escena3.mov' })).toBe('');
		expect(sendNoteLabel({ ...pendingChange, details: 'Eliminar clips/old.mov' })).toBe('');
		expect(sendNoteLabel({ ...pendingChange, details: 'Mover a/b.mov → c/d.mov' })).toBe('');
	});

	it('devuelve cadena vacía para entrada vacía', () => {
		expect(sendNoteLabel(null)).toBe('');
		expect(sendNoteLabel(undefined)).toBe('');
	});
});
