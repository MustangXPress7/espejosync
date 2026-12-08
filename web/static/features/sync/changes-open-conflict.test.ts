// @vitest-environment jsdom
/**
 * 24.3 bug 4 — "Abrir" must open the PARKED artifact of a change, not the
 * canonical unmodified file. The id spaces are disjunct (pending vs incoming),
 * so the button must carry `source` through to /sync/open-external. New files
 * (not yet in the project) must remain openable. No absolute path is ever sent
 * to the backend or shown (INV-16); opening mutates nothing (INV-04/12).
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
	apiPost: vi.fn(),
	apiGet: vi.fn(),
	decisionMatrix: vi.fn(),
	emitToast: vi.fn(),
	membersList: vi.fn().mockResolvedValue([]),
	openModal: vi.fn(),
}));

vi.mock('../../core/api.js', () => ({
	api: { post: mocks.apiPost, get: mocks.apiGet },
	syncApi: { decisionMatrix: mocks.decisionMatrix, review: mocks.apiGet, decide: mocks.apiPost },
	projectsApi: { members: { list: mocks.membersList } },
	remoteProjectsApi: { incomingDecide: vi.fn(), incomingDecideAll: vi.fn() },
}));

vi.mock('../../core/events.js', () => ({
	events: { on: vi.fn(() => ({ unsubscribe: vi.fn() })), off: vi.fn(), emit: vi.fn() },
	EventType: {
		SYNC_INCOMING_CHANGES: 'SYNC_INCOMING_CHANGES',
		SYNC_COMPLETE: 'SYNC_COMPLETE',
		PROJECT_OWNERSHIP_TRANSFERRED: 'PROJECT_OWNERSHIP_TRANSFERRED',
	},
	emitToast: mocks.emitToast,
	emitIncomingChanges: vi.fn(),
}));

vi.mock('../../core/store.js', () => {
	const sig = (initial: any) => {
		let value = initial;
		const s = () => value;
		s.set = (v: any) => { value = v; };
		return s;
	};
	return { signal: sig, computed: (fn: any) => fn, effect: vi.fn() };
});

vi.mock('../../ui/confirm.js', () => ({ confirmDangerous: vi.fn() }));
vi.mock('../../ui/modal.js', () => ({ openModal: mocks.openModal, closeModal: vi.fn() }));

import { initSentenciador, isOpenableChange, openChangeExternal } from './changes.js';

const pending = { change_id: 3, type: 'upload', path: 'a/notas.txt', status: 'pending', allowed_actions: ['accept'], source: 'pending' };
const incoming = { change_id: 3, type: 'upload', path: 'a/entrante.txt', status: 'pending', allowed_actions: ['apply'], source: 'incoming' };

beforeEach(() => {
	vi.clearAllMocks();
	mocks.membersList.mockResolvedValue([]);
	mocks.decisionMatrix.mockResolvedValue({ changes: [], capabilities: {} });
	document.body.innerHTML = '<div id="changes-container"></div><div id="toast-container"></div>';
});

describe('Abrir abre el artefacto del cambio en parking (24.3 bug 4)', () => {
	it('una fila pending renderiza «Abrir» con source=pending', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [pending], capabilities: {} });
		await initSentenciador(1, 'owner');
		const btn = document.querySelector('#changes-container [data-open-external]') as HTMLElement;
		expect(btn).not.toBeNull();
		expect(btn.getAttribute('data-open-external-source')).toBe('pending');
	});

	it('una fila incoming (colaborador) renderiza «Abrir» con source=incoming', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [incoming], capabilities: {} });
		await initSentenciador(1, 'collaborator');
		const btn = document.querySelector('#changes-container [data-open-external]') as HTMLElement;
		expect(btn).not.toBeNull();
		expect(btn.getAttribute('data-open-external-source')).toBe('incoming');
	});

	it('el mismo change_id en pending e incoming son dos botones distintos', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [pending, incoming], capabilities: {} });
		await initSentenciador(1, 'collaborator');
		const buttons = Array.from(document.querySelectorAll('#changes-container [data-open-external]')) as HTMLElement[];
		expect(buttons.length).toBe(2);
		expect(buttons.map(b => b.getAttribute('data-open-external-source')).sort()).toEqual(['incoming', 'pending']);
	});

	it('pulsar «Abrir» en incoming enruta con source=incoming', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [incoming], capabilities: {} });
		mocks.apiPost.mockResolvedValue({ ok: true });
		await initSentenciador(1, 'collaborator');
		(document.querySelector('#changes-container [data-open-external]') as HTMLElement).click();
		await vi.waitFor(() => expect(mocks.apiPost).toHaveBeenCalled());
		expect(mocks.apiPost).toHaveBeenCalledWith('/sync/open-external?change_id=3&source=incoming', {});
	});

	it('un archivo nuevo (no incluido aún) sigue siendo abrible', async () => {
		const fresh = { change_id: 9, type: 'upload', path: 'nuevo/archivo.txt', status: 'pending', allowed_actions: ['accept'], source: 'pending' };
		expect(isOpenableChange(fresh)).toBe(true);
		mocks.apiPost.mockResolvedValue({ ok: true });
		await openChangeExternal(9, 'pending');
		expect(mocks.apiPost).toHaveBeenCalledWith('/sync/open-external?change_id=9&source=pending', {});
	});
});
