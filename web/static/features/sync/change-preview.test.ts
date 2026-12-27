// @vitest-environment jsdom
/**
 * 23.19-07 / 23.19-10: the in-app preview endpoint and renderer remain, but the
 * owner retired the "Ver" button. The sentenciador now offers only "Abrir" for
 * owner and collaborator, placed next to the file. These tests pin that surface
 * and keep the read-only preview contract (fetch, 415 backstop, no decision).
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
	apiPost: vi.fn(),
	apiGet: vi.fn(),
	decisionMatrix: vi.fn(),
	emitToast: vi.fn(),
	membersList: vi.fn().mockResolvedValue([]),
	openModal: vi.fn(),
	fetchMock: vi.fn(),
	createObjectURL: vi.fn(() => 'blob:preview'),
	revokeObjectURL: vi.fn(),
}));

vi.mock('../../core/api.js', () => ({
	api: { post: mocks.apiPost, get: mocks.apiGet },
	syncApi: {
		decisionMatrix: mocks.decisionMatrix,
		review: mocks.apiGet,
		decide: mocks.apiPost,
	},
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

import { initSentenciador, previewChange } from './changes.js';

function response(status: number, contentType: string, body: string): Response {
	return {
		ok: status >= 200 && status < 300,
		status,
		headers: { get: (name: string) => (name.toLowerCase() === 'content-type' ? contentType : null) },
		blob: async () => ({ text: async () => body }),
		text: async () => body,
	} as unknown as Response;
}

const textChange = { change_id: 11, type: 'upload', path: 'notas.txt', status: 'pending', allowed_actions: ['approve'] };
const imageChange = { change_id: 12, type: 'upload', path: 'fotograma.png', status: 'pending', allowed_actions: ['approve'] };
const videoChange = { change_id: 13, type: 'upload', path: 'toma.mov', status: 'pending', allowed_actions: ['approve'] };

function lastModal(): any {
	return mocks.openModal.mock.calls[mocks.openModal.mock.calls.length - 1][0];
}

beforeEach(() => {
	vi.clearAllMocks();
	mocks.membersList.mockResolvedValue([]);
	mocks.decisionMatrix.mockResolvedValue({ changes: [], capabilities: {} });
	document.body.innerHTML = '<div id="changes-container"></div><div id="toast-container"></div>';
	Object.defineProperty(globalThis, 'fetch', { configurable: true, writable: true, value: mocks.fetchMock });
	Object.defineProperty(URL, 'createObjectURL', { configurable: true, writable: true, value: mocks.createObjectURL });
	Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, writable: true, value: mocks.revokeObjectURL });
});

describe('superficie de archivos en el sentenciador (23.19-10)', () => {
	it('«Ver» queda retirado: solo «Abrir», junto al archivo, para texto/imagen/vídeo', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [textChange, imageChange, videoChange], capabilities: {} });
		await initSentenciador(1, 'owner');

		const container = document.getElementById('changes-container')!;
		expect(container.querySelectorAll('[data-preview-change]').length).toBe(0);
		const openButtons = Array.from(container.querySelectorAll('[data-open-external]'));
		expect(openButtons.map(b => b.textContent)).toEqual(['Abrir', 'Abrir', 'Abrir']);
		// «Abrir» vive en la columna del archivo, no en la de decisiones.
		expect(openButtons.every(b => b.closest('.col-change') !== null)).toBe(true);
	});

	it('«Abrir» también se ofrece al colaborador', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [textChange], capabilities: {} });
		await initSentenciador(1, 'collaborator');

		const container = document.getElementById('changes-container')!;
		expect(container.querySelectorAll('[data-preview-change]').length).toBe(0);
		expect(container.querySelectorAll('[data-open-external]').length).toBe(1);
	});

	it('pulsar «Abrir» llama al endpoint real con la cookie de la sesión', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [textChange], capabilities: {} });
		mocks.apiPost.mockResolvedValue({ ok: true });
		await initSentenciador(1, 'owner');
		(document.querySelector('#changes-container [data-open-external]') as HTMLElement | null)?.click();
		await vi.waitFor(() => expect(mocks.apiPost).toHaveBeenCalled());

		expect(mocks.apiPost).toHaveBeenCalledWith('/sync/open-external?change_id=11&source=pending', {});
	});
});

describe('render del preview', () => {
	it('texto se muestra en <pre> y no emite toast de éxito', async () => {
		mocks.fetchMock.mockResolvedValue(response(200, 'text/plain; charset=utf-8', '<script>alert(1)</script>hola'));
		await previewChange(11);

		expect(lastModal().title).toBe('Vista previa del cambio');
		const pre = (lastModal().content as HTMLElement).querySelector('pre')!;
		expect(pre.textContent).toBe('<script>alert(1)</script>hola');
		expect(pre.innerHTML).not.toContain('<script>');
		expect(mocks.emitToast).not.toHaveBeenCalled();
	});

	it('imagen usa blob URL en <img>', async () => {
		mocks.fetchMock.mockResolvedValue(response(200, 'image/png', 'png'));
		await previewChange(12);

		const img = (lastModal().content as HTMLElement).querySelector('img')!;
		expect(img.getAttribute('src')).toBe('blob:preview');
		expect(mocks.createObjectURL).toHaveBeenCalledTimes(1);
		expect(mocks.emitToast).not.toHaveBeenCalled();
	});

	it('PDF usa blob URL en <iframe>', async () => {
		mocks.fetchMock.mockResolvedValue(response(200, 'application/pdf', '%PDF'));
		await previewChange(11);

		const iframe = (lastModal().content as HTMLElement).querySelector('iframe')!;
		expect(iframe.getAttribute('src')).toBe('blob:preview');
		expect(mocks.emitToast).not.toHaveBeenCalled();
	});
});

describe('backstop y honestidad (INV-12)', () => {
	it('415 muestra «Abrir con la aplicación del sistema» y no un éxito', async () => {
		mocks.fetchMock.mockResolvedValue(response(415, 'application/json', '{"error":"no renderizable"}'));
		await previewChange(13);

		const modal = lastModal();
		expect(modal.title).toBe('Vista previa no disponible');
		expect(modal.actions[0].label).toBe('Abrir con la aplicación del sistema');
		expect(mocks.emitToast).not.toHaveBeenCalledWith('success', expect.anything());
		expect(mocks.apiPost).not.toHaveBeenCalled();
	});

	it('el botón del fallback usa la acción «Abrir» ya existente', async () => {
		mocks.fetchMock.mockResolvedValue(response(415, 'application/json', '{"error":"no renderizable"}'));
		await previewChange(13);
		lastModal().actions[0].onClick();
		await vi.waitFor(() => expect(mocks.apiPost).toHaveBeenCalledWith('/sync/open-external?change_id=13&source=pending', {}));
	});

	it('403 muestra el error del servidor y no abre ningún modal', async () => {
		mocks.fetchMock.mockResolvedValue(response(403, 'application/json', '{"error":"solo la autoridad puede previsualizar el cambio"}'));
		await previewChange(11);

		expect(mocks.openModal).not.toHaveBeenCalled();
		expect(mocks.emitToast).toHaveBeenCalledWith('error', 'solo la autoridad puede previsualizar el cambio');
	});

	it('el preview es solo lectura: no llama a review/decide ni cambia el estado', async () => {
		mocks.decisionMatrix.mockResolvedValue({ changes: [textChange], capabilities: {} });
		await initSentenciador(1, 'owner');
		mocks.fetchMock.mockResolvedValue(response(200, 'text/plain; charset=utf-8', 'contenido'));
		await previewChange(11);

		expect(mocks.apiPost).not.toHaveBeenCalled();
		expect(mocks.decisionMatrix).toHaveBeenCalledTimes(1);
		const matrix = await mocks.decisionMatrix.mock.results[0].value as { changes: Array<{ status: string }> };
		expect(matrix.changes[0].status).toBe('pending');
	});
});
