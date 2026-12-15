// @vitest-environment jsdom
/**
 * Adversarial regression coverage for phase 24.5 review findings:
 * CR-01/CR-02/CR-03 + WR-01/WR-02/WR-03/WR-04/WR-05.
 *
 * Tests only. These tests intentionally exercise counterexamples from
 * 24.5-REVIEW.md against the real implementation source; no implementation
 * behavior is stubbed except at the application boundary (api/toast/render).
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import {
	buildTransferRows,
	resolveRowStatus,
	transferFailureCause,
	formatSpeed,
	sampleTransferSpeed,
	NEUTRAL_SPEED,
	STATUS_LABELS,
	sourceDisplayLabel,
	_resetTransferPanelForTests,
} from './transfer-panel.js';
import { escapeHtml } from '../../lib/escape.js';

const root = process.cwd();
const appSource = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
// 24.14-05: panel/store/track/seed slices moved verbatim to
// transfer-panel-actions.js; 24.14-06: pollAcceptPullProgress moved to
// sync-actions.js with the shares domain.
const panelSource = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
const syncActionsSource = readFileSync(resolve(root, 'web/static/features/sync/sync-actions.js'), 'utf8');
const actionsSource = readFileSync(resolve(root, 'web/static/features/sync/transfer-actions.js'), 'utf8');

const T0 = '2026-12-08T10:00:00Z';
const T0_MS = Date.parse(T0);
const T = (seconds: number) => new Date(T0_MS + seconds * 1000).toISOString();

function syncEvent(action: string, created_at: string, details = '', extra: Record<string, unknown> = {}) {
	return { action, created_at, details, path: 'Proyecto A', ...extra };
}

function pullFailed(created_at = T(0), details = 'Descarga de cambios fallida: se cortó la conexión.') {
	return syncEvent('sync_pull_failed', created_at, details);
}

function pullStarted(created_at = T(5), details = 'Reintento') {
	return syncEvent('sync_pull_started', created_at, details);
}

function pullReceived(created_at = T(10), details = 'Descarga completada') {
	return syncEvent('sync_pull_received', created_at, details);
}

function pushFailed(created_at = T(0), details = 'Envío de cambios fallido: se cortó la conexión.') {
	return syncEvent('sync_push_failed', created_at, details);
}

function pushStarted(created_at = T(5), details = 'Reintento') {
	return syncEvent('sync_push_started', created_at, details);
}

function sliceBetween(source: string, startMarker: string, endMarker: string, from = 0): string {
	const start = source.indexOf(startMarker, from);
	if (start === -1) throw new Error(`Missing start marker: ${startMarker}`);
	const end = source.indexOf(endMarker, start + startMarker.length);
	if (end === -1) throw new Error(`Missing end marker after ${startMarker}: ${endMarker}`);
	return source.slice(start, end);
}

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

beforeEach(() => {
	_resetTransferPanelForTests();
	document.body.innerHTML = '';
});

describe('CR-01 per-attempt evidence cannot leak or override current evidence', () => {
	it('active current attempt clears stale per-attempt error; no blanket failure override', () => {
		const result = resolveRowStatus(
			{ active: true, phase: 'pull' },
			[],
			{ error: 'old error from an earlier attempt', created_at: T(0) },
		);
		expect(result.status).toBe('bajando');
		expect(result.status).not.toBe('fallido');
	});

	it('error + started + success evidence renders completado, not stale fallido', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullStarted(T(0)), pullReceived(T(5))],
			{ error: 'POST rejected after backend completed', created_at: T(1) },
		);
		expect(result.status).toBe('completado');
	});

	it('stale ok cannot render completado when matching *_failed is newer than ack', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullStarted(T(0)), pullFailed(T(5), 'Descarga de cambios fallida: corte actual.')],
			{ ok: true, created_at: T(1), phase: 'pull' },
		);
		expect(result.status).not.toBe('completado');
		expect(['fallido', 'reintentando']).toContain(result.status);
	});

	it('fallido → active → completado keeps current matching evidence ahead of stale per-attempt result', () => {
		const stale = { error: 'old failure', ok: false, created_at: T(0) };
		const active = resolveRowStatus(
			{ active: true, phase: 'pull' },
			[pullFailed(T(0)), pullStarted(T(5))],
			stale,
		);
		expect(active.status).toBe('reintentando');

		const completed = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullFailed(T(0)), pullStarted(T(5)), pullReceived(T(10))],
			stale,
		);
		expect(completed.status).toBe('completado');
	});

	it('fallido → reintentando → completado resolves from matching evidence, not stale error', () => {
		const reintentando = resolveRowStatus(
			{ active: true, phase: 'pull' },
			[pullFailed(T(0)), pullStarted(T(5))],
			{ error: 'old POST error' },
		);
		expect(reintentando.status).toBe('reintentando');

		const completed = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullFailed(T(0)), pullStarted(T(5)), pullReceived(T(10))],
			{ error: 'old POST error' },
		);
		expect(completed.status).toBe('completado');
	});

	it('fallido → fallido uses newer matching failed evidence, not stale ok/error direction', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullFailed(T(0), 'Descarga de cambios fallida: primer corte.'), pullStarted(T(5)), pullFailed(T(6), 'Descarga de cambios fallida: corte actual.')],
			{ ok: true, created_at: T(1), error: 'old error' },
		);
		expect(result.status).toBe('fallido');
		expect(result.status).not.toBe('completado');
		expect(result.cause).toContain('corte actual');
		expect(result.cause).not.toContain('old error');
	});

	it('completado → new attempt → fallido rejects stale positive ack when matching failed is newer', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullReceived(T(0)), pullStarted(T(5)), pullFailed(T(6), 'Descarga de cambios fallida: nuevo intento fallido.')],
			{ ok: true, created_at: T(1), phase: 'pull' },
		);
		expect(result.status).toBe('fallido');
		expect(result.status).not.toBe('completado');
	});

	it('POST rejection + backend completion renders completado; POST rejection + backend failure renders fallido', () => {
		const rejectedPost = { error: 'POST timed out', created_at: T(1), phase: 'pull' };
		const completed = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullStarted(T(0)), pullReceived(T(5))],
			rejectedPost,
		);
		expect(completed.status).toBe('completado');

		const failed = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[pullStarted(T(0)), pullFailed(T(5), 'Descarga de cambios fallida: corte de conexión.')],
			rejectedPost,
		);
		expect(failed.status).toBe('fallido');
		expect(failed.status).not.toBe('completado');
	});

	it('mirror push *_failed cannot be overridden by stale ok or stale error', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'push' },
			[pushStarted(T(0)), pushFailed(T(5), 'Envío de cambios fallido: no responde el propietario.')],
			{ ok: true, error: 'stale POST error', created_at: T(1) },
		);
		expect(result.status).not.toBe('completado');
		expect(['fallido', 'reintentando']).toContain(result.status);
	});
});

function createTransferStoreForAttemptReset(opts: {
	reseed?: () => Promise<void>;
	queryTransferStatus?: (kind: string, id: unknown) => Promise<{ ok: boolean; active: boolean; status: Record<string, unknown> }>;
} = {}) {
	const resetSource = sliceBetween(panelSource, 'function resetTransferAttempt', 'function hasCachedTransferConclusion');
	const transferStoreSource = sliceBetween(panelSource, 'const transferStore = {', '// Toast subscriber');
	const transferActionResults: Record<string, unknown> = {};
	const transferActivityCache: Record<string, unknown[]> = {};
	const transferActivityLoaded = new Set<string>();
	// 24.15-01: tick() (inside the sliced store block) now references the
	// module-level reseed helper and the status probe; inject stubs in the
	// same parameter order so extracted-store tests keep running. The extra
	// tick-only collaborators are injected so every tick branch stays
	// runnable without touching existing assertions.
	const reseedStub = vi.fn(async () => { if (opts.reseed) await opts.reseed(); });
	const queryStub = vi.fn(opts.queryTransferStatus ?? (async () => ({ ok: true, active: false, status: {} })));
	const setIntervalStub = vi.fn(() => 12345);
	// WR-02: startPolling clears a prior dismissal (and persisted cleared ids)
	// when a genuinely new attempt starts; expose the sets so tests observe it.
	const transferDismissed = new Set<string>();
	const transferCleared = new Set<string>();
	const persistTransferCleared = vi.fn(() => {});
	const factory = new Function(
		'setInterval',
		'clearInterval',
		'transferActionResults',
		'transferActivityCache',
		'transferActivityLoaded',
		'reseedTransferIdsFromRemoteProjects',
		'queryTransferStatus',
		'resolveRowStatus',
		'transferFailureCause',
		'ensureTransferActivity',
		'inferTransferPhaseFromActivity',
		'TRANSFER_ACTIVITY_ACTIONS',
		'transferActivityType',
		'isCurrentAttemptFailure',
		'hasCachedTransferConclusion',
		'transferDismissed',
		'transferCleared',
		'persistTransferCleared',
		`${resetSource}\n${transferStoreSource}\nreturn transferStore;`,
	);
	const store = factory(
		setIntervalStub,
		() => {},
		transferActionResults,
		transferActivityCache,
		transferActivityLoaded,
		reseedStub,
		queryStub,
		() => ({ status: 'neutral', cause: '' }),
		() => '',
		async () => {},
		() => null,
		new Set<string>(),
		(entry: unknown) => (entry as { action?: string } | null)?.action || '',
		() => false,
		() => false,
		transferDismissed,
		transferCleared,
		persistTransferCleared,
	) as {
		state: Record<string, Record<string, unknown>>;
		timer: unknown;
		reseedCounter: number;
		reseedInFlight: boolean;
		reseedEnabled: boolean;
		reseedEveryTicks: number;
		startPolling: (id: number, phase: string | null) => void;
		onCompleteOnce: (id: number, fn: () => void) => void;
		tick: () => Promise<void>;
		ensureTimer: () => void;
		maybeStop: () => void;
		clear: (id: unknown) => void;
	};
	return { store, transferActionResults, transferActivityCache, transferActivityLoaded, reseedStub, queryStub, setIntervalStub, transferDismissed, transferCleared, persistTransferCleared };
}

// WR-07: compose the REAL tick() with the REAL reseed helper (and the real
// query/activity collaborators) in one scope. Only the module boundary is
// mocked: apiRaw (HTTP), the timer/clock primitives, and the final repaint.
// resolveRowStatus/transferFailureCause are the genuine imported functions,
// so drift between tick's post-reseed id recompute and the helper's probe
// semantics fails here instead of staying green behind a reseed stub.
function createComposedTickAndReseed(apiRaw: (url: string) => Promise<{ ok: boolean; json: () => Promise<unknown> }>) {
	const resetSource = sliceBetween(panelSource, 'function resetTransferAttempt', 'function hasCachedTransferConclusion');
	const transferStoreSource = sliceBetween(panelSource, 'const transferStore = {', '// Toast subscriber');
	const querySource = extractFunction(panelSource, 'queryTransferStatus');
	const hasCachedSource = extractFunction(panelSource, 'hasCachedTransferConclusion');
	const actionsSetSource = sliceBetween(panelSource, 'const TRANSFER_ACTIVITY_ACTIONS', 'function transferActivityType');
	const activityTypeSource = extractFunction(panelSource, 'transferActivityType');
	const entryAtSource = extractFunction(panelSource, 'transferEntryAt');
	const isCurrentSource = extractFunction(panelSource, 'isCurrentAttemptFailure');
	const inferSource = extractFunction(panelSource, 'inferTransferPhaseFromActivity');
	const projectNameSource = extractFunction(panelSource, 'transferProjectName');
	const matchesSource = extractFunction(panelSource, 'activityMatchesRp');
	const filterSource = extractFunction(panelSource, 'filterTransferActivity');
	const ensureSource = extractFunction(panelSource, 'ensureTransferActivity');
	const reseedSource = sliceBetween(panelSource, 'async function reseedTransferIdsFromRemoteProjects', 'function captureTransferPanelFocus');
	const transferActionResults: Record<string, unknown> = {};
	const transferActivityCache: Record<string, unknown[]> = {};
	const transferActivityLoaded = new Set<string>();
	const transferDismissed = new Set<string>();
	const transferCleared = new Set<string>();
	const persistTransferCleared = vi.fn(() => {});
	const renderTransferPanelState = vi.fn(() => {});
	const factory = new Function(
		'apiRaw',
		'setInterval',
		'clearInterval',
		'transferActionResults',
		'transferActivityCache',
		'transferActivityLoaded',
		'renderTransferPanelState',
		'resolveRowStatus',
		'transferFailureCause',
		'transferDismissed',
		'transferCleared',
		'persistTransferCleared',
		'transferProjectsCache',
		`${querySource}\n${resetSource}\n${hasCachedSource}\n${transferStoreSource}\n${actionsSetSource}\n${activityTypeSource}\n${entryAtSource}\n${isCurrentSource}\n${inferSource}\n${projectNameSource}\n${matchesSource}\n${filterSource}\n${ensureSource}\n${reseedSource}\nreturn { transferStore, reseedTransferIdsFromRemoteProjects };`,
	);
	const composed = factory(
		apiRaw,
		vi.fn(() => 12345),
		() => {},
		transferActionResults,
		transferActivityCache,
		transferActivityLoaded,
		renderTransferPanelState,
		resolveRowStatus,
		transferFailureCause,
		transferDismissed,
		transferCleared,
		persistTransferCleared,
		[],
	) as {
		transferStore: ReturnType<typeof createTransferStoreForAttemptReset>['store'];
		reseedTransferIdsFromRemoteProjects: () => Promise<void>;
	};
	return { store: composed.transferStore, reseedTransferIdsFromRemoteProjects: composed.reseedTransferIdsFromRemoteProjects, renderTransferPanelState, transferDismissed, transferCleared };
}

function seedStaleAttempt(ctx: ReturnType<typeof createTransferStoreForAttemptReset>, id = 1) {
	const key = String(id);
	ctx.transferActionResults[key] = { ok: true, error: 'stale', created_at: T(0) };
	ctx.transferActivityCache[key] = [pullFailed()];
	ctx.transferActivityLoaded.add(key);
	ctx.store.state[id] = { active: false, phase: 'pull', bytes: 1, total: 1 };
}

function expectAttemptReset(ctx: ReturnType<typeof createTransferStoreForAttemptReset>, id = 1) {
	const key = String(id);
	expect(ctx.transferActionResults[key]).toBeNull();
	expect(ctx.transferActivityCache[key]).toEqual([]);
	expect(ctx.transferActivityLoaded.has(key)).toBe(false);
}

describe('CR-01 every attempt start resets per-rpID evidence', () => {
	it('transferStore.startPolling resets only when a new attempt starts', () => {
		const ctx = createTransferStoreForAttemptReset();
		seedStaleAttempt(ctx);
		ctx.store.startPolling(1, 'pull');
		expectAttemptReset(ctx);
	});

	it('pollAcceptPullProgress starts polling through the shared reset path', () => {
		const ctx = createTransferStoreForAttemptReset();
		seedStaleAttempt(ctx);
		const pollSource = sliceBetween(syncActionsSource, 'function pollAcceptPullProgress', 'async function rejectShare').replace(/export\s*$/, '');
		const pollAcceptPullProgress = new Function(
			'transferStore',
			'reloadAfterPollAccept',
			`${pollSource}; return pollAcceptPullProgress;`,
		)(ctx.store, () => {});
		pollAcceptPullProgress(1, 'Proyecto A');
		expectAttemptReset(ctx);
	});

	it('trackBackgroundSync starts polling through the shared reset path', async () => {
		const ctx = createTransferStoreForAttemptReset();
		seedStaleAttempt(ctx);
		const trackSource = sliceBetween(panelSource, 'async function trackBackgroundSync', '// removeRemoteProject');
		const trackBackgroundSync = new Function(
			'transferStore',
			'resolveTransferRowStatus',
			'showSyncCompletedToast',
			'showToast',
			`${trackSource}; return trackBackgroundSync;`,
		)(ctx.store, () => ({ status: 'neutral', cause: '' }), () => {}, () => {});
		await trackBackgroundSync(1);
		expectAttemptReset(ctx);
	});

	it('seedTransferPollingFromRemoteProjects resets stale per-rpID attempt evidence', async () => {
		const ctx = createTransferStoreForAttemptReset();
		seedStaleAttempt(ctx);
		const seedSource = sliceBetween(panelSource, 'async function seedTransferPollingFromRemoteProjects', 'function captureTransferPanelFocus');
		let rendered = false;
		const seedTransferPollingFromRemoteProjects = new Function(
			'apiRaw',
			'transferStore',
			'renderTransferPanelState',
			`${seedSource}; return seedTransferPollingFromRemoteProjects;`,
		)(
			async () => ({ ok: true, json: async () => [{ id: 1, project_name: 'Proyecto A' }] }),
			ctx.store,
			() => { rendered = true; },
		);
		await seedTransferPollingFromRemoteProjects();
		expectAttemptReset(ctx);
		expect(rendered).toBe(true);
	});

	it('showTransferToast resets per-attempt evidence even when polling is already active', () => {
		const ctx = createTransferStoreForAttemptReset();
		seedStaleAttempt(ctx);
		ctx.store.state[1].active = true;
		const resetSource = sliceBetween(panelSource, 'function resetTransferAttempt', 'function hasCachedTransferConclusion').replace(/^export\s+/gm, '');
		const showSource = sliceBetween(panelSource, 'function showTransferToast(id, phase)', 'function hideTransferToast').replace(/^export\s+/gm, '');
		const showTransferToast = new Function(
			'document',
			'setTransferBar',
			'transferStore',
			'renderTransferPanelState',
			'activeToastTransferId',
			'transferActionResults',
			'transferActivityCache',
			'transferActivityLoaded',
			`${resetSource}\n${showSource}; return showTransferToast;`,
		)(
			{ getElementById: () => null },
			() => {},
			ctx.store,
			() => {},
			null,
			ctx.transferActionResults,
			ctx.transferActivityCache,
			ctx.transferActivityLoaded,
		);
		showTransferToast(1, 'pull');
		expectAttemptReset(ctx);
	});
});

describe('24.15-01 tracer — background transfer appears without reload (D-24.15-01)', () => {
	it('tick reseeds every 20 cycles and polls the discovered id in the same tick', async () => {
		let storeRef: ReturnType<typeof createTransferStoreForAttemptReset>['store'];
		const ctx = createTransferStoreForAttemptReset({
			// Simulated backend: a background pull is active for project 7
			// although the UI never fired anything this session. The stub
			// mimics the real helper's confirmed-active path (probe active
			// -> startPolling); the helper itself is covered in Task 2.
			reseed: async () => { storeRef.startPolling(7, 'pull'); },
			queryTransferStatus: async (kind, id) => (
				kind === 'pull' && Number(id) === 7
					? { ok: true, active: true, status: { active: true, phase: 'pull', bytes: 5, total: 10 } }
					: { ok: true, active: false, status: {} }
			),
		});
		storeRef = ctx.store;
		// Seeded known idle project; the boot seed is NOT invoked here.
		ctx.store.state[7] = { active: false, phase: null };
		ctx.store.reseedEnabled = true;

		for (let i = 0; i < 19; i++) await ctx.store.tick();
		expect(ctx.reseedStub).not.toHaveBeenCalled();
		expect(ctx.queryStub).not.toHaveBeenCalled();   // idle ticks touch no network

		await ctx.store.tick();   // 20th cycle: reseed due
		expect(ctx.reseedStub).toHaveBeenCalledTimes(1);
		expect(ctx.queryStub).toHaveBeenCalledWith('pull', '7');
		expect(ctx.store.state[7]?.phase).toBe('pull');
		expect(ctx.store.state[7]?.active).toBe(true);
	});

	it('WR-07 real tick + real reseed helper: project 7 is discovered and polled in the same tick', async () => {
		const projects = [{ id: 7, project_name: 'Proyecto G' }];
		const calls: string[] = [];
		const apiRaw = vi.fn(async (url: string) => {
			calls.push(url);
			if (url === '/api/remote-projects') return { ok: true, json: async () => projects };
			if (url === '/api/remote-projects/pull/status?id=7') return { ok: true, json: async () => ({ active: true, phase: 'pull', bytes: 5, total: 10 }) };
			if (url === '/api/remote-projects/push/status?id=7') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		ctx.store.reseedEnabled = true;
		// No state[7] at boot: discovery is entirely the real helper's job.
		expect(ctx.store.state[7]).toBeUndefined();

		for (let i = 0; i < 19; i++) await ctx.store.tick();
		expect(calls).toEqual([]);   // idle ticks before the reseed boundary: no network

		await ctx.store.tick();   // 20th cycle: real reseed runs inside the real tick
		expect(calls.filter(u => u === '/api/remote-projects')).toHaveLength(1);
		expect(calls).toContain('/api/remote-projects/pull/status?id=7');   // polled in the SAME tick
		expect(ctx.store.state[7]).toMatchObject({ active: true, phase: 'pull', bytes: 5, total: 10 });
		expect(ctx.renderTransferPanelState).toHaveBeenCalled();

		// The panel row itself (real buildTransferRows + resolveRowStatus)
		// appears for project 7 without any reload or user action.
		const rows = buildTransferRows(ctx.store.state, projects, [], ctx.transferDismissed);
		const row = rows.find(r => r.rpId === 7);
		expect(row).toBeDefined();
		expect(row?.name).toBe('Proyecto G');
		expect(row?.status).toBe('bajando');
	});
});

function createReseedHelper(
	ctx: ReturnType<typeof createTransferStoreForAttemptReset>,
	opts: {
		projects: Array<Record<string, unknown>>;
		probe?: (kind: string, id: unknown) => { ok: boolean; active: boolean; status: Record<string, unknown> };
		dismissed?: Set<string>;
		cleared?: Set<string>;
	} = { projects: [] },
) {
	const helperSource = sliceBetween(panelSource, 'async function reseedTransferIdsFromRemoteProjects', 'function captureTransferPanelFocus');
	const queryStub = vi.fn(async (kind: string, id: unknown) => (
		opts.probe ? opts.probe(kind, id) : { ok: true, active: false, status: {} }
	));
	const apiRawStub = vi.fn(async (_url: string) => ({ ok: true, json: async () => opts.projects }));
	const dismissed = opts.dismissed ?? new Set<string>();
	const cleared = opts.cleared ?? new Set<string>();
	let renderCount = 0;
	const fn = new Function(
		'apiRaw',
		'queryTransferStatus',
		'transferStore',
		'transferDismissed',
		'transferCleared',
		'renderTransferPanelState',
		'transferProjectsCache',
		`${helperSource}; return reseedTransferIdsFromRemoteProjects;`,
	)(apiRawStub, queryStub, ctx.store, dismissed, cleared, () => { renderCount++; }, []) as () => Promise<void>;
	return { fn, queryStub, apiRawStub, dismissed, cleared, renderCount: () => renderCount };
}

describe('24.15-01 reseed helper — probe without reset, anti-resurrection, zero projects', () => {
	it('Test 1 (sonda sin reset): idle known id with inactive probe keeps evidence and startedAt intact', async () => {
		const ctx = createTransferStoreForAttemptReset();
		seedStaleAttempt(ctx, 1);
		ctx.store.state[1].startedAt = 111;
		const before = JSON.parse(JSON.stringify(ctx.store.state[1]));
		const startSpy = vi.spyOn(ctx.store, 'startPolling');
		const helper = createReseedHelper(ctx, { projects: [{ id: 1, project_name: 'Proyecto A' }] });
		await helper.fn();
		expect(helper.queryStub).toHaveBeenCalledWith('push', 1);
		expect(helper.queryStub).toHaveBeenCalledWith('pull', 1);
		expect(startSpy).not.toHaveBeenCalled();
		expect(ctx.store.state[1]).toEqual(before);
		expect(ctx.transferActionResults['1']).toEqual({ ok: true, error: 'stale', created_at: T(0) });
		expect(ctx.transferActivityCache['1']).toEqual([pullFailed()]);
		expect(ctx.transferActivityLoaded.has('1')).toBe(true);
	});

	it('Test 2 (sonda activa): probe active calls startPolling once with the probe phase, push wins over pull', async () => {
		const ctx = createTransferStoreForAttemptReset();
		seedStaleAttempt(ctx, 5);
		seedStaleAttempt(ctx, 6);
		const startSpy = vi.spyOn(ctx.store, 'startPolling');
		const helper = createReseedHelper(ctx, {
			projects: [{ id: 5 }, { id: 6 }],
			probe: (kind, id) => {
				if (Number(id) === 5) return kind === 'pull'
					? { ok: true, active: true, status: { active: true, phase: 'pull' } }
					: { ok: true, active: false, status: {} };
				return { ok: true, active: true, status: { active: true, phase: kind } };
			},
		});
		await helper.fn();
		expect(startSpy).toHaveBeenCalledTimes(2);
		expect(startSpy).toHaveBeenCalledWith(5, 'pull');
		expect(startSpy).toHaveBeenCalledWith(6, 'push');
		expectAttemptReset(ctx, 5);
		expect(ctx.store.state[5]?.phase).toBe('pull');
		expect(ctx.store.state[6]?.phase).toBe('push');
	});

	it('Test 3 (id ausente): startPolling(id, null), orphan reconciliation mirrors the seed, repaint at the end', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state[99] = { active: false, phase: 'pull' };
		ctx.store.state[98] = { active: true, phase: 'pull' };
		const startSpy = vi.spyOn(ctx.store, 'startPolling');
		const helper = createReseedHelper(ctx, { projects: [{ id: 3, project_name: 'Proyecto C' }] });
		await helper.fn();
		expect(startSpy).toHaveBeenCalledWith(3, null);
		expect(ctx.store.state[3]).toBeDefined();
		expect(ctx.store.state[99]).toBeUndefined();   // settled orphan dropped like the seed
		expect(ctx.store.state[98]?.active).toBe(true); // in-flight orphan never dropped
		expect(helper.renderCount()).toBeGreaterThan(0);
		expect(helper.queryStub).not.toHaveBeenCalled(); // absent ids are not probed
	});

	it('Test 4 (anti-resurrección): cleared/dismissed ids are never probed nor recreated; clearCompleted also dismisses in-session', async () => {
		const ctx = createTransferStoreForAttemptReset();
		const startSpy = vi.spyOn(ctx.store, 'startPolling');
		const helper = createReseedHelper(ctx, {
			projects: [{ id: 9 }, { id: 10 }],
			dismissed: new Set(['10']),
			cleared: new Set(['9']),
		});
		await helper.fn();
		await helper.fn();
		expect(helper.queryStub).not.toHaveBeenCalled();
		expect(startSpy).not.toHaveBeenCalled();
		expect(ctx.store.state[9]).toBeUndefined();
		expect(ctx.store.state[10]).toBeUndefined();

		// transferClearCompleted must also add to transferDismissed in the
		// same session, so the just-cleared id cannot resurrect either.
		const clearSource = sliceBetween(panelSource, 'function transferClearCompleted', 'function getTransferPanelExpanded');
		const clearedSet = new Set<string>();
		const dismissedSet = new Set<string>();
		const persisted: string[] = [];
		const stubStore = {
			state: { 1: { active: false } } as Record<string, unknown>,
			clear: vi.fn((id: unknown) => { delete stubStore.state[String(id)]; }),
		};
		const transferClearCompleted = new Function(
			'transferCleared',
			'transferDismissed',
			'persistTransferCleared',
			'transferStore',
			'renderTransferPanelState',
			`${clearSource}; return transferClearCompleted;`,
		)(clearedSet, dismissedSet, () => { persisted.push(...clearedSet); }, stubStore, () => {});
		transferClearCompleted(1);
		expect(clearedSet.has('1')).toBe(true);
		expect(dismissedSet.has('1')).toBe(true);
		expect(persisted).toContain('1');

		const ctx2 = createTransferStoreForAttemptReset();
		const helper2 = createReseedHelper(ctx2, {
			projects: [{ id: 1 }],
			dismissed: dismissedSet,
			cleared: clearedSet,
		});
		await helper2.fn();
		expect(ctx2.store.state[1]).toBeUndefined();
		expect(helper2.queryStub).not.toHaveBeenCalled();
	});

	it('Test 5 (cero proyectos): empty seed enables reseed and arms the timer; idle ticks make no requests', async () => {
		const ctx = createTransferStoreForAttemptReset();
		const seedSource = sliceBetween(panelSource, 'async function seedTransferPollingFromRemoteProjects', 'function captureTransferPanelFocus');
		const seedTransferPollingFromRemoteProjects = new Function(
			'apiRaw',
			'transferStore',
			'renderTransferPanelState',
			`${seedSource}; return seedTransferPollingFromRemoteProjects;`,
		)(
			async () => ({ ok: true, json: async () => [] }),
			ctx.store,
			() => {},
		);
		await seedTransferPollingFromRemoteProjects();
		expect(ctx.store.reseedEnabled).toBe(true);
		expect(ctx.setIntervalStub).toHaveBeenCalledTimes(1);
		expect(ctx.store.timer).toBe(12345);

		for (let i = 0; i < 19; i++) await ctx.store.tick();
		expect(ctx.reseedStub).not.toHaveBeenCalled();
		expect(ctx.queryStub).not.toHaveBeenCalled();
		await ctx.store.tick();
		expect(ctx.reseedStub).toHaveBeenCalledTimes(1);
	});

	it('Test 6 (guardia de solape): reseedInFlight premarcado blocks further reseeds', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.reseedEnabled = true;
		ctx.store.reseedInFlight = true;
		ctx.store.reseedCounter = 19;
		await ctx.store.tick();   // would be cycle 20 without the guard
		await ctx.store.tick();
		expect(ctx.reseedStub).not.toHaveBeenCalled();
		expect(ctx.store.reseedCounter).toBe(21);
	});

	it('helper never delegates to the boot seed (Pitfall 1 source pin)', () => {
		const helperSource = sliceBetween(panelSource, 'async function reseedTransferIdsFromRemoteProjects', 'function captureTransferPanelFocus');
		expect(helperSource).not.toContain('seedTransferPollingFromRemoteProjects');
		expect(panelSource).toContain('async function seedTransferPollingFromRemoteProjects');
	});

	it('CR-01 reseed orphan purge keeps settled compound rows for known rpIds and manual entries, drops plain/compound orphans', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state['3|bridge|push|sess1'] = { active: false, phase: 'push', source: 'bridge', direction: 'push', session_id: 'sess1' };
		ctx.store.state['55'] = { active: false, manual: true, phase: 'push', bytes: 10, total: 20 };
		ctx.store.state[99] = { active: false, phase: 'pull' };
		ctx.store.state['77|bridge|push|s1'] = { active: false, phase: 'push', source: 'bridge', direction: 'push', session_id: 's1' };
		const helper = createReseedHelper(ctx, { projects: [{ id: 3, project_name: 'Proyecto C' }] });
		await helper.fn();
		expect(ctx.store.state['3|bridge|push|sess1']).toBeDefined();   // compound key of a known rpId survives
		expect(ctx.store.state['55']).toBeDefined();                      // manual entry (local id space) survives
		expect(ctx.store.state[99]).toBeUndefined();                      // settled plain orphan still dropped
		expect(ctx.store.state['77|bridge|push|s1']).toBeUndefined();     // settled compound orphan still dropped
		expect(ctx.store.state[3]).toBeDefined();                         // absent known id seeded
	});

	it('CR-01 boot seed orphan purge applies the same compound/manual exemptions', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state['3|bridge|push|sess1'] = { active: false, phase: 'push', source: 'bridge', direction: 'push', session_id: 'sess1' };
		ctx.store.state['55'] = { active: false, manual: true, phase: 'push', bytes: 10, total: 20 };
		ctx.store.state[99] = { active: false, phase: 'pull' };
		const seedSource = sliceBetween(panelSource, 'async function seedTransferPollingFromRemoteProjects', 'function captureTransferPanelFocus');
		const seedTransferPollingFromRemoteProjects = new Function(
			'apiRaw',
			'transferStore',
			'renderTransferPanelState',
			`${seedSource}; return seedTransferPollingFromRemoteProjects;`,
		)(
			async () => ({ ok: true, json: async () => [{ id: 3, project_name: 'Proyecto C' }] }),
			ctx.store,
			() => {},
		);
		await seedTransferPollingFromRemoteProjects();
		expect(ctx.store.state['3|bridge|push|sess1']).toBeDefined();
		expect(ctx.store.state['55']).toBeDefined();
		expect(ctx.store.state[99]).toBeUndefined();
	});
});

describe('WR-02 a genuinely new attempt clears dismissal; probes never resurrect', () => {
	it('startPolling(id, pull) after dismiss clears dismissed+cleared and the reseed probes the id again', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state[1] = { active: false, phase: 'pull' };
		ctx.transferDismissed.add('1');
		ctx.transferCleared.add('1');

		ctx.store.startPolling(1, 'pull');
		expect(ctx.transferDismissed.has('1')).toBe(false);
		expect(ctx.transferCleared.has('1')).toBe(false);
		expect(ctx.persistTransferCleared).toHaveBeenCalled();
		expect(ctx.store.state[1]?.active).toBe(true);

		// Once undismissed, the periodic reseed probes the settled id again
		// instead of skipping it forever.
		ctx.store.state[1] = { active: false, phase: 'pull' };
		const helper = createReseedHelper(ctx, {
			projects: [{ id: 1 }],
			dismissed: ctx.transferDismissed,
			cleared: ctx.transferCleared,
		});
		await helper.fn();
		expect(helper.queryStub).toHaveBeenCalledWith('pull', 1);
	});

	it('startPolling(id, null) boot/reseed probes never clear a dismissal', () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.transferDismissed.add('1');
		ctx.transferCleared.add('1');
		ctx.store.startPolling(1, null);
		expect(ctx.transferDismissed.has('1')).toBe(true);
		expect(ctx.transferCleared.has('1')).toBe(true);
	});

	it('transferClearCompleted ordering: the real clear() inside does not undo the anti-resurrection dismissal', () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state[1] = { active: false, phase: 'pull' };
		const clearSource = sliceBetween(panelSource, 'function transferClearCompleted', 'function getTransferPanelExpanded');
		const transferClearCompleted = new Function(
			'transferCleared',
			'transferDismissed',
			'persistTransferCleared',
			'transferStore',
			'renderTransferPanelState',
			`${clearSource}; return transferClearCompleted;`,
		)(ctx.transferCleared, ctx.transferDismissed, ctx.persistTransferCleared, ctx.store, () => {});
		transferClearCompleted(1);
		expect(ctx.store.state[1]).toBeUndefined();        // row + state removed
		expect(ctx.transferCleared.has('1')).toBe(true);   // persisted anti-resurrection intact
		expect(ctx.transferDismissed.has('1')).toBe(true); // clear() must not undo this

		// ...but a later genuinely new attempt for the same project shows again.
		ctx.store.startPolling(1, 'pull');
		expect(ctx.transferDismissed.has('1')).toBe(false);
		expect(ctx.store.state[1]?.active).toBe(true);
	});
});

describe('WR-03 stale reseed probe cannot resurrect a just-settled attempt', () => {
	it('probe that settles the entry mid-await blocks the stale startPolling', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state[5] = { active: false, phase: 'pull', startedAt: 111 };
		const settled = { active: false, phase: 'pull', startedAt: 222, resolvedStatus: 'completado' };
		const startSpy = vi.spyOn(ctx.store, 'startPolling');
		const helper = createReseedHelper(ctx, {
			projects: [{ id: 5 }],
			probe: (kind, id) => {
				// A concurrent tick settles the attempt while the probe awaits.
				if (Number(id) === 5 && kind === 'push') ctx.store.state[5] = settled;
				return kind === 'pull'
					? { ok: true, active: true, status: { active: true, phase: 'pull' } }
					: { ok: true, active: false, status: {} };
			},
		});
		await helper.fn();
		expect(startSpy).not.toHaveBeenCalledWith(5, 'pull');
		expect(startSpy).not.toHaveBeenCalledWith(5, 'push');
		expect(ctx.store.state[5]).toBe(settled);   // identity untouched: no reset, no new attempt
	});
});

describe('WR-05 tick polls only plain rpIds; manual progress stays on bridge events', () => {
	it('compound keys and manual entries are never polled as plain rpIds, and are not overwritten', async () => {
		const ctx = createTransferStoreForAttemptReset({
			queryTransferStatus: async () => ({ ok: true, active: true, status: { active: true, phase: 'pull', bytes: 9, total: 10 } }),
		});
		const compound = { active: true, phase: 'push', source: 'bridge', manual: undefined as unknown };
		ctx.store.state['1|bridge|push|sess'] = compound;
		ctx.store.state['55'] = { active: true, manual: true, phase: 'push', sourceName: 'manual-name' };
		ctx.store.state['2'] = { active: true, phase: 'pull' };   // plain rpId still polled
		await ctx.store.tick();
		expect(ctx.queryStub).toHaveBeenCalledWith('pull', '2');
		expect(ctx.queryStub.mock.calls.some((c: unknown[]) => String(c[1]).includes('|'))).toBe(false);
		expect(ctx.queryStub.mock.calls.some((c: unknown[]) => String(c[1]) === '55')).toBe(false);
		expect(ctx.store.state['1|bridge|push|sess']).toBe(compound);
		expect(ctx.store.state['55']).toMatchObject({ manual: true, sourceName: 'manual-name' });
	});

	it('hasPollingWork ignores compound-only and manual-only stores (consistent with tick)', () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state['1|bridge|push|sess'] = { active: true, phase: 'push' };
		ctx.store.state['55'] = { active: true, manual: true, phase: 'push' };
		expect(ctx.store.hasPollingWork()).toBe(false);
		ctx.store.state['7'] = { active: true, phase: 'pull' };
		expect(ctx.store.hasPollingWork()).toBe(true);
	});

	it('queryTransferStatus encodeURIComponent-escapes the id', async () => {
		const source = extractFunction(panelSource, 'queryTransferStatus');
		let seenUrl = '';
		const queryTransferStatus = new Function(
			'apiRaw',
			`${source}; return queryTransferStatus;`,
		)(async (url: string) => { seenUrl = url; return { ok: true, json: async () => ({ active: false }) }; });
		await queryTransferStatus('push', '1|bridge|push|sess');
		expect(seenUrl).toContain('id=1%7Cbridge%7Cpush%7Csess');
		expect(seenUrl).not.toContain('1|bridge');
	});
});

describe('WR-06 phase inference honest ordering (inferTransferPhaseFromActivity + phase-null resolve)', () => {
	function loadInferPhase(): (activity: unknown[]) => string | null {
		const typeSource = extractFunction(panelSource, 'transferActivityType');
		const atSource = extractFunction(panelSource, 'transferEntryAt');
		const inferSource = extractFunction(panelSource, 'inferTransferPhaseFromActivity');
		return new Function(
			`${typeSource}\n${atSource}\n${inferSource}; return inferTransferPhaseFromActivity;`,
		)();
	}

	it('unknown timestamps are skipped: all-unknown yields null, not the last entry in list order', () => {
		const infer = loadInferPhase();
		expect(infer([
			{ action: 'sync_pull_failed', created_at: '' },
			{ action: 'sync_push_failed' },
			{ action: 'sync_push_failed', created_at: 'not-a-date' },
		])).toBeNull();
		expect(infer([
			{ action: 'sync_pull_failed', created_at: '' },
			{ action: 'sync_push_failed', created_at: T(5) },
			{ action: 'sync_pull_failed', created_at: 'not-a-date' },
		])).toBe('push');
	});

	it('strict > tie-break keeps the first newest entry; numeric timestamps are honoured via transferEntryAt', () => {
		const infer = loadInferPhase();
		expect(infer([
			{ action: 'sync_pull_failed', created_at: T(5) },
			{ action: 'sync_push_failed', created_at: T(5) },
		])).toBe('pull');
		expect(infer([
			{ action: 'sync_push_failed', created_at: T(0) },
			{ action: 'sync_pull_failed', created_at: T0_MS + 60_000 },
		])).toBe('pull');
		expect(infer([
			{ action: 'sync_pull_failed', created_at: new Date(T0_MS + 60_000) },
			{ action: 'sync_push_failed', created_at: T(0) },
		])).toBe('pull');
	});

	it('phase null: a success newer than the latest failure wins over latestFailureAnyPhase', () => {
		const samePhase = resolveRowStatus(
			{ active: false, phase: null },
			[pullFailed(T(0), 'Descarga de cambios fallida: corte viejo.'), pullReceived(T(10))],
			null,
		);
		expect(samePhase.status).toBe('completado');

		const crossPhase = resolveRowStatus(
			{ active: false, phase: null },
			[pushFailed(T(0), 'Envío de cambios fallido: corte viejo.'), pullReceived(T(10))],
			null,
		);
		expect(crossPhase.status).toBe('completado');
	});

	it('phase null: failure newer than (or tied with) success stays fallido with the real cause', () => {
		const newer = resolveRowStatus(
			{ active: false, phase: null },
			[pullReceived(T(0)), pullFailed(T(10), 'Descarga de cambios fallida: corte actual.')],
			null,
		);
		expect(newer.status).toBe('fallido');
		expect(newer.cause).toContain('corte actual');

		const tied = resolveRowStatus(
			{ active: false, phase: null },
			[pullFailed(T(5)), pullReceived(T(5))],
			null,
		);
		expect(tied.status).toBe('fallido');
	});

	it('phase null: unknown success/failure ordering resolves neutral, never fallido (INV-12)', () => {
		const undatedFailed = { action: 'sync_pull_failed', details: 'Descarga de cambios fallida: sin fecha.', path: 'Proyecto A' };
		const undatedSuccess = { action: 'sync_pull_received', details: 'Descarga completada', path: 'Proyecto A' };
		expect(resolveRowStatus({ active: false, phase: null }, [undatedFailed, undatedSuccess], null).status).toBe('neutral');
		expect(resolveRowStatus({ active: false, phase: null }, [pullFailed(T(10)), undatedSuccess], null).status).toBe('neutral');
		expect(resolveRowStatus({ active: false, phase: null }, [undatedFailed, pullReceived(T(10))], null).status).toBe('neutral');
	});

	it('phase null: a lone failure (dated or not) with no success evidence stays fallido', () => {
		expect(resolveRowStatus({ active: false, phase: null }, [pullFailed(T(0))], null).status).toBe('fallido');
		const undated = { action: 'sync_pull_failed', details: 'Descarga de cambios fallida: sin fecha.', path: 'Proyecto A' };
		expect(resolveRowStatus({ active: false, phase: null }, [undated], null).status).toBe('fallido');
	});
});

function loadPushResponseIndicatesCompletion(): (pushResp: unknown, data: unknown) => boolean {
	const source = extractFunction(actionsSource, 'pushResponseIndicatesCompletion');
	return new Function(`${source}; return pushResponseIndicatesCompletion;`)();
}

describe('CR-02 push responses require real transfer completion evidence', () => {
	const pushResponseIndicatesCompletion = loadPushResponseIndicatesCompletion();

	it('rejects resp.ok=true + resp.status=202 + data.status=queued', () => {
		expect(pushResponseIndicatesCompletion({ ok: true, status: 202 }, { status: 'queued' })).toBe(false);
	});

	it('rejects no-changes-after-error 202', () => {
		expect(pushResponseIndicatesCompletion(
			{ ok: true, status: 202 },
			{ count: 0, status: 'queued', message: 'No hay cambios locales que enviar — ya todo está sincronizado con el propietario' },
		)).toBe(false);
	});

	it('rejects inbox-retry 202 parking, not completed PushChanges', () => {
		expect(pushResponseIndicatesCompletion(
			{ ok: true, status: 202 },
			{ count: 3, status: 'queued', message: 'Cambios encolados en el servidor para entrega cuando el propietario se conecte' },
		)).toBe(false);
	});

	it('rejects accepted/parking/retry 202 without explicit completion', () => {
		expect(pushResponseIndicatesCompletion({ ok: true, status: 202 }, {})).toBe(false);
		expect(pushResponseIndicatesCompletion({ ok: true, status: 202 }, { status: 'parked' })).toBe(false);
		expect(pushResponseIndicatesCompletion({ ok: true, status: 202 }, { status: 'retry' })).toBe(false);
	});

	it('rejects payload.error even on 2xx', () => {
		expect(pushResponseIndicatesCompletion({ ok: true, status: 200 }, { error: 'PushChanges failed' })).toBe(false);
	});

	it('accepts real backend 200 PushChanges success', () => {
		expect(pushResponseIndicatesCompletion({ ok: true, status: 200 }, {})).toBe(true);
		expect(pushResponseIndicatesCompletion({ ok: true, status: 200 }, { count: 2, status: 'parked' })).toBe(true);
	});

	it('numeric 2xx is not blindly accepted; explicit completion evidence can allow non-200 2xx', () => {
		expect(pushResponseIndicatesCompletion({ ok: true, status: 204 }, {})).toBe(false);
		expect(pushResponseIndicatesCompletion({ ok: true, status: 204 }, { transfer_completed: true })).toBe(true);
		expect(pushResponseIndicatesCompletion({ ok: true, status: 201 }, { sync_push_received: true })).toBe(true);
	});
});

async function runPushRemoteChanges(status: number, data: Record<string, unknown>) {
	const pushResponseSource = extractFunction(actionsSource, 'pushResponseIndicatesCompletion');
	const collectSource = extractFunction(actionsSource, 'collectLocalChanges');
	const pushSource = sliceBetween(actionsSource, 'export async function pushRemoteChanges', 'export async function pullRemoteChanges')
		.replace(/^export\s+/m, '');
	const pushResponseIndicatesCompletion = new Function(`${pushResponseSource}; return pushResponseIndicatesCompletion;`)();
	let transferResult: Record<string, unknown> | null = null;
	const hideTransferToast = vi.fn(async (_id: number, result: Record<string, unknown>, _phase: string) => {
		transferResult = result;
	});
	// 24.14-05: pushRemoteChanges is bag-free — collaborators arrive as
	// module bindings, so the eval harness supplies them as Function params
	// (apiRaw fake, real Map for transferAborts, own AbortController inside).
	const pushRemoteChanges = new Function(
		'ConfirmationModal', 'apiRaw', 'showToast', 'renderTransferPanelState',
		'showTransferToast', 'hideTransferToast', 'getParkingStateLabel',
		'loadRemoteProjects', 'refreshPendingState', 'transferStore',
		'transferAborts', 'pushResponseIndicatesCompletion',
		`${collectSource}\n${pushSource}; return pushRemoteChanges;`,
	)(
		{ show: async () => true },
		async () => ({ ok: true, status, json: async () => data }),
		() => {},
		() => {},
		() => {},
		hideTransferToast,
		() => 'parked',
		async () => {},
		async () => {},
		{ state: {} },
		new Map(),
		pushResponseIndicatesCompletion,
	);
	await pushRemoteChanges(1);
	if (!transferResult) throw new Error('hideTransferToast was not called');
	transferResult.created_at = typeof transferResult.created_at === 'string' ? transferResult.created_at : T(2);
	return { transferResult, hideTransferToast };
}

describe('CR-02 pushRemoteChanges constructs honest transferResult for queued pushes', () => {
	const matchingSyncPushFailedThenStarted = [
		pushFailed(T(0), 'Envío de cambios fallido: PushChanges falló.'),
		pushStarted(T(5), 'Reintento'),
	];

	it('resp.ok=true + resp.status=202 + data.status=queued + sync_push_failed + sync_push_started + no sync_push_received is not completado', async () => {
		const { transferResult } = await runPushRemoteChanges(202, { status: 'queued', count: 1 });
		expect(transferResult.ok).not.toBe(true);
		const resolved = resolveRowStatus({ active: false, phase: 'push' }, matchingSyncPushFailedThenStarted, transferResult);
		expect(resolved.status).not.toBe('completado');
		expect(['fallido', 'reintentando']).toContain(resolved.status);
	});

	it('no-changes 202 accompanied by sync_push_failed is not completado', async () => {
		const { transferResult } = await runPushRemoteChanges(202, { status: 'queued', count: 0, message: 'No hay cambios locales que enviar' });
		expect(transferResult.ok).not.toBe(true);
		const resolved = resolveRowStatus({ active: false, phase: 'push' }, [pushFailed()], transferResult);
		expect(resolved.status).not.toBe('completado');
	});

	it('inbox-retry 202 accompanied by sync_push_failed is not completado', async () => {
		const { transferResult } = await runPushRemoteChanges(202, { status: 'queued', count: 4, message: 'Cambios encolados en el servidor' });
		expect(transferResult.ok).not.toBe(true);
		const resolved = resolveRowStatus({ active: false, phase: 'push' }, [pushFailed()], transferResult);
		expect(resolved.status).not.toBe('completado');
	});

	it('real backend 200 PushChanges success can render completado', async () => {
		const { transferResult } = await runPushRemoteChanges(200, { count: 1 });
		expect(transferResult.ok).toBe(true);
		const resolved = resolveRowStatus({ active: false, phase: 'push' }, [], transferResult);
		expect(resolved.status).toBe('completado');
	});

	it('sync_push_failed + stale ok cannot render completado', () => {
		const resolved = resolveRowStatus(
			{ active: false, phase: 'push' },
			[pushStarted(T(0)), pushFailed(T(5), 'Envío de cambios fallido: no responde el propietario.')],
			{ ok: true, created_at: T(1), status: 200, httpStatus: 200, phase: 'push' },
		);
		expect(resolved.status).not.toBe('completado');
	});

	it('parked responses are never rendered as applied or flattened to transfer completado by queued 202', async () => {
		const { transferResult } = await runPushRemoteChanges(202, { status: 'parked', state: 'parked', count: 1 });
		const resolved = resolveRowStatus({ active: false, phase: 'push' }, [pushFailed()], transferResult);
		expect(resolved.status).not.toBe('completado');
		expect(JSON.stringify(resolved)).not.toContain('applied');
	});
});

async function runTrackBackgroundSync(
	resolvedStatus: string,
	opts: { dismissed?: boolean; hasTransferState?: boolean; cause?: string } = {},
) {
	const trackSource = sliceBetween(panelSource, 'async function trackBackgroundSync', '// removeRemoteProject');
	let completionCallback: (() => unknown) | null = null;
	const startPolling = vi.fn();
	const transferStore = {
		startPolling,
		onCompleteOnce: vi.fn((_id: number, fn: () => unknown) => { completionCallback = fn; }),
		state: opts.hasTransferState === false ? {} : { 1: { active: false, phase: 'pull' } },
	};
	const transferDismissed = new Set<string>(opts.dismissed ? ['1'] : []);
	const resolveTransferRowStatus = vi.fn(() => ({ status: resolvedStatus, cause: opts.cause || 'Corte' }));
	const showSyncCompletedToast = vi.fn();
	const showToast = vi.fn();
	const trackBackgroundSync = new Function(
		'transferStore',
		'resolveTransferRowStatus',
		'showSyncCompletedToast',
		'showToast',
		'transferDismissed',
		`${trackSource}; return trackBackgroundSync;`,
	)(transferStore, resolveTransferRowStatus, showSyncCompletedToast, showToast, transferDismissed);
	await trackBackgroundSync(1);
	const registered = completionCallback;
	if (registered) await registered();
	return { startPolling, showSyncCompletedToast, showToast, resolveTransferRowStatus, registered };
}

describe('CR-03 trackBackgroundSync completion routing on retained inactive rows', () => {
	it('active + inactive completed + inactive failed + inactive reintentando + inactive neutral are routed honestly', async () => {
		const active = await runTrackBackgroundSync('bajando');
		expect(active.showSyncCompletedToast).not.toHaveBeenCalled();
		expect(active.showToast).not.toHaveBeenCalled();

		const completed = await runTrackBackgroundSync('completado');
		expect(completed.showSyncCompletedToast).toHaveBeenCalledTimes(1);
		expect(completed.showSyncCompletedToast).toHaveBeenCalledWith('pull', 1);
		expect(completed.showToast).not.toHaveBeenCalled();

		const failed = await runTrackBackgroundSync('fallido', { cause: 'Corte real' });
		expect(failed.showSyncCompletedToast).not.toHaveBeenCalled();
		expect(failed.showToast).toHaveBeenCalledTimes(1);
		expect(String(failed.showToast.mock.calls[0][0])).toContain('Corte real');
		expect(failed.showToast.mock.calls[0][1]).toBe('error');
		expect(String(failed.showToast.mock.calls[0][0])).not.toContain('La sincronización continúa en segundo plano');

		const reintentando = await runTrackBackgroundSync('reintentando');
		expect(reintentando.showSyncCompletedToast).not.toHaveBeenCalled();
		expect(reintentando.showToast).not.toHaveBeenCalled();

		const neutral = await runTrackBackgroundSync('neutral');
		expect(neutral.showSyncCompletedToast).not.toHaveBeenCalled();
		expect(neutral.showToast).not.toHaveBeenCalled();
	});

	it('retained fallido + inactive-only + dismissed + disappeared ids never print stale success', async () => {
		const retainedFailed = await runTrackBackgroundSync('fallido');
		expect(retainedFailed.showSyncCompletedToast).not.toHaveBeenCalled();

		const inactiveOnly = await runTrackBackgroundSync('neutral', { hasTransferState: false });
		expect(inactiveOnly.showSyncCompletedToast).not.toHaveBeenCalled();
		expect(inactiveOnly.showToast).not.toHaveBeenCalled();

		const dismissed = await runTrackBackgroundSync('completado', { dismissed: true });
		expect(dismissed.showSyncCompletedToast).not.toHaveBeenCalled();   // dismissed rows print nothing success

		const disappeared = await runTrackBackgroundSync('neutral', { hasTransferState: false });
		expect(disappeared.showSyncCompletedToast).not.toHaveBeenCalled();
	});

	it('no ad-hoc 120s fallback and no retained-row removal', () => {
		const trackSource = sliceBetween(panelSource, 'async function trackBackgroundSync', '// removeRemoteProject');
		expect(trackSource).not.toContain('120000');
		expect(trackSource).not.toContain('120_000');
		expect(trackSource).not.toContain('setTimeout');
		expect(trackSource).not.toContain('La sincronización continúa en segundo plano');
		expect(trackSource).not.toMatch(/delete\s+transferStore\.state/);
		expect(trackSource).not.toMatch(/transferStore\.state\s*=\s*\{\}/);
	});
});

describe('WR-01 safeProjectName shortens absolute paths independently of markup', () => {
	function nameFor(projectName: string): string {
		const rows = buildTransferRows(
			{ 1: { active: true, phase: 'pull', bytes: 0, total: 0 } },
			[{ id: 1, project_name: projectName }],
			[],
			new Set(),
		);
		return rows[0].name;
	}

	it('extracts final component for Windows, drive, UNC, leading slash and markup-wrapped absolute paths', () => {
		const cases: Array<[string, string]> = [
			['C:\\videos\\foo.mp4', 'foo.mp4'],
			['C:/videos/foo.mp4', 'foo.mp4'],
			['C:\\videos\\<x>', '<x>'],
			['C:\\videos\\<x>\\foo.mp4', 'foo.mp4'],
			['C:\\videos\\foo.mp4</b>', 'foo.mp4'],
			['<b>C:\\videos\\foo.mp4</b>', 'foo.mp4'],
			['C:\\videos\\<x>\\foo.mp4</b>', 'foo.mp4'],
			['C:/videos/foo.mp4</b>', 'foo.mp4'],
			['<b>C:/videos/foo.mp4</b>', 'foo.mp4'],
			['/tmp/renders/final.mov', 'final.mov'],
			['/tmp/<x>/final.mov', 'final.mov'],
			['\\\\server\\share\\clip.mp4', 'clip.mp4'],
			['\\\\server\\share\\<x>\\clip.mp4', 'clip.mp4'],
		];
		for (const [input, expected] of cases) {
			const output = nameFor(input);
			expect(output, input).toBe(expected);
			expect(output, input).not.toContain('C:\\');
			expect(output, input).not.toContain('C:/');
			expect(output, input).not.toContain('/tmp');
			expect(output, input).not.toContain('\\\\server');
			expect(output, input).not.toContain('videos');
		}
	});

	it('preserves inert markup-only names without path separators; never publishes raw path fields', () => {
		const nasty = '<img src=x onerror="alert(1)"> & <b>Proyecto</b>';
		expect(nameFor(nasty)).toBe(nasty);
		expect(panelSource.slice(panelSource.indexOf('function renderTransferPanelRow('), panelSource.indexOf('function retryReasonForStatus'))).not.toMatch(
			/TransferState\.Path|folder_path|local_path|st\.Path|\.path\b/,
		);
	});
});

function causeForDetails(details: string, phase: 'pull' | 'push' = 'pull'): string {
	const result = resolveRowStatus(
		{ active: false, phase },
		[syncEvent(phase === 'pull' ? 'sync_pull_failed' : 'sync_push_failed', T(0), details)],
		null,
	);
	return result.cause;
}

function causeForActionError(error: string): string {
	return resolveRowStatus({ active: false, phase: 'pull' }, [], { error, phase: 'pull' }).cause;
}

describe('WR-02 shortCause preserves real causes and truncates only real sentence boundaries', () => {
	it('does not truncate periods inside video.mp4, .gguf, .part, .mkv, .mov, or version 1.0', () => {
		expect(causeForDetails('no se pudo abrir video.mp4: acceso denegado')).toContain('video.mp4');
		expect(causeForDetails('no se pudo abrir video.mp4: acceso denegado')).toContain('acceso denegado');
		expect(causeForDetails('Inkling-2-Mini-Q4_K_M.gguf no se pudo leer')).toContain('Inkling-2-Mini-Q4_K_M.gguf');
		expect(causeForDetails('Inkling-2-Mini-Q4_K_M.gguf.part no se pudo reanudar')).toContain('Inkling-2-Mini-Q4_K_M.gguf.part');
		expect(causeForDetails('video.mkv no se pudo abrir')).toContain('video.mkv');
		expect(causeForDetails('video.mov no se pudo abrir')).toContain('video.mov');
		expect(causeForDetails('version 1.0 no responde')).toContain('1.0');
	});

	it('file.mp4. Acceso denegado splits at real boundary while preserving file.mp4', () => {
		const cause = causeForDetails('file.mp4. Acceso denegado');
		expect(cause).toContain('file.mp4');
		expect(cause).not.toMatch(/^file\.\s/);       // not a split at the period inside file.mp4
		expect(cause).not.toContain('file. Acceso');   // split at real boundary, not inside extension
		expect(cause).not.toContain('file.mp4. Acceso denegado');   // real sentence boundary removes later sentence
		expect(cause.startsWith('file.mp4.')).toBe(true);
	});

	it('shortCause does not split inside URLs, paths, known abbreviations, or markup', () => {
		const url = causeForDetails('no se pudo abrir https://example.test/video.mp4. Revisa la conexión');
		expect(url).toContain('https://example.test/video.mp4');
		const path = causeForDetails('no se pudo abrir C:\\videos\\foo.mp4: acceso denegado');
		expect(path).toContain('C:\\videos\\foo.mp4');
		const markup = causeForDetails('<img src=x onerror="alert(1)"> & <b>Proyecto</b>');
		expect(markup).toContain('<img src=x onerror="alert(1)">');
		const abbreviation = causeForDetails('p.ej. no responde el propietario');
		expect(abbreviation.startsWith('p.ej.')).toBe(true);   // p.ej. period is not sentence end; leading p.ej. remains
	});

	it('long causes truncate at word boundary under max length, not by losing extension periods first', () => {
		const long = 'no se pudo abrir video.mp4 porque ' + 'el propietario no responde correctamente '.repeat(10) + 'acción final';
		const cause = causeForDetails(long);
		expect(cause.length).toBeLessThanOrEqual(120);
		expect(cause).toContain('video.mp4');
		expect(cause).not.toContain('video. ');
	});

	it('strips known Spanish prefixes and uses honest fallback, never invented cause', () => {
		expect(causeForDetails('Descarga de cambios fallida: no se pudo abrir video.mp4: acceso denegado')).toContain('video.mp4');
		expect(causeForDetails('Descarga de cambios fallida: no se pudo abrir video.mp4: acceso denegado')).not.toContain('Descarga de cambios fallida');
		expect(causeForDetails('Envío de cambios fallido: no responde el propietario.', 'push')).toContain('no responde el propietario');
		expect(causeForDetails('   ')).toBe('No se pudo completar la transferencia.');
	});

	it('English POST err is not silently dropped, invented as a cause, or mis-truncated inside filenames', () => {
		const cause = causeForActionError('no se pudo abrir video.mp4: acceso denegado');   // message text can be Spanish
		expect(cause).toContain('video.mp4');
		const english = causeForActionError('open video.mp4: access denied');
		expect(english).toContain('video.mp4');
		expect(english).not.toMatch(/open video\.\s/);   // period inside video.mp4 is not a sentence boundary
		expect(english.trim()).not.toBe('');
	});
});

describe('WR-03 invalid speed samples reset speedSamples; no bridge across bad data', () => {
	const PHASE = 'pull';
	const STARTED = T(0);

	it('render-level valid → invalid → valid resets instead of bridging across invalid sample', () => {
		function renderOne(bytes: unknown, seconds: number, updatedOverride: unknown = undefined) {
			const updated = updatedOverride === undefined ? T(seconds) : updatedOverride;
			const rows = buildTransferRows(
				{ 1: { active: true, phase: PHASE, bytes, total: 1_000_000, started: STARTED, updated } },
				[{ id: 1, project_name: 'Proyecto A' }],
				[],
				new Set(),
			);
			return rows[0].speed;
		}

		_resetTransferPanelForTests();
		expect(renderOne(1000, 0)).toBe(NEUTRAL_SPEED);
		expect(renderOne(3000, 1)).not.toBe(NEUTRAL_SPEED);   // establish contiguous valid sample
		_resetTransferPanelForTests();

		expect(renderOne(1000, 0)).toBe(NEUTRAL_SPEED);
		expect(renderOne(3000, 1)).not.toBe(NEUTRAL_SPEED);   // valid @t0 + valid @t1 contiguous; hmm restarted

		_resetTransferPanelForTests();
		expect(renderOne(1000, 0)).toBe(NEUTRAL_SPEED);       // valid @t0
		expect(renderOne(null, 1)).toBe(NEUTRAL_SPEED);       // invalid @t1 resets
		expect(renderOne(5000, 2)).toBe(NEUTRAL_SPEED);       // valid @t2 cannot bridge t0→t2
		expect(renderOne(7000, 3)).not.toBe(NEUTRAL_SPEED);   // contiguous valid @t3 after valid @t2
	});

	it('sampleTransferSpeed valid → invalid → valid resets, including inactive-without-bytes', () => {
		// sampleTransferSpeed consumes status payloads; bytes/updated shape real backend samples.
		function sample(status: Record<string, unknown>) {
			return sampleTransferSpeed(1, { phase: PHASE, started: STARTED, ...status });
		}
		_resetTransferPanelForTests();
		expect(sample({ bytes: 1000, updated: T(0) })).toBe(NEUTRAL_SPEED);
		expect(sample({ bytes: 3000, updated: T(1) })).not.toBe(NEUTRAL_SPEED);
		_resetTransferPanelForTests();

		expect(sample({ bytes: 1000, updated: T(0) })).toBe(NEUTRAL_SPEED);
		expect(sample({ bytes: null, updated: T(1) })).toBe(NEUTRAL_SPEED);
		expect(sample({ bytes: 5000, updated: T(2) })).toBe(NEUTRAL_SPEED);
		expect(sample({ bytes: 7000, updated: T(3) })).not.toBe(NEUTRAL_SPEED);
		_resetTransferPanelForTests();

		expect(sample({ bytes: 1000, updated: T(0) })).toBe(NEUTRAL_SPEED);
		expect(sample({ active: false, updated: T(1) })).toBe(NEUTRAL_SPEED);   // inactive-without-bytes
		expect(sample({ bytes: 5000, updated: T(2) })).toBe(NEUTRAL_SPEED);
		expect(sample({ bytes: 7000, updated: T(3) })).not.toBe(NEUTRAL_SPEED);
	});

	it('invalid bytes/updated, dt===0, dt<0, delta===0 real 0 B/s, delta<0, phase, started, byte regression, per-rpID', () => {
		_resetTransferPanelForTests();
		expect(sampleTransferSpeed(1, { bytes: 1000, updated: T(0), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);
		expect(sampleTransferSpeed(1, { bytes: 1000, updated: T(1), phase: 'pull', started: STARTED })).toBe('0 B/s');
		expect(sampleTransferSpeed(1, { bytes: 1001, updated: T(1), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);   // dt===0
		_resetTransferPanelForTests();
		expect(sampleTransferSpeed(1, { bytes: 1000, updated: T(0), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);
		expect(sampleTransferSpeed(1, { bytes: 2000, updated: T(1), phase: 'pull', started: STARTED })).not.toBe(NEUTRAL_SPEED);
		expect(sampleTransferSpeed(1, { bytes: 3000, updated: T(0), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);   // dt<0
		_resetTransferPanelForTests();
		expect(sampleTransferSpeed(1, { bytes: 1000, updated: T(0), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);
		expect(sampleTransferSpeed(1, { bytes: 1000, updated: T(1), phase: 'pull', started: STARTED })).toBe('0 B/s');   // delta===0
		_resetTransferPanelForTests();
		expect(sampleTransferSpeed(1, { bytes: 1000, updated: T(0), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);
		expect(sampleTransferSpeed(1, { bytes: 900, updated: T(1), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);   // delta<0 / byte regression
		_resetTransferPanelForTests();
		expect(sampleTransferSpeed(1, { bytes: 900, updated: T(2), phase: 'pull', started: STARTED })).toBe(NEUTRAL_SPEED);   // reset seeds current lower count
	});
});

interface PanelRow {
	rpId: number;
	name: string;
	direction: string;
	bytes: number;
	total: number;
	pct: number | null;
	speed: string;
	status: string;
	cause: string;
	phase: 'push' | 'pull' | null;
	active?: boolean;
}

function makePanelRow(overrides: Partial<PanelRow> = {}): PanelRow {
	return {
		rpId: 1,
		name: 'Proyecto A',
		direction: 'bajando',
		bytes: 1,
		total: 2,
		pct: 50,
		speed: '0 B/s',
		status: 'fallido',
		cause: 'Corte',
		phase: 'pull',
		...overrides,
	};
}

function setupRenderTransferPanelState(initialRows: PanelRow[]) {
	const extracted = [
		'makePanelSpan',
		'panelStatusLabel',
		'panelDirectionLabel',
		'panelDirectionText',
		'formatTransferBytes',
		'pickRelevantTransfer',
		'renderTransferPanelRow',
		'updateTransferPanelRow',
		'retryReasonForStatus',
		'announceTransferPanelChanges',
		'captureTransferPanelFocus',
		'findTransferButton',
		'matchingTransferButton',
		'sensibleTransferRowButton',
		'restoreTransferPanelFocus',
		'renderTransferPanelRows',
	].map(name => extractFunction(panelSource, name));
	const renderSource = sliceBetween(panelSource, 'function renderTransferPanelState(state)', 'transferStore.subscribe(renderTransferToastState);');

	const renderStateSource = extracted.join('\n') + '\n' + renderSource;
	const params = [
		'document',
		'buildTransferRows',
		'transferActionResults',
		'transferDismissed',
		'transferProjectsCache',
		'transferActivityCache',
		'transferAnnouncedStatuses',
		'NEUTRAL_SPEED',
		'STATUS_LABELS',
		'formatBytes',
		'transferAborts',
	];
	let currentRows = initialRows;
	const renderTransferPanelState = new Function(...params, `${renderStateSource}; return renderTransferPanelState;`)(
		document,
		() => currentRows,
		{},
		new Set(),
		[],
		{},
		new Map(),
		NEUTRAL_SPEED,
		{ subiendo: 'subiendo', bajando: 'bajando', reintentando: 'reintentando', completado: 'completado', fallido: 'fallido', neutral: 'sin estado' },
		(value: number) => `${value} B`,
		new Map(),
	) as (state: Record<string, unknown>) => void;

	document.body.innerHTML = `
		<div id="transfer-panel" class="hidden">
			<button id="transfer-panel-toggle" type="button" aria-expanded="true" aria-controls="transfer-panel-detail">Transferencias</button>
			<div id="transfer-panel-detail">
				<ul id="transfer-panel-list"></ul>
			</div>
			<div id="transfer-panel-summary"></div>
			<div id="transfer-panel-status" role="status" aria-live="polite"></div>
		</div>`;
	const panel = document.getElementById('transfer-panel') as HTMLElement;
	const list = document.getElementById('transfer-panel-list') as HTMLElement;
	const detail = document.getElementById('transfer-panel-detail') as HTMLElement;
	detail.hidden = false;

	return {
		panel,
		list,
		render(rows: PanelRow[] = currentRows) {
			currentRows = rows;
			renderTransferPanelState({ 1: { active: true } });
		},
	};
}

describe('WR-04 keyed in-place rendering preserves focus, disabled reasons, aria, scroll, controls', () => {
	it('retained rows update in place; no list rebuilding per tick', () => {
		const { list, render } = setupRenderTransferPanelState([makePanelRow({ rpId: 1 }), makePanelRow({ rpId: 2, name: 'Proyecto B', status: 'subiendo' })]);
		render();
		const firstLi = list.querySelector('[data-rp-id="1"]') as HTMLElement;
		const secondLi = list.querySelector('[data-rp-id="2"]') as HTMLElement;
		const firstRetry = firstLi.querySelector('.transfer-panel-retry') as HTMLButtonElement;
		const progress = firstLi.querySelector('progress') as HTMLProgressElement;
		expect(firstRetry.disabled).toBe(false);
		// D-24.15-03 deliberately flips the old WR-04 pin: a fallido row with a
		// known direction shows Reintentar as its ONLY action, so Ocultar aviso
		// must be absent here. Do not "restore" dismiss-alongside-retry.
		expect(firstLi.querySelector('.transfer-panel-dismiss')).toBeNull();
		expect(progress.hasAttribute('value')).toBe(true);

		render([
			makePanelRow({ rpId: 1, name: 'Proyecto A editado', status: 'reintentando', pct: 75, speed: '1 KB/s', cause: 'Nuevo corte' }),
			makePanelRow({ rpId: 2, name: 'Proyecto B', status: 'subiendo', pct: null }),
		]);

		const retainedLi = list.querySelector('[data-rp-id="1"]') as HTMLElement;
		expect(retainedLi).toBe(firstLi);
		expect(list.querySelector('[data-rp-id="2"]')).toBe(secondLi);
		expect(retainedLi.querySelector('.transfer-panel-retry')).toBe(firstRetry);
		expect(retainedLi.querySelector('.transfer-panel-name')?.textContent).toBe('Proyecto A editado');
		expect(retainedLi.querySelector('.transfer-panel-row-status')?.textContent).toBe('reintentando');
		expect(retainedLi.querySelector('.transfer-panel-cause')?.textContent).toBe('Nuevo corte');
		expect((retainedLi.querySelector('progress') as HTMLProgressElement).getAttribute('value')).toBe('75');
		expect((retainedLi.querySelector('.transfer-panel-speed') as HTMLElement).textContent).toContain('1 KB/s');
		expect(firstRetry.disabled).toBe(true);
		expect(firstRetry.title).toBe('La transferencia ya se está reintentando; espera a que termine.');
		expect(firstRetry.getAttribute('aria-label')).toBe('Reintentar transferencia de Proyecto A editado');
		expect(firstRetry.getAttribute('aria-describedby')).toBe('transfer-retry-reason-1');
		expect(retainedLi.querySelector('.transfer-panel-retry-reason')?.textContent).toContain('reintentando');
		expect(retainedLi.querySelector('.transfer-panel-dismiss')).toBeNull();   // dismiss removed only because controls changed
		expect((list.querySelector('[data-rp-id="2"] progress') as HTMLProgressElement).hasAttribute('value')).toBe(false);

		render([makePanelRow({ rpId: 1, status: 'fallido', cause: '', pct: null }), makePanelRow({ rpId: 3, name: 'Proyecto C' })]);
		expect((list.querySelector('[data-rp-id="1"] progress') as HTMLProgressElement).hasAttribute('value')).toBe(false);
		expect(list.querySelector('[data-rp-id="1"] .transfer-panel-cause')).toBeNull();   // cause removed
		expect(list.querySelector('[data-rp-id="2"]')).toBeNull();                         // disappearing row removed
		expect(list.querySelector('[data-rp-id="3"]')).toBeTruthy();                       // newly appearing row added
	});

	it('keyboard focus on Reintentar / Ocultar aviso / toggle / retained rows is not destroyed across status changes', () => {
		const { panel, list, render } = setupRenderTransferPanelState([makePanelRow({ status: 'fallido' })]);
		render();
		const retry = list.querySelector('.transfer-panel-retry') as HTMLButtonElement;
		retry.focus();
		render([makePanelRow({ status: 'fallido', cause: 'Corte actualizado', pct: 10 })]);
		expect(document.activeElement).toBe(retry);

		render([makePanelRow({ status: 'reintentando', cause: 'Reintentando', pct: 10 })]);
		expect(document.activeElement).toBe(retry);   // retry remains rendered but disabled

		// D-24.15-03: with a known direction a fallido row's only button is
		// Reintentar, so the dismiss-focus pin now uses a fallido row without a
		// known direction — where Ocultar aviso is the sole action. The focus
		// assertions below stay exactly as strong as before.
		const dismissSetup = setupRenderTransferPanelState([makePanelRow({ status: 'fallido', phase: null })]);
		dismissSetup.render();
		const dismiss = dismissSetup.list.querySelector('.transfer-panel-dismiss') as HTMLButtonElement;
		dismiss.focus();
		dismissSetup.render([makePanelRow({ status: 'fallido', phase: null, cause: 'Corte actualizado' })]);
		expect(document.activeElement).toBe(dismiss);
		dismissSetup.render([makePanelRow({ status: 'completado', cause: '', pct: 100 })]);
		expect(document.activeElement).not.toBe(document.body);
		expect((document.activeElement as HTMLElement).tagName).not.toBe('PROGRESS');
		expect((document.activeElement as HTMLElement).id === 'transfer-panel-toggle' || dismissSetup.list.contains(document.activeElement)).toBe(true);

		const toggle = document.getElementById('transfer-panel-toggle') as HTMLButtonElement;   // current dismiss setup panel
		void panel;
		void toggle;
	});

	it('captures/restores panel toggle focus and scroll across renders; never focuses <progress>', () => {
		const { panel, list, render } = setupRenderTransferPanelState([makePanelRow({ status: 'fallido' })]);
		render();
		const toggle = document.getElementById('transfer-panel-toggle') as HTMLButtonElement;
		toggle.focus();
		list.scrollTop = 33;
		list.scrollLeft = 4;
		panel.scrollTop = 17;
		panel.scrollLeft = 2;
		render([makePanelRow({ status: 'fallido', cause: 'Corte actualizado' })]);
		expect(document.activeElement).toBe(toggle);
		expect(list.scrollTop).toBe(33);
		expect(list.scrollLeft).toBe(4);
		expect(panel.scrollTop).toBe(17);
		expect(panel.scrollLeft).toBe(2);

		const renderedProgress = list.querySelector('progress') as HTMLProgressElement;
		expect(renderedProgress.hasAttribute('tabindex')).toBe(false);
		expect((document.activeElement as HTMLElement).tagName).not.toBe('PROGRESS');
	});

	it('actions and disabled-reason order remains stable when retry/dismiss controls persist', () => {
		const { list, render } = setupRenderTransferPanelState([makePanelRow({ status: 'subiendo' })]);
		render();
		const li = list.querySelector('[data-rp-id="1"]') as HTMLElement;
		const actions = li.querySelector('.transfer-panel-row-actions') as HTMLElement;
		const order1 = Array.from(actions.children).map(el => (el as HTMLElement).className);
		render([makePanelRow({ status: 'reintentando', cause: 'Corte actualizado' })]);
		const order2 = Array.from(actions.children).map(el => (el as HTMLElement).className);
		expect(order2).toEqual(order1);
		expect(order1).toContain('transfer-panel-retry');
		expect(order1).toContain('transfer-panel-retry-reason');
	});
});

describe('D-24.15-03 failed row is minimal: name + honest cause + exactly one primary action', () => {
	function actionButtons(li: HTMLElement): HTMLElement[] {
		return Array.from(li.querySelectorAll('.transfer-panel-row-actions button')) as HTMLElement[];
	}

	it('Test 1 — fallido with known direction (pull): name + cause by textContent and only enabled Reintentar', () => {
		const { list, render } = setupRenderTransferPanelState([
			makePanelRow({ status: 'fallido', phase: 'pull', cause: 'No responde el propietario al descargar el manifiesto' }),
		]);
		render();
		const li = list.querySelector('[data-rp-id="1"]') as HTMLElement;
		expect(li.querySelector('.transfer-panel-name')?.textContent).toBe('Proyecto A');
		expect(li.querySelector('.transfer-panel-cause')?.textContent).toBe('No responde el propietario al descargar el manifiesto');
		const retry = li.querySelector('.transfer-panel-retry') as HTMLButtonElement;
		expect(retry).toBeTruthy();
		expect(retry.disabled).toBe(false);
		expect(actionButtons(li)).toHaveLength(1);
		expect(actionButtons(li)[0]).toBe(retry);
		expect(li.querySelector('.transfer-panel-dismiss')).toBeNull();
		expect(li.querySelector('.transfer-panel-clear')).toBeNull();
		expect(li.querySelector('.transfer-panel-cancel')).toBeNull();
		expect(li.querySelector('.transfer-panel-cancel-reason')).toBeNull();
		expect(li.querySelector('.transfer-panel-retry-reason')).toBeNull();
	});

	it('Test 2 — fallido without known direction (phase null): only Ocultar aviso, no retry button at all', () => {
		const { list, render } = setupRenderTransferPanelState([
			makePanelRow({ status: 'fallido', phase: null, cause: 'No responde el propietario al descargar el manifiesto' }),
		]);
		render();
		const li = list.querySelector('[data-rp-id="1"]') as HTMLElement;
		expect(li.querySelector('.transfer-panel-name')?.textContent).toBe('Proyecto A');
		expect(li.querySelector('.transfer-panel-cause')?.textContent).toBe('No responde el propietario al descargar el manifiesto');
		const dismiss = li.querySelector('.transfer-panel-dismiss') as HTMLButtonElement;
		expect(dismiss).toBeTruthy();
		expect(dismiss.textContent).toBe('Ocultar aviso');
		expect(actionButtons(li)).toHaveLength(1);
		expect(actionButtons(li)[0]).toBe(dismiss);
		expect(li.querySelector('.transfer-panel-retry')).toBeNull();
		expect(li.querySelector('.transfer-panel-clear')).toBeNull();
		expect(li.querySelector('.transfer-panel-cancel')).toBeNull();
		expect(li.querySelector('.transfer-panel-cancel-reason')).toBeNull();
		expect(li.querySelector('.transfer-panel-retry-reason')).toBeNull();
	});

	it('Test 3 — fallido still marked active never shows Interrumpir or its reason, even after a bajando render', () => {
		const { list, render } = setupRenderTransferPanelState([
			makePanelRow({ status: 'bajando', direction: 'bajando', active: true }),
		]);
		render();
		const li = list.querySelector('[data-rp-id="1"]') as HTMLElement;
		// Guardian: the in-flight render really carries the cancel controls, so
		// the terminal render below must actively prune them (button AND reason).
		expect(li.querySelector('.transfer-panel-cancel')).toBeTruthy();
		expect(li.querySelector('.transfer-panel-cancel-reason')?.textContent).toBe('No se puede interrumpir esta transferencia desde aquí.');
		render([makePanelRow({ status: 'fallido', active: true, cause: 'Corte real al descargar' })]);
		expect(li.querySelector('.transfer-panel-name')?.textContent).toBe('Proyecto A');
		expect(li.querySelector('.transfer-panel-cause')?.textContent).toBe('Corte real al descargar');
		expect(li.querySelector('.transfer-panel-cancel')).toBeNull();
		expect(li.querySelector('.transfer-panel-cancel-reason')).toBeNull();
		expect(li.querySelector('.transfer-panel-clear')).toBeNull();
		expect(li.querySelector('.transfer-panel-dismiss')).toBeNull();
		expect(li.querySelector('.transfer-panel-retry-reason')).toBeNull();
		expect(actionButtons(li)).toHaveLength(1);
		expect((li.querySelector('.transfer-panel-retry') as HTMLButtonElement).disabled).toBe(false);
	});

	it('Test 4 — non-terminal rows keep current INV-13 behaviour (guardian, must already pass)', () => {
		const uploading = setupRenderTransferPanelState([
			makePanelRow({ status: 'subiendo', direction: 'subiendo', phase: 'pull', active: true }),
		]);
		uploading.render();
		const upLi = uploading.list.querySelector('[data-rp-id="1"]') as HTMLElement;
		const upRetry = upLi.querySelector('.transfer-panel-retry') as HTMLButtonElement;
		expect(upRetry.disabled).toBe(true);
		expect(upLi.querySelector('.transfer-panel-retry-reason')?.textContent).toContain('subiendo');
		const upCancel = upLi.querySelector('.transfer-panel-cancel') as HTMLButtonElement;
		expect(upCancel).toBeTruthy();
		expect(upCancel.disabled).toBe(true);
		expect(upLi.querySelector('.transfer-panel-cancel-reason')?.textContent).toBe('No se puede interrumpir esta transferencia desde aquí.');

		const downloading = setupRenderTransferPanelState([
			makePanelRow({ status: 'bajando', direction: 'bajando', phase: 'push', active: true }),
		]);
		downloading.render();
		const downLi = downloading.list.querySelector('[data-rp-id="1"]') as HTMLElement;
		const downRetry = downLi.querySelector('.transfer-panel-retry') as HTMLButtonElement;
		expect(downRetry.disabled).toBe(true);
		expect(downLi.querySelector('.transfer-panel-retry-reason')?.textContent).toContain('bajando');
		expect((downLi.querySelector('.transfer-panel-cancel') as HTMLButtonElement).disabled).toBe(true);
		expect(downLi.querySelector('.transfer-panel-cancel-reason')?.textContent).toBe('No se puede interrumpir esta transferencia desde aquí.');

		const completed = setupRenderTransferPanelState([
			makePanelRow({ status: 'completado', phase: 'pull', cause: '', pct: 100 }),
		]);
		completed.render();
		const doneLi = completed.list.querySelector('[data-rp-id="1"]') as HTMLElement;
		expect(doneLi.querySelector('.transfer-panel-retry')).toBeNull();
		expect(doneLi.querySelector('.transfer-panel-dismiss')?.textContent).toBe('Ocultar aviso');
		expect(doneLi.querySelector('.transfer-panel-clear')?.textContent).toBe('Eliminar');
	});
});

describe('WR-05 positive rates below displayed precision are not printed as real 0 B/s', () => {
	it('proven positive rate that would round to 0 B/s prints < 1 B/s, not 0 B/s or —', () => {
		const current = { bytes: 1001, updatedMs: T0_MS + 1_000_000, phase: 'pull', started: STARTED_PULL };   // 1 B in 1000 s = 0.001 B/s
		const previous = { bytes: 1000, updatedMs: T0_MS, phase: 'pull', started: STARTED_PULL };
		const output = formatSpeed(current, previous, undefined);
		expect(output).toBe('< 1 B/s');
		expect(output).not.toBe('0 B/s');
		expect(output).not.toBe(NEUTRAL_SPEED);
	});

	it('0 B/s is reserved for measured zero throughput; — only for no reliable sample', () => {
		const previous = { bytes: 1000, updatedMs: T0_MS, phase: 'pull', started: STARTED_PULL };
		const zero = formatSpeed({ ...previous, updatedMs: T0_MS + 1000 }, previous, undefined);
		expect(zero).toBe('0 B/s');
		expect(formatSpeed({ ...previous, updatedMs: T0_MS + 1000, bytes: 1001 }, previous, undefined)).not.toBe('0 B/s');   // positive real rate
		expect(formatSpeed(previous, null, undefined)).toBe(NEUTRAL_SPEED);
	});
});

describe('24.14 UAT regression — migrated callees resolve by direct import', () => {
	it('transfer-panel-actions imports the workspace-copy helpers from parking-view', () => {
		expect(panelSource).toContain("import { getWorkspaceCopyLabel, renderWorkspaceCopiaRow } from './parking-view.js';");
	});

	it('sync-actions imports close-guard, RemotePurgeModal and loadServerDashboard directly', () => {
		expect(syncActionsSource).toContain("import { CLOSE_GUARD_MESSAGE, requestAppClose } from './close-guard.js';");
		expect(syncActionsSource).toContain("import { RemotePurgeModal } from '../ui/app-modals.js';");
		expect(syncActionsSource).toContain("import { loadServerDashboard } from '../server/server-dashboard.js';");
		expect(syncActionsSource).not.toContain("typeof loadServerDashboard");
		expect(syncActionsSource).not.toContain("typeof serverMode !== 'undefined'");
		expect(syncActionsSource).not.toContain('!serverMode)');
	});
});

describe('IN-02 backup list escapes backend ids interpolated into innerHTML attributes', () => {
	it('hostile b.id / project id cannot break out of data-id / data-project-id', async () => {
		document.body.innerHTML = '<div id="copies-list"></div><span id="copies-count"></span>';
		const listEl = document.getElementById('copies-list') as HTMLElement;
		const hostileBackupId = '7" onmouseover="alert(1)';
		const hostileProjectId = '9"><script>alert(2)</script>';
		let seenUrl = '';
		const loadSource = extractFunction(panelSource, 'loadBackupList');
		const humanSizeSource = extractFunction(panelSource, 'humanSize');
		const loadBackupList = new Function(
			'document',
			'apiRaw',
			'escapeHtml',
			'getWorkspaceCopyLabel',
			'renderWorkspaceCopiaRow',
			'renderEmptyState',
			`${loadSource}\n${humanSizeSource}; return loadBackupList;`,
		)(
			document,
			async (url: string) => {
				seenUrl = url;
				return {
					ok: true,
					json: async () => ({
						backups: [{ id: hostileBackupId, original_path: 'copia.txt', size: 2048, decision: '', category: 'respaldo', created_at: T(0) }],
						workspace_copies: [],
					}),
				};
			},
			escapeHtml,
			() => 'rechazo',
			() => '',
			() => '',
		) as (id: string) => Promise<void>;

		await loadBackupList(hostileProjectId);

		expect(seenUrl).not.toContain('<script>');
		expect(listEl.querySelector('script')).toBeNull();
		const restore = listEl.querySelector('[data-action="transfer-backup-restore"]') as HTMLButtonElement;
		expect(restore).toBeTruthy();
		expect(restore.hasAttribute('onmouseover')).toBe(false);
		expect(restore.dataset.id).toBe(hostileBackupId);          // value survives literally, as data
		expect(restore.dataset.projectId).toBe(hostileProjectId);
		const download = listEl.querySelector('[data-action="transfer-backup-download"]') as HTMLButtonElement;
		expect(download.hasAttribute('onmouseover')).toBe(false);
		expect(download.dataset.id).toBe(hostileBackupId);
	});
});

// SC3 Task 3 (INV-07/08/12): the Copia resend action restores the preserved
// bytes through the existing restore endpoint and only then pushes them as
// a NEW change; it shows no success toast of its own before both acks, and
// a restore refusal surfaces the backend error and never pushes.
describe('SC3 copia resend: restore ack gates the push as a new change', () => {
	function buildPanelActions(deps: {
		confirm: (msg: string) => Promise<boolean>;
		apiRaw: (url: string, opts?: unknown) => Promise<{ ok: boolean; status?: number; json: () => Promise<Record<string, unknown>> }>;
		showToast: (msg: string, kind: string) => void;
		pushRemoteChanges: (id: number) => Promise<void>;
		loadBackupList: (id: number) => Promise<void>;
	}) {
		const tailStart = panelSource.indexOf('let transferActionsStarted');
		expect(tailStart).toBeGreaterThan(-1);
		const tail = panelSource.slice(tailStart).replace('export function initTransferActions', 'function initTransferActions');
		let captured: Map<string, (ev: unknown) => Promise<void>> | null = null;
		const factory = new Function(
			'delegateActions', 'ConfirmationModal', 'apiRaw', 'showToast', 'pushRemoteChanges', 'loadBackupList',
			`${tail}\nreturn initTransferActions;`,
		);
		const init = factory(
			(map: Map<string, (ev: unknown) => Promise<void>>) => { captured = map; },
			{ show: deps.confirm },
			deps.apiRaw,
			deps.showToast,
			deps.pushRemoteChanges,
			deps.loadBackupList,
		) as () => void;
		init();
		return captured as unknown as Map<string, (ev: unknown) => Promise<void>>;
	}

	function resendButton(): HTMLButtonElement {
		const btn = document.createElement('button');
		btn.dataset.action = 'transfer-copia-resend';
		btn.dataset.id = '5';
		btn.dataset.projectId = '9';
		btn.dataset.path = 'scene.prproj';
		document.body.appendChild(btn);
		return btn;
	}

	it('confirma nombrando la ruta, restaura y solo tras el ack empuja como cambio nuevo', async () => {
		document.body.innerHTML = '';
		const calls: string[] = [];
		const actions = buildPanelActions({
			confirm: async (msg: string) => { calls.push(`confirm:${msg}`); return true; },
			apiRaw: async (url: string, opts?: { body?: string }) => {
				calls.push(`restore:${url}:${opts?.body ?? ''}`);
				return { ok: true, json: async () => ({ message: 'backup restored' }) };
			},
			showToast: (msg: string, kind: string) => { calls.push(`toast:${kind}:${msg}`); },
			pushRemoteChanges: async (id: number) => { calls.push(`push:${id}`); },
			loadBackupList: async (id: number) => { calls.push(`reload:${id}`); },
		});
		const handler = actions.get('transfer-copia-resend');
		expect(handler, 'transfer-copia-resend registered in DOM_ACTIONS map').toBeTruthy();
		await handler!({ target: resendButton() });

		expect(calls[0]).toContain('confirm:');
		expect(calls[0]).toContain('scene.prproj');
		expect(calls[0]).toContain('no se borra');
		expect(calls[1]).toBe('restore:/api/remote-projects/backups/restore:{"id":5}');
		expect(calls[2]).toBe('push:9');
		// No success toast of the resend handler before/between acks (INV-12):
		// pushRemoteChanges owns the parked-state toast in production.
		expect(calls.some((c) => c.startsWith('toast:success'))).toBe(false);
		expect(calls.some((c) => c.startsWith('toast:'))).toBe(false);
	});

	it('si restore rechaza, muestra el error del backend y NO empuja', async () => {
		document.body.innerHTML = '';
		const calls: string[] = [];
		const actions = buildPanelActions({
			confirm: async () => true,
			apiRaw: async () => ({ ok: false, status: 400, json: async () => ({ error: 'no se puede restaurar la copia' }) }),
			showToast: (msg: string, kind: string) => { calls.push(`toast:${kind}:${msg}`); },
			pushRemoteChanges: async (id: number) => { calls.push(`push:${id}`); },
			loadBackupList: async () => { calls.push('reload'); },
		});
		await actions.get('transfer-copia-resend')!({ target: resendButton() });
		expect(calls.some((c) => c.startsWith('push:'))).toBe(false);
		expect(calls).toContain('toast:error:Error al restaurar: no se puede restaurar la copia');
	});

	it('sin confirmación del usuario no restaura ni empuja', async () => {
		document.body.innerHTML = '';
		const calls: string[] = [];
		const actions = buildPanelActions({
			confirm: async () => false,
			apiRaw: async () => { calls.push('restore'); return { ok: true, json: async () => ({}) }; },
			showToast: (msg: string, kind: string) => { calls.push(`toast:${kind}:${msg}`); },
			pushRemoteChanges: async (id: number) => { calls.push(`push:${id}`); },
			loadBackupList: async () => { calls.push('reload'); },
		});
		await actions.get('transfer-copia-resend')!({ target: resendButton() });
		expect(calls).toEqual([]);
	});
});

// 24.15-05 Task 1 (tracer, G-24.15-3b): tick() must persist its conclusion
// from a recompute AFTER this tick's own /api/activity refresh, never from
// the pre-refresh cache; an evidence-less idle probe settles idle+neutral.
describe('24.15-05 tick post-refresh recompute (G-24.15-3b)', () => {
	it('(vi) success arriving only in this tick activity refresh settles completado, never neutral/fallido', async () => {
		const success = { action: 'sync_push_received', path: 'Proyecto G', project_id: 9, created_at: T(10) };
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=9') return { ok: true, json: async () => ({ active: false }) };
			if (url === '/api/remote-projects/pull/status?id=9') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [success] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		// sawActive long ago: well outside the 60 s start-grace window, and the
		// pre-refresh activity cache is empty, so the provisional resolution
		// can only be fallido (degraded to neutral without a recompute).
		ctx.store.state[9] = { active: true, phase: 'push', sawActive: true, startedAt: Date.now() - 120000, bytes: 5, total: 10 };

		await ctx.store.tick();

		expect(apiRaw).toHaveBeenCalledWith('/api/activity?type=sync');
		expect(ctx.store.state[9].resolvedStatus).toBe('completado');
		// 24.15-08 (G-24.15-4D): a tick-settled completado row retires
		// automatically — it no longer stays painted for manual dismiss.
		const rows = buildTransferRows(ctx.store.state, [{ id: 9, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		expect(rows.find(r => r.rpId === 9)).toBeUndefined();
	});

	it('idle probe with no real attempt settles idle+neutral and produces no row', async () => {
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=7') return { ok: true, json: async () => ({ active: false }) };
			if (url === '/api/remote-projects/pull/status?id=7') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		ctx.store.state[7] = { active: true, phase: null, idle: false, initial: true, sawActive: false, startedAt: Date.now() - 120000 };

		await ctx.store.tick();

		expect(ctx.store.state[7].idle).toBe(true);
		expect(ctx.store.state[7].resolvedStatus).toBe('neutral');
		const rows = buildTransferRows(ctx.store.state, [{ id: 7, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		expect(rows.find(r => r.rpId === 7)).toBeUndefined();
	});
});

// 24.15-08 Task 1 (G-24.15-4D): tick materializes one compound entry per
// live direction (push+pull coexist), a tick-settled completado retires on
// its own while a fallido persists until the user dismisses it, and a stale
// TTL pull sibling settles with the completed push instead of painting a
// phantom «bajando sync».
describe('24.15-08 tick per-direction entries and completion retirement (G-24.15-4D)', () => {
	it('(i) push and pull active in the same tick produce two independent rows', async () => {
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=21') {
				return { ok: true, json: async () => ({ active: true, phase: 'push', source: 'sync', direction: 'push', session_id: 'sess-push-21', bytes: 30, total: 100 }) };
			}
			if (url === '/api/remote-projects/pull/status?id=21') {
				return { ok: true, json: async () => ({ active: true, phase: 'pull', source: 'sync', direction: 'pull', session_id: 'sess-pull-21', bytes: 70, total: 100 }) };
			}
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		ctx.store.state[21] = { active: true, phase: null, sawActive: false, startedAt: Date.now() - 120000 };

		await ctx.store.tick();

		const rows = buildTransferRows(ctx.store.state, [{ id: 21, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		const mine = rows.filter(r => r.rpId === 21);
		expect(mine).toHaveLength(2);
		const up = mine.find(r => r.direction === 'subiendo');
		const down = mine.find(r => r.direction === 'bajando');
		expect(up?.bytes).toBe(30);
		expect(up?.pct).toBe(30);
		expect(down?.bytes).toBe(70);
		expect(down?.pct).toBe(70);
		expect(up?.id).not.toBe(down?.id);
	});

	it('(ii) a tick-settled fallido persists until the user dismisses it', async () => {
		const failed = { action: 'sync_push_failed', path: 'Proyecto G', project_id: 22, details: 'Envío de cambios fallido: corte real.', created_at: T(10) };
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=22') return { ok: true, json: async () => ({ active: false }) };
			if (url === '/api/remote-projects/pull/status?id=22') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [failed] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		ctx.store.state[22] = { active: true, phase: 'push', sawActive: true, startedAt: 0, bytes: 5, total: 10 };

		await ctx.store.tick();

		expect(ctx.store.state[22].resolvedStatus).toBe('fallido');
		const rows = buildTransferRows(ctx.store.state, [{ id: 22, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		const row = rows.find(r => r.rpId === 22);
		expect(row?.status).toBe('fallido');
		// Only the user's dismissal removes it (INV-12: no auto-hide of failures).
		ctx.transferDismissed.add('22');
		const after = buildTransferRows(ctx.store.state, [{ id: 22, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		expect(after.find(r => r.rpId === 22)).toBeUndefined();
	});

	it('(iii) a stale TTL pull sibling settles with the completed push: no bajando phantom', async () => {
		const success = { action: 'sync_push_received', path: 'Proyecto G', project_id: 23, created_at: T(10) };
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=23') return { ok: true, json: async () => ({ active: false }) };
			if (url === '/api/remote-projects/pull/status?id=23') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [success] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		ctx.store.state[23] = { active: true, phase: 'push', sawActive: true, startedAt: Date.now() - 120000, bytes: 10, total: 10 };
		// Stale TTL pull entry: frozen bytes==total, source=sync, still marked
		// live in state from an earlier materialization — the phantom bar.
		ctx.store.state['23|sync|pull|'] = { active: true, phase: 'pull', direction: 'pull', source: 'sync', session_id: '', bytes: 40, total: 40, sawActive: true };

		await ctx.store.tick();

		expect(ctx.store.state[23].resolvedStatus).toBe('completado');
		expect(ctx.store.state['23|sync|pull|'].active).toBe(false);
		const rows = buildTransferRows(ctx.store.state, [{ id: 23, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		expect(rows.find(r => r.rpId === 23)).toBeUndefined();
	}, 20000);
});

// 24.15-05 Task 2 (G-24.15-3e frontend): direction comes from the LIVE report,
// never from historical activity inference, once a live report exists.
describe('24.15-05 live direction beats historical activity (G-24.15-3e)', () => {
	it('Test 1: live push tick paints subiendo despite cached sync_pull_failed; settle never flips phase to pull', async () => {
		let pushCalls = 0;
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=11') {
				pushCalls++;
				return pushCalls === 1
					? { ok: true, json: async () => ({ active: true, direction: 'push', bytes: 5, total: 10 }) }
					: { ok: true, json: async () => ({ active: false }) };
			}
			if (url === '/api/remote-projects/pull/status?id=11') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) {
				return { ok: true, json: async () => ({ activities: [{ action: 'sync_pull_failed', path: 'Proyecto G', project_id: 11, details: 'Descarga de cambios fallida: corte anterior.', created_at: T(1) }] }) };
			}
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		ctx.store.state[11] = { active: true, phase: null, sawActive: false, startedAt: Date.now() - 120000 };

		await ctx.store.tick();   // live push report (direction push, no phase in payload)
		let rows = buildTransferRows(ctx.store.state, [{ id: 11, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		expect(rows.find(r => r.rpId === 11)?.direction).toBe('subiendo');

		await ctx.store.tick();   // settle tick: cached pull failure is present
		expect(ctx.store.state[11].phase).not.toBe('pull');
		expect(ctx.store.state[11].phase).toBe('push');
		rows = buildTransferRows(ctx.store.state, [{ id: 11, project_name: 'Proyecto G' }], {}, ctx.transferDismissed);
		expect(rows.find(r => r.rpId === 11)?.direction).toBe('subiendo');
		expect(rows.find(r => r.rpId === 11)?.phase).toBe('push');
	});

	it('Test 2: with phase null and never a live report, legacy activity inference still runs', async () => {
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=3') return { ok: true, json: async () => ({ active: false }) };
			if (url === '/api/remote-projects/pull/status?id=3') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) {
				return { ok: true, json: async () => ({ activities: [{ action: 'sync_pull_failed', path: 'Proyecto G', project_id: 3, details: 'Descarga de cambios fallida: corte anterior.', created_at: T(1) }] }) };
			}
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		ctx.store.state[3] = { active: true, phase: null, sawActive: false, startedAt: Date.now() - 120000 };

		await ctx.store.tick();

		expect(ctx.store.state[3].phase).toBe('pull');
	});
});

// 24.15-05 Task 3 (G-24.15-3d): the custodian panel seeds hosted LOCAL project
// ids from /api/projects, merges them into the name cache (local row wins an
// exact numeric tie), and path-scoped evidence for a local id survives the
// activity filter even under remote numeric collisions.
describe('24.15-05 custodian seeds hosted local projects (G-24.15-3d)', () => {
	it('(a) seed polls /api/projects id 7, protects it from orphan cleanup, and merges cache with local winner', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state[99] = { active: false, phase: 'pull' };   // settled orphan: must be dropped
		const seedSource = sliceBetween(panelSource, 'async function seedTransferPollingFromRemoteProjects', 'function captureTransferPanelFocus');
		const seeded = new Function(
			'apiRaw',
			'transferStore',
			'renderTransferPanelState',
			'transferProjectsCache',
			`${seedSource}; return { seedTransferPollingFromRemoteProjects, getCache: () => transferProjectsCache };`,
		)(vi.fn(async (url: string) => {
			if (url === '/api/remote-projects') {
				return {
					ok: true,
					json: async () => [
						{ id: 7, project_id: 99, project_name: 'remoto-colision', server_url: 'http://x' },
						{ id: 12, project_id: 7, project_name: 'remoto-proyecto7', server_url: 'http://x' },
					],
				};
			}
			if (url === '/api/projects') return { ok: true, json: async () => [{ id: 7, name: 'media' }] };
			return { ok: false, json: async () => ({}) };
		}), ctx.store, () => {}, []);
		await seeded.seedTransferPollingFromRemoteProjects();

		expect(ctx.store.state[7]).toBeDefined();            // local id polling
		expect(ctx.store.state[12]).toBeDefined();           // remote id polling
		expect(ctx.store.state[99]).toBeUndefined();         // orphan dropped, known ids kept
		const cache = seeded.getCache();
		expect(cache.find((p: Record<string, unknown>) => String(p.id) === '7')?.name).toBe('media');   // local wins tie
		expect(cache.some((p: Record<string, unknown>) => p.project_name === 'remoto-colision')).toBe(true);  // 24.15-11 FE-B: colliding remote row KEPT beside local (both names match activity)
		expect(cache.find((p: Record<string, unknown>) => String(p.id) === '12')?.project_name).toBe('remoto-proyecto7');
	});

	it('(a2) /api/projects failure keeps remote-only seeding', async () => {
		const ctx = createTransferStoreForAttemptReset();
		const seedSource = sliceBetween(panelSource, 'async function seedTransferPollingFromRemoteProjects', 'function captureTransferPanelFocus');
		const seedTransferPollingFromRemoteProjects = new Function(
			'apiRaw',
			'transferStore',
			'renderTransferPanelState',
			`${seedSource}; return seedTransferPollingFromRemoteProjects;`,
		)(vi.fn(async (url: string) => {
			if (url === '/api/remote-projects') return { ok: true, json: async () => [{ id: 12, project_id: 7, project_name: 'remoto-proyecto7' }] };
			return { ok: false, json: async () => ({}) };   // /api/projects fails
		}), ctx.store, () => {});
		await seedTransferPollingFromRemoteProjects();

		expect(ctx.store.state[12]).toBeDefined();
		expect(ctx.store.state[7]).toBeUndefined();
	});

	it('(24.15-08 pin) remote empty + hosted local from /api/projects: knownIds seeds the hosted id and orphan reconciliation does not clear it', async () => {
		const ctx = createTransferStoreForAttemptReset();
		ctx.store.state[99] = { active: false, phase: 'pull' };   // settled orphan: must be dropped
		const seedSource = sliceBetween(panelSource, 'async function seedTransferPollingFromRemoteProjects', 'function captureTransferPanelFocus');
		const seeded = new Function(
			'apiRaw',
			'transferStore',
			'renderTransferPanelState',
			'transferProjectsCache',
			`${seedSource}; return seedTransferPollingFromRemoteProjects;`,
		)(vi.fn(async (url: string) => {
			if (url === '/api/remote-projects') return { ok: true, json: async () => [] };
			if (url === '/api/projects') return { ok: true, json: async () => [{ id: 7, name: 'media-alojada' }] };
			return { ok: false, json: async () => ({}) };
		}), ctx.store, () => {}, []);
		await seeded();

		expect(ctx.store.state[7]).toBeDefined();            // hosted id seeded for polling (knownIds containment)
		expect(ctx.store.state[99]).toBeUndefined();         // settled orphan still reconciled away
	});

	it('(b) idle local project seeded via reseed settles with no row; (c) a later live push appears as subiendo', async () => {
		let pushActive = false;
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects') return { ok: true, json: async () => [] };
			if (url === '/api/projects') return { ok: true, json: async () => [{ id: 7, name: 'media' }] };
			if (url === '/api/remote-projects/push/status?id=7') {
				return { ok: true, json: async () => (pushActive ? { active: true, phase: 'push', bytes: 4, total: 9 } : { active: false }) };
			}
			if (url === '/api/remote-projects/pull/status?id=7') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		await ctx.reseedTransferIdsFromRemoteProjects();
		expect(ctx.store.state[7]).toBeDefined();   // seeded from /api/projects

		await ctx.store.tick();   // idle settle
		expect(ctx.store.state[7].idle).toBe(true);
		expect(ctx.store.state[7].resolvedStatus).toBe('neutral');
		let rows = buildTransferRows(ctx.store.state, [{ id: 7, name: 'media' }], {}, ctx.transferDismissed);
		expect(rows.find(r => r.rpId === 7)).toBeUndefined();   // (b) no row, never fallido

		pushActive = true;
		await ctx.reseedTransferIdsFromRemoteProjects();   // idle-known probe discovers the live push
		await ctx.store.tick();   // (c) live push after idle probe
		rows = buildTransferRows(ctx.store.state, [{ id: 7, name: 'media' }], {}, ctx.transferDismissed);
		const row = rows.find(r => r.rpId === 7);
		expect(row?.direction).toBe('subiendo');
		expect(row?.status).toBe('subiendo');
	});

	it('(d-colisión) path-scoped local evidence survives remote collisions; genuine remote 12 still resolves', async () => {
		let push7Active = true;
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects') {
				return {
					ok: true,
					json: async () => [
						{ id: 7, project_id: 99, project_name: 'remoto-colision', server_url: 'http://x' },
						{ id: 12, project_id: 7, project_name: 'remoto-proyecto7', server_url: 'http://x' },
					],
				};
			}
			if (url === '/api/projects') return { ok: true, json: async () => [{ id: 7, name: 'media' }] };
			if (url === '/api/remote-projects/push/status?id=7') {
				return { ok: true, json: async () => (push7Active ? { active: true, phase: 'push', bytes: 5, total: 10 } : { active: false }) };
			}
			if (url === '/api/remote-projects/pull/status?id=7') return { ok: true, json: async () => ({ active: false }) };
			if (url === '/api/remote-projects/push/status?id=12') return { ok: true, json: async () => ({ active: false }) };
			if (url === '/api/remote-projects/pull/status?id=12') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) {
				return {
					ok: true,
					json: async () => ({
						activities: [
							{ action: 'sync_push_received', path: 'media', created_at: T(10) },
							{ action: 'sync_push_received', path: 'remoto-proyecto7', created_at: T(11) },
						],
					}),
				};
			}
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		await ctx.reseedTransferIdsFromRemoteProjects();
		// 12 was live a moment ago (sawActive, outside grace); 7's push goes live below.
		ctx.store.state[12] = { ...ctx.store.state[12], active: true, phase: 'push', sawActive: true, startedAt: Date.now() - 120000, bytes: 1, total: 2 };

		await ctx.store.tick();   // 7 live push; 12 settles from its path-scoped evidence
		push7Active = false;
		await ctx.store.tick();   // 7 settles from sync_push_received path='media'

		expect(ctx.store.state[7].resolvedStatus).toBe('completado');
		expect(ctx.store.state[12].resolvedStatus).toBe('completado');
		const collisionProjects = [
			{ id: 7, project_id: 99, project_name: 'remoto-colision' },
			{ id: 12, project_id: 7, project_name: 'remoto-proyecto7' },
			{ id: 7, name: 'media' },
		];
		// 24.15-08 (G-24.15-4D): both tick-settled completado rows retire
		// automatically; the collision name resolution above (resolvedStatus
		// completado for both ids) is what now drives the retirement. The
		// local-wins naming itself stays pinned by the seed/cache tests.
		const rows = buildTransferRows(ctx.store.state, collisionProjects, {}, ctx.transferDismissed);
		expect(rows.find(r => r.rpId === 7)).toBeUndefined();
		expect(rows.find(r => r.rpId === 12)).toBeUndefined();
	});
});

const STARTED_PULL = '2026-12-08T10:00:00Z';

// 24.15-11 (UAT debug FE-F2/FE-B/FE-D): composed real tick + real
// ensure/filter + real settleTransfer over the real store. Only apiRaw
// (HTTP boundary) and the final repaint are injected; resolveRowStatus /
// buildTransferRows are the genuine imports.
function createComposedUatCtx(
	apiRaw: (url: string) => Promise<{ ok: boolean; json: () => Promise<unknown> }>,
	projectsCache: Array<Record<string, unknown>> = [],
) {
	const resetSource = sliceBetween(panelSource, 'function resetTransferAttempt', 'function hasCachedTransferConclusion');
	const transferStoreSource = sliceBetween(panelSource, 'const transferStore = {', '// Toast subscriber');
	const querySource = extractFunction(panelSource, 'queryTransferStatus');
	const hasCachedSource = extractFunction(panelSource, 'hasCachedTransferConclusion');
	const actionsSetSource = sliceBetween(panelSource, 'const TRANSFER_ACTIVITY_ACTIONS', 'function transferActivityType');
	const activityTypeSource = extractFunction(panelSource, 'transferActivityType');
	const entryAtSource = extractFunction(panelSource, 'transferEntryAt');
	const isCurrentSource = extractFunction(panelSource, 'isCurrentAttemptFailure');
	const inferSource = extractFunction(panelSource, 'inferTransferPhaseFromActivity');
	const projectNameSource = extractFunction(panelSource, 'transferProjectName');
	const matchesSource = extractFunction(panelSource, 'activityMatchesRp');
	const filterSource = extractFunction(panelSource, 'filterTransferActivity');
	const ensureSource = extractFunction(panelSource, 'ensureTransferActivity');
	const settleSource = sliceBetween(panelSource, 'async function settleTransfer(', 'export async function seedTransferPollingFromRemoteProjects');
	const transferActionResults: Record<string, unknown> = {};
	const transferActivityCache: Record<string, unknown[]> = {};
	const transferActivityLoaded = new Set<string>();
	const transferDismissed = new Set<string>();
	const transferCleared = new Set<string>();
	const persistTransferCleared = vi.fn(() => {});
	const renderTransferPanelState = vi.fn(() => {});
	const reseedStub = vi.fn(async () => {});
	const factory = new Function(
		'apiRaw',
		'setInterval',
		'clearInterval',
		'transferActionResults',
		'transferActivityCache',
		'transferActivityLoaded',
		'renderTransferPanelState',
		'resolveRowStatus',
		'transferFailureCause',
		'transferDismissed',
		'transferCleared',
		'persistTransferCleared',
		'transferProjectsCache',
		'reseedTransferIdsFromRemoteProjects',
		`${querySource}\n${resetSource}\n${hasCachedSource}\n${transferStoreSource}\n${actionsSetSource}\n${activityTypeSource}\n${entryAtSource}\n${isCurrentSource}\n${inferSource}\n${projectNameSource}\n${matchesSource}\n${filterSource}\n${ensureSource}\n${settleSource}\nreturn { transferStore, settleTransfer };`,
	);
	const composed = factory(
		apiRaw,
		vi.fn(() => 12345),
		() => {},
		transferActionResults,
		transferActivityCache,
		transferActivityLoaded,
		renderTransferPanelState,
		resolveRowStatus,
		transferFailureCause,
		transferDismissed,
		transferCleared,
		persistTransferCleared,
		projectsCache,
		reseedStub,
	) as {
		transferStore: ReturnType<typeof createTransferStoreForAttemptReset>['store'];
		settleTransfer: (id: number, phase: string, result: Record<string, unknown>) => Promise<void>;
	};
	return {
		store: composed.transferStore,
		settleTransfer: composed.settleTransfer,
		renderTransferPanelState,
		transferDismissed,
		transferCleared,
		transferActionResults,
		transferActivityCache,
		transferActivityLoaded,
		projectsCache,
	};
}

describe('24.15-11 FE-F2: *_started must not defeat the pre-report grace (S1)', () => {
	it('first inactive tick with only sync_push_started keeps polling; next live tick paints subiendo', async () => {
		let pushActive = false;
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=1') {
				return { ok: true, json: async () => (pushActive ? { active: true, direction: 'push', phase: 'push', source: 'remote_projects', bytes: 8388608, total: 68158217 } : { active: false }) };
			}
			if (url === '/api/remote-projects/pull/status?id=1') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) {
				return { ok: true, json: async () => ({ activities: [{ action: 'sync_push_started', path: 'Proyeyeye', details: 'Envío de cambios iniciado (Proyeyeye)', created_at: new Date().toISOString() }] }) };
			}
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedUatCtx(apiRaw, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }]);
		ctx.store.startPolling(1, 'push');

		await ctx.store.tick();   // backend still hashing manifest: no live report yet
		expect(ctx.store.state[1]?.active).toBe(true);   // grace: keep polling, do not settle blind

		pushActive = true;
		await ctx.store.tick();   // first real emitter report arrives
		const rows = buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }], {}, ctx.transferDismissed);
		const row = rows.find(r => r.rpId === 1);
		expect(row?.status).toBe('subiendo');
		expect(row?.bytes).toBe(8388608);
	});
});

// 24.15-11 FE-B/FE-D (debug): local project 1 (name "LocalOne") and remote
// row id=1/project_id=1 ("Proyeyeye") collide numerically. Backend success
// evidence carries ONLY the remote name as path, so a single-name filter
// (local-first) drops it: the tick then settles neutral at partial pct
// instead of completado. Both names must match (fix 4).
describe('24.15-11 FE-B/FE-D: colliding local/remote names both match activity', () => {
	const dualCache = [
		{ id: 1, name: 'LocalOne' },
		{ id: 1, project_id: 1, project_name: 'Proyeyeye' },
	];

	it('FE-B push: remote-named success evidence settles completado despite local name collision', async () => {
		let pushActive = true;
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=1') {
				return { ok: true, json: async () => (pushActive ? { active: true, direction: 'push', phase: 'push', source: 'remote_projects', bytes: 500, total: 1000 } : { active: false }) };
			}
			if (url === '/api/remote-projects/pull/status?id=1') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) {
				return { ok: true, json: async () => ({ activities: [{ action: 'sync_push_received', path: 'Proyeyeye', created_at: new Date().toISOString() }] }) };
			}
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedUatCtx(apiRaw, dualCache);
		ctx.store.startPolling(1, 'push');
		await ctx.store.tick();   // live push materializes
		expect(ctx.store.state[1]?.sawActive).toBe(true);

		pushActive = false;
		await ctx.store.tick();   // settles with remote-named success evidence
		expect(ctx.store.state[1]?.resolvedStatus).toBe('completado');
	});

	it('FE-D pull mirror: remote-named success evidence settles completado despite local name collision', async () => {
		let pullActive = true;
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/pull/status?id=1') {
				return { ok: true, json: async () => (pullActive ? { active: true, direction: 'pull', phase: 'pull', source: 'remote_projects', bytes: 700, total: 1000 } : { active: false }) };
			}
			if (url === '/api/remote-projects/push/status?id=1') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) {
				return { ok: true, json: async () => ({ activities: [{ action: 'sync_pull_received', path: 'Proyeyeye', created_at: new Date().toISOString() }] }) };
			}
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedUatCtx(apiRaw, dualCache);
		ctx.store.startPolling(1, 'pull');
		await ctx.store.tick();
		expect(ctx.store.state[1]?.sawActive).toBe(true);

		pullActive = false;
		await ctx.store.tick();
		expect(ctx.store.state[1]?.resolvedStatus).toBe('completado');
	});

	it('fix5: settleTransfer propagates the conclusion to compound sibling rows', async () => {
		const apiRaw = vi.fn(async (url: string) => {
			if (url.startsWith('/api/activity')) {
				return { ok: true, json: async () => ({ activities: [{ action: 'sync_push_received', path: 'Proyeyeye', created_at: new Date().toISOString() }] }) };
			}
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedUatCtx(apiRaw, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }]);
		ctx.store.state[1] = { active: true, phase: 'push', sawActive: true, startedAt: Date.now() - 5000, bytes: 400, total: 1000 };
		ctx.store.state['1|sync|push|'] = { active: true, phase: 'push', direction: 'push', source: 'sync', sawActive: true, startedAt: Date.now() - 5000, bytes: 400, total: 1000 };

		await ctx.settleTransfer(1, 'push', { ok: true });

		const sibling = ctx.store.state['1|sync|push|'] as Record<string, unknown> | undefined;
		expect(sibling?.active).toBe(false);
		expect(sibling?.idle).toBe(true);
		expect(sibling?.resolvedStatus).toBe('completado');
	});

});

// 24.15-11 S3 (servidofeo shape): custodian DB has NO projects row, the
// operator UI seeds purely from /api/remote-projects row id=1
// "proyeserverrr". The seed must arm polling for id 1, and the reseed
// probe must discover a later live pull report and paint it.
describe('24.15-11 S3: servidofeo custodian seed+reseed chain', () => {
	it('seed with empty /api/projects keeps numeric id=1 polling armed', async () => {
		const ctx = createTransferStoreForAttemptReset();
		const seedSource = sliceBetween(panelSource, 'async function seedTransferPollingFromRemoteProjects', 'function captureTransferPanelFocus');
		const seeded = new Function(
			'apiRaw',
			'transferStore',
			'renderTransferPanelState',
			'transferProjectsCache',
			`${seedSource}; return seedTransferPollingFromRemoteProjects;`,
		)(vi.fn(async (url: string) => {
			if (url === '/api/remote-projects') return { ok: true, json: async () => [{ id: 1, project_id: 1, project_name: 'proyeserverrr', server_url: 'http://192.168.1.40:9595' }] };
			if (url === '/api/projects') return { ok: true, json: async () => [] };
			return { ok: false, json: async () => ({}) };
		}), ctx.store, () => {}, []);
		await seeded();

		expect(ctx.store.state[1]).toBeDefined();
		expect(ctx.store.state[1]?.active).toBe(true);   // startPolling armed
	});

	it('reseed probe discovers a live pull report for the seeded custodian id and paints bajando', async () => {
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects') return { ok: true, json: async () => [{ id: 1, project_id: 1, project_name: 'proyeserverrr' }] };
			if (url === '/api/projects') return { ok: true, json: async () => [] };
			if (url === '/api/remote-projects/pull/status?id=1') {
				return { ok: true, json: async () => ({ active: true, direction: 'pull', phase: 'pull', source: 'sync', bytes: 250, total: 1000, project_name: 'proyeserverrr' }) };
			}
			if (url === '/api/remote-projects/push/status?id=1') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedTickAndReseed(apiRaw);
		// Boot-seeded idle entry (first tick settled it inactive).
		ctx.store.state[1] = { active: false, phase: null, sawActive: false, startedAt: Date.now() - 120000 };

		await ctx.reseedTransferIdsFromRemoteProjects();
		await ctx.store.tick();

		const rows = buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'proyeserverrr' }], {}, ctx.transferDismissed);
		const row = rows.find(r => r.rpId === 1);
		expect(row?.status).toBe('bajando');
		expect(row?.bytes).toBe(250);
	});
});

// ---------------------------------------------------------------------------
// S4 (uat-direction-serveronce.md, HEAD 13999c1): emitter upload row painted
// "↓ bajando" instead of "↑ subiendo". Two cooperating panel defects:
// (1) renderTransferPanelRows reconciled DOM by rpId only, so the two live
//     per-direction compound rows collapsed into one <li> (last write wins);
// (2) startPolling retained a previous attempt's direction when a push
//     started, so the pre-first-report row inherited "bajando".
// Composed here from the REAL transferStore.tick (createComposedUatCtx), the
// REAL imported buildTransferRows, and the REAL renderTransferPanelRows /
// renderTransferPanelRow / updateTransferPanelRow extracted verbatim from
// transfer-panel-actions.js. Only leaf display deps (formatBytes) and the
// abort registry are stubbed; STATUS_LABELS + sourceDisplayLabel are the
// real imports.
// ---------------------------------------------------------------------------

function createRealRenderTransferPanelRows() {
	const names = [
		'makePanelSpan',
		'panelStatusLabel',
		'panelDirectionLabel',
		'panelDirectionText',
		'formatTransferBytes',
		'renderTransferPanelRow',
		'updateTransferPanelRow',
		'retryReasonForStatus',
		'renderTransferPanelRows',
	];
	const src = names.map(name => extractFunction(panelSource, name)).join('\n');
	const factory = new Function(
		'document',
		'STATUS_LABELS',
		'NEUTRAL_SPEED',
		'formatBytes',
		'sourceDisplayLabel',
		'transferAborts',
		`${src}\nreturn renderTransferPanelRows;`,
	);
	return factory(
		document,
		STATUS_LABELS,
		NEUTRAL_SPEED,
		(value: number) => `${value} B`,
		sourceDisplayLabel,
		new Map(),
	) as (list: HTMLElement, rows: ReturnType<typeof buildTransferRows>) => void;
}

describe('S4: two live directions coexist in the panel (no DOM collapse)', () => {
	it('push+pull active: render twice keeps two rows, push labeled subiendo with its own bytes', async () => {
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=1') {
				return { ok: true, json: async () => ({ active: true, direction: 'push', phase: 'push', source: 'remote_projects', bytes: 8388608, total: 68158217, id: '1', staged: false, parked: false, real_ack: false }) };
			}
			if (url === '/api/remote-projects/pull/status?id=1') {
				return { ok: true, json: async () => ({ active: true, direction: 'pull', phase: 'pull', source: 'remote_projects', bytes: 5000, total: 5000, id: '1', staged: false, parked: false, real_ack: false }) };
			}
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedUatCtx(apiRaw, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }]);
		const renderTransferPanelRows = createRealRenderTransferPanelRows();
		document.body.innerHTML = '<ul id="transfer-panel-list"></ul>';
		const list = document.getElementById('transfer-panel-list') as HTMLElement;

		ctx.store.startPolling(1, 'push');
		await ctx.store.tick();
		const rows1 = buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }], {}, ctx.transferDismissed);
		expect(rows1).toHaveLength(2);
		renderTransferPanelRows(list, rows1);
		const firstChildren = Array.from(list.children) as HTMLElement[];

		await ctx.store.tick();   // second publish: retained-node reconciliation path
		const rows2 = buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }], {}, ctx.transferDismissed);
		renderTransferPanelRows(list, rows2);

		expect(list.children.length).toBe(2);
		// Retained nodes are updated in place, never rebuilt per publish.
		expect(Array.from(list.children)).toEqual(firstChildren);
		const texts = firstChildren.map(li => li.textContent || '');
		const pushText = texts.find(t => t.includes('subiendo'));
		const pullText = texts.find(t => t.includes('bajando'));
		expect(pushText).toBeDefined();
		expect(pullText).toBeDefined();
		expect(pushText).toContain('↑ subiendo');
		expect(pushText).toContain('8388608 B / 68158217 B');
		expect(pullText).toContain('↓ bajando');
		expect(pullText).toContain('5000 B / 5000 B');
	});

	it('neighbor: push-only renders exactly one row across repeated renders', async () => {
		const apiRaw = vi.fn(async (url: string) => {
			if (url === '/api/remote-projects/push/status?id=1') {
				return { ok: true, json: async () => ({ active: true, direction: 'push', phase: 'push', source: 'remote_projects', bytes: 100, total: 200, id: '1' }) };
			}
			if (url === '/api/remote-projects/pull/status?id=1') return { ok: true, json: async () => ({ active: false }) };
			if (url.startsWith('/api/activity')) return { ok: true, json: async () => ({ activities: [] }) };
			return { ok: false, json: async () => ({}) };
		});
		const ctx = createComposedUatCtx(apiRaw, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }]);
		const renderTransferPanelRows = createRealRenderTransferPanelRows();
		document.body.innerHTML = '<ul id="transfer-panel-list"></ul>';
		const list = document.getElementById('transfer-panel-list') as HTMLElement;

		ctx.store.startPolling(1, 'push');
		await ctx.store.tick();
		renderTransferPanelRows(list, buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }], {}, ctx.transferDismissed));
		await ctx.store.tick();
		renderTransferPanelRows(list, buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }], {}, ctx.transferDismissed));

		expect(list.children.length).toBe(1);
		expect(list.children[0].textContent).toContain('↑ subiendo');
	});
});

describe('S4: startPolling push after a pull attempt never paints bajando pre-report', () => {
	it('new attempt: seeded pull entry + startPolling(push) → subiendo at zero bytes before any tick', async () => {
		const apiRaw = vi.fn(async () => ({ ok: false, json: async () => ({}) }));
		const ctx = createComposedUatCtx(apiRaw, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }]);
		ctx.store.state[1] = { active: false, idle: true, phase: 'pull', direction: 'pull', source: 'remote_projects', bytes: 1000, total: 1000, sawActive: true, startedAt: Date.now() - 60000 };

		ctx.store.startPolling(1, 'push');   // the showTransferToast path: no direction param

		const rows = buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }], {}, ctx.transferDismissed);
		const row = rows.find(r => r.rpId === 1);
		expect(row?.direction).toBe('subiendo');
		expect(row?.phase).toBe('push');
		expect(row?.bytes).toBe(0);
		expect(row?.total).toBe(0);
	});

	it('already-active switch: startPolling(push) over an active pull entry resets direction and bytes', async () => {
		const apiRaw = vi.fn(async () => ({ ok: false, json: async () => ({}) }));
		const ctx = createComposedUatCtx(apiRaw, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }]);
		ctx.store.state[1] = { active: true, phase: 'pull', direction: 'pull', source: 'remote_projects', bytes: 1000, total: 1000, sawActive: true, startedAt: Date.now() - 60000 };

		ctx.store.startPolling(1, 'push');

		const rows = buildTransferRows(ctx.store.state, [{ id: 1, project_id: 1, project_name: 'Proyeyeye' }], {}, ctx.transferDismissed);
		const row = rows.find(r => r.rpId === 1);
		expect(row?.direction).toBe('subiendo');
		expect(row?.phase).toBe('push');
		expect(row?.bytes).toBe(0);
	});
});
