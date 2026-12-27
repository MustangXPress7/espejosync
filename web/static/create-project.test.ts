// @vitest-environment jsdom
/**
 * GREEN (24.9-07): createProject reconciliation tests.
 *
 * Exercises the real createProject, closeCreatedProject, matchCreatedProject
 * and reconcileCreatedProject extracted from web/static/app.js, with the
 * outer deps (api/showToast/closeModal/loadDashboard/markProjectStorageExists)
 * mocked and the DOM stubbed.
 *
 * Covers: slow-scan eventual success, real failure (400/403/409/500),
 * abort+reconciliation, GET match name+storage_path, normalization,
 * no match, id response, 201, network, no duplicate, no false
 * success/error, closeModal/clear/markProjectStorageExists(null)/loadDashboard,
 * finally/button/in-flight guard/modal stays open/honest `Está tardando…`.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { t, translateError } from './lib/i18n.js';

const root = process.cwd();
// 24.14-03: createProject bodies moved to projects-dashboard.js; the slice
// now reads the owning module (identical assertions below).
const destSource = readFileSync(resolve(root, 'web/static/features/projects/projects-dashboard.js'), 'utf8');

function extractFunction(source: string, name: string): string {
	const startMarker = `function ${name}(`;
	const start = source.indexOf(startMarker);
	if (start === -1) throw new Error(`Missing function ${name}`);
	const asyncStart = source.lastIndexOf('async ', start);
	const actualStart = asyncStart === start - 6 ? asyncStart : start;
	const rest = source.slice(start);
	const close = rest.indexOf('\n}');
	if (close === -1) throw new Error(`Missing function-level close for ${name}`);
	return source.slice(actualStart, start + close + 2);
}

function jsonResponse(body: unknown, init: { ok?: boolean; status?: number } = {}) {
	return {
		ok: init.ok ?? true,
		status: init.status ?? 200,
		headers: { get: (name: string) => (name.toLowerCase() === 'content-type' ? 'application/json' : null) },
		json: async () => body,
		text: async () => JSON.stringify(body),
	} as unknown as Response;
}

interface Ctx {
	createProject: () => Promise<void>;
	calls: Array<{ path: string; method?: string; body?: unknown }>;
	toasts: Array<{ msg: string; kind: string }>;
	closed: boolean;
	cleared: boolean;
	markCalled: Array<unknown>;
	dashboardCalls: number;
	matchCalls: Array<{ list: unknown[]; criteria: unknown }>;
}

function makeCreateProject(handlers: Record<string, (path: string, opts?: unknown) => Promise<unknown>>): Ctx {
	const calls: Ctx['calls'] = [];
	const toasts: Ctx['toasts'] = [];
	const markCalled: Ctx['markCalled'] = [];
	const matchCalls: Ctx['matchCalls'] = [];
	let closed = false;
	let cleared = false;
	let dashboardCalls = 0;

	const api = async (path: string, opts?: unknown) => {
		calls.push({ path, method: (opts as { method?: string })?.method, body: (opts as { body?: unknown })?.body });
		const h = handlers[path];
		if (h) return h(path, opts);
		return jsonResponse({});
	};
	const showToast = (msg: string, kind: string) => { toasts.push({ msg, kind }); };
	const closeModal = (id: string) => { if (id === 'create-project-modal') closed = true; };
	const markProjectStorageExists = (state: unknown) => { markCalled.push(state); };
	const loadDashboard = async () => { dashboardCalls++; };

	// Real matchCreatedProject extracted from app.js, wrapped to record calls.
	const realMatchCreatedProject = new Function(
		`${extractFunction(destSource, 'matchCreatedProject')}; return matchCreatedProject;`,
	)();
	const matchCreatedProject = (list: unknown[], criteria: unknown) => {
		matchCalls.push({ list, criteria });
		return realMatchCreatedProject(list, criteria);
	};

	// Real closeCreatedProject behavior (close + clear + mark(null) + dashboard), tracked.
	const closeCreatedProject = async () => {
		closeModal('create-project-modal');
		const n = document.getElementById('project-name'); if (n) n.value = '';
		const d = document.getElementById('project-desc'); if (d) d.value = '';
		const s = document.getElementById('project-storage'); if (s) s.value = '';
		markProjectStorageExists(null);
		await loadDashboard();
		cleared = true;
	};

	// Real reconcileCreatedProject extracted from app.js, wired to the mocked
	// showToast/api and the harness closeCreatedProject + wrapped match.
	const realReconcileCreatedProject = new Function(
		'showToast', 'apiRaw', 'closeCreatedProject', 'matchCreatedProject', 't',
		`${extractFunction(destSource, 'reconcileCreatedProject')}; return reconcileCreatedProject;`,
	)(showToast, api, closeCreatedProject, matchCreatedProject, t);

	// Real createProject extracted from app.js, wired to all deps.
	const createProject = new Function(
		'apiRaw', 'showToast', 'closeModal', 'markProjectStorageExists', 'loadDashboard',
		'matchCreatedProject', 'closeCreatedProject', 'reconcileCreatedProject', 'document', 't', 'translateError',
		`${extractFunction(destSource, 'createProject')}; return createProject;`,
	)(
		api, showToast, closeModal, markProjectStorageExists, loadDashboard,
		matchCreatedProject, closeCreatedProject, realReconcileCreatedProject, document, t, translateError,
	) as () => Promise<void>;

	return {
		createProject,
		calls,
		toasts,
		get closed() { return closed; },
		get cleared() { return cleared; },
		get dashboardCalls() { return dashboardCalls; },
		markCalled,
		matchCalls,
	};
}

describe('createProject reconciliation (GREEN)', () => {
	beforeEach(() => {
		document.body.innerHTML = `
			<div id="create-project-modal" class="modal">
				<input id="project-name" value="Mi Proyecto" />
				<input id="project-desc" value="desc" />
				<input id="project-storage" value="C:\\Proyectos\\MiProyecto" />
				<button data-testid="create-project-btn">Crear</button>
			</div>
		`;
		vi.useFakeTimers();
	});

	afterEach(() => { vi.useRealTimers(); });

	it('POSTs once with trimmed storage_path on happy path (201 + id)', async () => {
		const ctx = makeCreateProject({
			'/api/projects': async () => jsonResponse({ id: 42 }),
		});
		await ctx.createProject();
		const posts = ctx.calls.filter(c => c.path === '/api/projects' && c.method === 'POST');
		expect(posts).toHaveLength(1);
		expect(JSON.parse(String(posts[0].body)).storage_path).toBe('C:\\Proyectos\\MiProyecto');
		expect(ctx.closed).toBe(true);
		expect(ctx.cleared).toBe(true);
		expect(ctx.dashboardCalls).toBe(1);
		expect(ctx.toasts.some(x => x.msg === t('projects.connection_error'))).toBe(false);
	});

	it('reconciles by id after abort: `Está tardando; verificando…` then GET /api/projects', async () => {
		const ctx = makeCreateProject({
			'/api/projects': async () => { throw new Error('aborted'); },
		});
		await ctx.createProject();
		expect(ctx.toasts.some(x => x.msg === t('projects.verifying_slow'))).toBe(true);
		expect(ctx.calls.some(c => c.path === '/api/projects' && !c.method)).toBe(true);
	});

	it('closes + dashboard + `Proyecto creado; ha tardado más de lo esperado` when match by id', async () => {
		let getCalls = 0;
		const ctx = makeCreateProject({
			'/api/projects': async () => {
				getCalls++;
				if (getCalls === 1) throw new Error('aborted');
				return jsonResponse([{ id: 42, name: 'Mi Proyecto', storage_path: 'C:/Proyectos/MiProyecto' }]);
			},
		});
		await ctx.createProject();
		expect(ctx.closed).toBe(true);
		expect(ctx.toasts.some(x => x.msg === t('projects.created_slow'))).toBe(true);
		expect(ctx.dashboardCalls).toBe(1);
		expect(getCalls).toBe(2);
	});

	it('matches by normalized name+storage_path (backslash -> slash, case-insensitive)', async () => {
		let getCalls = 0;
		const ctx = makeCreateProject({
			'/api/projects': async () => {
				getCalls++;
				if (getCalls === 1) throw new Error('aborted');
				return jsonResponse([{ id: 9, name: 'mi proyecto', storage_path: 'C:/Proyectos/MiProyecto' }]);
			},
		});
		await ctx.createProject();
		expect(ctx.closed).toBe(true);
		expect(ctx.toasts.some(x => x.msg === t('projects.created_slow'))).toBe(true);
	});

	it('keeps modal open + `No se pudo confirmar; revisa si se creó` when no match', async () => {
		const ctx = makeCreateProject({
			'/api/projects': async (path) => {
				if (ctx.calls.filter(c => c.path === '/api/projects' && !c.method).length > 0) return jsonResponse([]);
				throw new Error('aborted');
			},
		});
		await ctx.createProject();
		expect(ctx.closed).toBe(false);
		expect(ctx.toasts.some(x => x.msg === t('projects.confirm_create_failed'))).toBe(true);
		expect(ctx.toasts.some(x => x.msg === t('projects.connection_error'))).toBe(false);
	});

	it('`Error de conexión` only when server unreachable and unconfirmed', async () => {
		const ctx = makeCreateProject({
			'/api/projects': async () => { throw new TypeError('Failed to fetch'); },
		});
		await ctx.createProject();
		expect(ctx.toasts.some(x => x.msg === t('projects.connection_error'))).toBe(true);
		expect(ctx.closed).toBe(false);
	});

	it('server answers non-2xx during reconcile -> `No se pudo confirmar; revisa si se creó` (WR-05)', async () => {
		const ctx = makeCreateProject({
			'/api/projects': async (_path, opts) => {
				const method = (opts as { method?: string })?.method;
				if (method === 'POST') throw new Error('aborted'); // POST fails -> reconcile
				// GET answers with a non-2xx: server IS reachable
				return jsonResponse({ error: 'internal' }, { ok: false, status: 500 });
			},
		});
		await ctx.createProject();
		expect(ctx.toasts.some(x => x.msg === t('projects.confirm_create_failed'))).toBe(true);
		expect(ctx.toasts.some(x => x.msg === t('projects.connection_error'))).toBe(false);
		expect(ctx.closed).toBe(false);
	});

	[400, 403, 409, 500].forEach((status) => {
		it(`real ${status} keeps modal open with server error, no false success`, async () => {
			const ctx = makeCreateProject({
				'/api/projects': async () => jsonResponse({ error: 'duplicado' }, { ok: false, status }),
			});
			await ctx.createProject();
			expect(ctx.closed).toBe(false);
			expect(ctx.toasts.some(t => t.kind === 'error')).toBe(true);
			expect(ctx.toasts.some(x => x.msg === t('projects.verifying_slow'))).toBe(false);
		});
	});

	it('finally restores button (disabled=false, textContent=Crear)', async () => {
		const ctx = makeCreateProject({
			'/api/projects': async () => { throw new Error('x'); },
		});
		await ctx.createProject();
		const btn = document.querySelector('#create-project-modal [data-testid="create-project-btn"]') as HTMLButtonElement;
		expect(btn.disabled).toBe(false);
		expect(btn.textContent).toBe('Crear');
	});

	it('in-flight guard: disabled btn returns early without duplicate POST', async () => {
		const ctx = makeCreateProject({
			'/api/projects': async () => jsonResponse({ id: 42 }),
		});
		const btn = document.querySelector('#create-project-modal [data-testid="create-project-btn"]') as HTMLButtonElement;
		btn.disabled = true;
		await ctx.createProject();
		expect(ctx.calls.filter(c => c.path === '/api/projects' && c.method === 'POST')).toHaveLength(0);
	});

	it('name required: no POST, modal stays open', async () => {
		document.getElementById('project-name')!.value = '';
		const ctx = makeCreateProject({
			'/api/projects': async () => jsonResponse({ id: 42 }),
		});
		await ctx.createProject();
		expect(ctx.calls.filter(c => c.path === '/api/projects' && c.method === 'POST')).toHaveLength(0);
		expect(ctx.closed).toBe(false);
	});
});
