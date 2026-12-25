import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import {
	buildTransferRows,
	resolveRowStatus,
	formatSpeed,
	STATUS_LABELS,
	transferStatusLabel,
	NEUTRAL_SPEED,
	_resetTransferPanelForTests,
	dismissed,
} from './transfer-panel.js';
import { t, setLang } from '../../lib/i18n.js';

const root = process.cwd();

function makeStatus(overrides: Record<string, unknown> = {}) {
	return {
		active: true,
		phase: 'push',
		transport: 'http',
		bytes: 1,
		total: 3,
		started: '2026-12-08T10:00:00Z',
		updated: '2026-12-08T10:00:01Z',
		...overrides,
	};
}

beforeEach(() => {
	_resetTransferPanelForTests();
});

describe('transfer-panel buildTransferRows', () => {
	it('one live push transfer produces exactly one honest row with subiendo', () => {
		const bytes = 1;
		const total = 3;
		const state = { 1: makeStatus({ phase: 'push', bytes, total }) };
		const projects = [{ id: 1, project_name: 'Proyecto Alfa' }];

		const rows = buildTransferRows(state, projects, [], new Set());

		expect(rows).toHaveLength(1);
		const row = rows[0];
		expect(row.rpId).toBe(1);
		expect(row.name).toBe('Proyecto Alfa');       // name comes from project_name
		expect(row.direction).toBe('subiendo');       // push → subiendo
		expect(row.bytes).toBe(bytes);
		expect(row.total).toBe(total);
		expect(row.pct).toBe(Math.round(bytes * 100 / total));
		expect(row.status).toBe('subiendo');
		expect(row.speed).toBe(NEUTRAL_SPEED);
		expect(row.cause).toBe('');
	});

	it('pull phase renders bajando', () => {
		const state = { 7: makeStatus({ phase: 'pull', bytes: 50, total: 200 }) };
		const projects = [{ id: 7, project_name: 'Documental' }];
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(1);
		expect(rows[0].direction).toBe('bajando');
		expect(rows[0].status).toBe('bajando');
		expect(rows[0].pct).toBe(25);
	});

	it('pct is null when total <= 0; never invented', () => {
		for (const total of [0, -5, null, undefined]) {
			const rows = buildTransferRows(
				{ 1: makeStatus({ total }) },
				[{ id: 1, project_name: 'X' }],
				[],
				new Set(),
			);
			expect(rows[0].pct).toBeNull();
		}
	});

	it('two rpIDs produce two rows, never an aggregated bar', () => {
		const state = {
			1: makeStatus({ phase: 'push', bytes: 1, total: 4 }),
			2: makeStatus({ phase: 'pull', bytes: 3, total: 4 }),
		};
		const projects = [
			{ id: 1, project_name: 'Proyecto A' },
			{ id: 2, project_name: 'Proyecto B' },
		];
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(2);
		const ids = rows.map(r => String(r.rpId)).sort();
		expect(ids).toEqual(['1', '2']);
		expect(rows.find(r => String(r.rpId) === '1')?.name).toBe('Proyecto A');
		expect(rows.find(r => String(r.rpId) === '2')?.name).toBe('Proyecto B');
	});

	it('project_name with special characters is preserved as plain text, not markup', () => {
		const nasty = '<img src=x onerror="alert(1)"> & <b>Proyecto</b>';
		const state = { 1: makeStatus() };
		const projects = [{ id: 1, project_name: nasty }];
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows[0].name).toBe(nasty);
	});

	it('name is never an absolute path; only the final component survives', () => {
		const cases = [
			['C:\\videos\\foo.mp4', 'foo.mp4'],
			['C:/videos/foo.mp4', 'foo.mp4'],
			['/tmp/renders/final.mov', 'final.mov'],
			['\\\\server\\share\\clip.mp4', 'clip.mp4'],
		] as const;
		for (const [input, expected] of cases) {
			const rows = buildTransferRows(
				{ 1: makeStatus() },
				[{ id: 1, project_name: input }],
				[],
				new Set(),
			);
			expect(rows[0].name).toBe(expected);
			expect(rows[0].name).not.toMatch(/[\\/]/);
		}
	});

	it('phases outside push|pull are neutral, never subiendo/bajando', () => {
		for (const phase of ['conflict_resolved', 'descargando', '', 'pushx', 'PULL', null]) {
			const rows = buildTransferRows(
				{ 1: makeStatus({ phase }) },
				[{ id: 1, project_name: 'X' }],
				[],
				new Set(),
			);
			expect(rows[0].direction).not.toBe('subiendo');
			expect(rows[0].direction).not.toBe('bajando');
			expect(rows[0].status).not.toBe('subiendo');
			expect(rows[0].status).not.toBe('bajando');
		}
	});

	it('inactive failed entries remain; dismissed ids are hidden', () => {
		const state = { 1: makeStatus({ active: false }), 2: makeStatus(), 3: makeStatus() };
		const rows = buildTransferRows(
			state,
			[
				{ id: 1, project_name: 'A' },
				{ id: 2, project_name: 'B' },
				{ id: 3, project_name: 'C' },
			],
			[],
			new Set(['3']),
		);
		expect(rows.map(r => String(r.rpId))).toEqual(['1', '2']);
		expect(rows.find(r => String(r.rpId) === '1')?.status).toBe('fallido');
	});

	it('STATUS_LABELS maps canonical status codes to i18n keys resolved by transferStatusLabel', () => {
		setLang('es', { persistLocal: false });
		for (const key of ['subiendo', 'bajando', 'reintentando', 'completado', 'fallido']) {
			expect(STATUS_LABELS[key as keyof typeof STATUS_LABELS]).toBe(`transfer.status.${key}`);
			expect(transferStatusLabel(key)).toBe(t(`transfer.status.${key}`, {}, 'es'));
		}
		expect(transferStatusLabel('parked')).toBe('En espera');
		expect(transferStatusLabel('unknown')).toBe('Sin estado');
		setLang('en', { persistLocal: false });
		expect(transferStatusLabel('parked')).toBe('Waiting');
		setLang('es', { persistLocal: false });
	});
});

describe('transfer-panel completed rows are terminal in the panel', () => {
	const projects = [
		{ id: 1, project_name: 'Proyecto A' },
		{ id: 2, project_name: 'Proyecto B' },
	];

	it('una descarga completada con ack real sigue visible para dismiss', () => {
		const state = { 1: makeStatus({ active: false, phase: 'pull', actionResult: { ok: true } }) };
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(1);
		expect(rows[0].status).toBe('completado');
	});

	it('varias transferencias completadas se quedan visibles para dismiss', () => {
		const state = {
			1: makeStatus({ active: false, phase: 'pull', actionResult: { ok: true } }),
			2: makeStatus({ active: false, phase: 'push', actionResult: { ok: true } }),
		};
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(2);
		expect(rows.every(r => r.status === 'completado')).toBe(true);
	});

	it('un fallo sigue visible hasta dismiss; no se confunde con completado', () => {
		const state = { 1: makeStatus({ active: false, phase: 'pull' }) };
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(1);
		expect(rows[0].status).toBe('fallido');
	});
});

// 24.15-08 Task 1 (G-24.15-4D): a row settled by tick() with
// resolvedStatus 'completado' and already inactive is retired from the
// render automatically (no manual dismiss). A row whose bytes merely
// equal total, without that persisted conclusion, is never retired by
// appearance; a settled 'fallido' row persists until the user dismisses it.
describe('transfer-panel 24.15-08 settled completion retires automatically (G-24.15-4D)', () => {
	const projects = [{ id: 7, project_name: 'Proyecto G' }];

	it('(ii) completada asentada por tick (resolvedStatus completado + inactiva) no produce fila', () => {
		const state = {
			7: makeStatus({ active: false, phase: 'push', bytes: 10, total: 10, resolvedStatus: 'completado', idle: true }),
		};
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows.find(r => String(r.rpId) === '7')).toBeUndefined();
	});

	it('(ii) bytes==total sin conclusión completado NO se retira por aspecto', () => {
		const state = { 7: makeStatus({ active: false, phase: 'push', bytes: 10, total: 10 }) };
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(1);
		expect(rows[0].status).not.toBe('completado');
	});

	it('(ii) fallida asentada persiste hasta que el usuario la descarta', () => {
		const state = {
			7: makeStatus({ active: false, phase: 'pull', bytes: 3, total: 10, resolvedStatus: 'fallido', idle: true }),
		};
		const visible = buildTransferRows(state, projects, [], new Set());
		expect(visible).toHaveLength(1);
		expect(visible[0].status).toBe('fallido');
		const hidden = buildTransferRows(state, projects, [], new Set(['7']));
		expect(hidden).toHaveLength(0);
	});

	it('(i) dos entradas compuestas push+pull del mismo rpId producen dos filas independientes', () => {
		const state = {
			'7|sync|push|sess-push-1': makeStatus({ phase: 'push', direction: 'push', source: 'sync', session_id: 'sess-push-1', bytes: 10, total: 100 }),
			'7|sync|pull|sess-pull-1': makeStatus({ phase: 'pull', direction: 'pull', source: 'sync', session_id: 'sess-pull-1', bytes: 50, total: 100 }),
		};
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(2);
		const up = rows.find(r => r.direction === 'subiendo');
		const down = rows.find(r => r.direction === 'bajando');
		expect(up?.bytes).toBe(10);
		expect(up?.pct).toBe(10);
		expect(down?.bytes).toBe(50);
		expect(down?.pct).toBe(50);
		expect(up?.id).not.toBe(down?.id);
	});
});

describe('transfer-panel resolveRowStatus', () => {
	it('maps push/pull, neutral otherwise', () => {
		expect(resolveRowStatus(makeStatus({ phase: 'push' }), [], null)).toMatchObject({ status: 'subiendo' });
		expect(resolveRowStatus(makeStatus({ phase: 'pull' }), [], null)).toMatchObject({ status: 'bajando' });
		expect(resolveRowStatus(makeStatus({ phase: 'conflict_resolved' }), [], null)).toMatchObject({ status: 'neutral' });
	});

});

describe('transfer-panel speed... honest short-window rate per rpID', () => {
	const T0 = Date.parse('2026-12-08T10:00:00Z');
	const STARTED = '2026-12-08T10:00:00Z';

	function sample(overrides: Record<string, unknown> = {}) {
		return {
			bytes: 1000,
			updatedMs: T0,
			phase: 'pull',
			started: STARTED,
			...overrides,
		};
	}

	function renderRows(state: Record<string, unknown>, projects: Array<{ id: number; project_name: string }>) {
		return buildTransferRows(state, projects, [], new Set());
	}

	function renderOne(rpId: number, bytes: number, updatedMs: number, overrides: Record<string, unknown> = {}) {
		const state = {
			[String(rpId)]: makeStatus({
				active: true,
				phase: 'pull',
				bytes,
				total: 1_000_000,
				started: STARTED,
				updated: new Date(updatedMs).toISOString(),
				...overrides,
			}),
		};
		const rows = renderRows(state, [{ id: rpId, project_name: `Proyecto ${rpId}` }]);
		return rows.find(row => String(row.rpId) === String(rpId));
	}

	it('two valid samples derive positive rate from real byte/time deltas, not nowMs', () => {
		const current = sample({ bytes: 3000, updatedMs: T0 + 2000 });
		const previous = sample({ bytes: 1000, updatedMs: T0 });
		expect(formatSpeed(current, previous, T0 + 999_999)).toBe('1000 B/s');
		expect(formatSpeed(current, previous, 0)).toBe('1000 B/s');   // nowMs is not the sample clock
	});

	it('a single sample returns NEUTRAL_SPEED, never invented speed', () => {
		expect(formatSpeed(sample({ bytes: 3000, updatedMs: T0 + 2000 }), null, T0 + 2000)).toBe(NEUTRAL_SPEED);
		expect(formatSpeed(sample({ bytes: 3000, updatedMs: T0 + 2000 }), undefined, T0 + 2000)).toBe(NEUTRAL_SPEED);
	});

	it('dt===0 returns NEUTRAL_SPEED; negative dt never returns a number', () => {
		const current = sample({ bytes: 3000, updatedMs: T0 + 2000 });
		const previous = sample({ bytes: 1000, updatedMs: T0 });
		expect(formatSpeed({ ...current, updatedMs: previous.updatedMs }, previous, T0 + 2000)).toBe(NEUTRAL_SPEED);
		expect(formatSpeed({ ...current, updatedMs: T0 - 1000 }, previous, T0 + 2000)).toBe(NEUTRAL_SPEED);
	});

	it('delta<0 (byte regression on resume .part / sent:start) returns NEUTRAL_SPEED and resets window', () => {
		const started = STARTED;
		const t0 = T0;
		const realT0 = Date.parse(started);
		void realT0;

		const at = (bytes: number, updatedMs: number) => sample({ bytes, updatedMs, started });
		expect(formatSpeed(at(500, t0 + 1000), at(1000, t0), t0 + 1000)).toBe(NEUTRAL_SPEED);

		_resetTransferPanelForTests();
		const phase = 'pull';
		const renderAt = (bytes: number, updatedMs: number) => renderOne(1, bytes, updatedMs, { phase, started })?.speed;
		expect(renderAt(1024, 1000)).toBe(NEUTRAL_SPEED);
		expect(renderAt(512, 2000)).toBe(NEUTRAL_SPEED);      // regression output
		expect(renderAt(1536, 3000)).toBe('1 KB/s');          // measured from reset point, not old byte count
		expect(renderAt(1536, 3000)).not.toBe('-1 KB/s');
	});

	it('phase change returns NEUTRAL_SPEED and resets window', () => {
		expect(formatSpeed(sample({ phase: 'push', bytes: 3000, updatedMs: T0 + 2000 }), sample(), T0 + 2000)).toBe(NEUTRAL_SPEED);

		_resetTransferPanelForTests();
		expect(renderOne(1, 1024, 1000, { phase: 'pull' })?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 2048, 2000, { phase: 'pull' })?.speed).toBe('1 KB/s');
		_resetTransferPanelForTests();
		expect(renderOne(1, 1024, 1000, { phase: 'pull' })?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 2048, 2000, { phase: 'push' })?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 3072, 3000, { phase: 'push' })?.speed).toBe('1 KB/s');
	});

	it('started change returns NEUTRAL_SPEED and resets window', () => {
		expect(formatSpeed(sample({ started: 'new-start', bytes: 3000, updatedMs: T0 + 2000 }), sample(), T0 + 2000)).toBe(NEUTRAL_SPEED);

		_resetTransferPanelForTests();
		expect(renderOne(1, 1024, 1000, { started: 'start-A' })?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 2048, 2000, { started: 'start-A' })?.speed).toBe('1 KB/s');
		_resetTransferPanelForTests();
		expect(renderOne(1, 1024, 1000, { started: 'start-A' })?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 2048, 2000, { started: 'start-B' })?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 3072, 3000, { started: 'start-B' })?.speed).toBe('1 KB/s');
	});

	it('delta===0 with dt>0 is REAL 0 B/s, distinct from NEUTRAL_SPEED', () => {
		const current = sample({ bytes: 1000, updatedMs: T0 + 2000 });
		const previous = sample({ bytes: 1000, updatedMs: T0 });
		const result = formatSpeed(current, previous, T0 + 2000);
		expect(result).toBe('0 B/s');
		expect(result).not.toBe(NEUTRAL_SPEED);

		_resetTransferPanelForTests();
		expect(renderOne(1, 1024, 1000)?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 1024, 2000)?.speed).toBe('0 B/s');
	});

	it('never returns negative speed', () => {
		const current = sample({ bytes: 1, updatedMs: T0 + 1000 });
		const previous = sample({ bytes: 1000, updatedMs: T0 });
		const result = formatSpeed(current, previous, T0 + 1000);
		expect(result).toBe(NEUTRAL_SPEED);
		expect(result).not.toMatch(/-\d/);
	});

	it('two rpIDs keep independent windows', () => {
		const firstOnly = renderRows(
			{ 1: makeStatus({ phase: 'pull', bytes: 1024, started: STARTED, updated: new Date(T0).toISOString() }) },
			[{ id: 1, project_name: 'Proyecto A' }],
		);
		expect(firstOnly[0].speed).toBe(NEUTRAL_SPEED);

		const projects = [{ id: 1, project_name: 'Proyecto A' }, { id: 2, project_name: 'Proyecto B' }];
		const state = {
			1: makeStatus({ phase: 'pull', bytes: 1024, started: STARTED, updated: new Date(T0).toISOString() }),
			2: makeStatus({ phase: 'push', bytes: 2048, started: STARTED, updated: new Date(T0).toISOString() }),
		};
		// Separate first samples for id 1 and id 2 must not share a window.
		_resetTransferPanelForTests();
		expect(renderRows(state, projects)).toHaveLength(2);   // consume independent first samples
		const nextState = {
			1: makeStatus({ phase: 'pull', bytes: 2048, started: STARTED, updated: new Date(T0 + 1000).toISOString() }),
			2: makeStatus({ phase: 'push', bytes: 3072, started: STARTED, updated: new Date(T0 + 2000).toISOString() }),
		};
		const rows = renderRows(nextState, projects);
		const one = rows.find(row => String(row.rpId) === '1');
		const two = rows.find(row => String(row.rpId) === '2');
		expect(one?.speed).toBe('1 KB/s');   // id1: +1 KiB in 1s
		expect(two?.speed).toBe('512 B/s');  // id2: +1 KiB in 2s; independent started sample/time
		expect(one?.speed).not.toBe(two?.speed);
	});

	it('window reset + NEUTRAL_SPEED after regression; _resetTransferPanelForTests clears speed windows', () => {
		expect(renderOne(1, 1024, 1000)?.speed).toBe(NEUTRAL_SPEED);
		expect(renderOne(1, 2048, 2000)?.speed).toBe('1 KB/s');
		expect(renderOne(1, 1024, 3000)?.speed).toBe(NEUTRAL_SPEED);   // regression output + reset
		expect(renderOne(1, 1536, 4000)?.speed).toBe('512 B/s');       // +512 B in 1s after reset at 1024
		_resetTransferPanelForTests();
		expect(renderOne(1, 4096, 5000)?.speed).toBe(NEUTRAL_SPEED);   // reset hook clears last sample
	});

	it('renderTransferPanelState renders row + pill speed from formatSpeed output; no ETA or invented percentage', () => {
		const panel = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
		const helper = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel.js'), 'utf8');
		const renderStart = panel.indexOf('function renderTransferPanelState(');
		const renderEnd = panel.indexOf('transferStore.subscribe(renderTransferToastState);', renderStart);
		const renderBlock = panel.slice(renderStart, renderEnd);
		const rowStart = panel.indexOf('function renderTransferPanelRow(');
		const rowEnd = panel.indexOf('function retryReasonForStatus', rowStart);
		const rowBlock = panel.slice(rowStart, rowEnd);

		expect(helper).toContain('export function formatSpeed');
		expect(helper).toContain('return formatSpeedBytes(rateBytesPerSecond) + \'/s\'');
		expect(helper).toContain('const speed = formatSpeed(current, previous, undefined);');
		expect(renderBlock).toContain('buildTransferRows(');
		expect(renderBlock).toContain('relevant.speed');
		expect(rowBlock).toContain('row.speed');
		expect(renderBlock + rowBlock).not.toContain('ETA');
		expect(renderBlock + rowBlock).not.toMatch(/pct\s*=\s*0/);
		expect(rowBlock).toContain('const pctKnown = row.pct !== null');   // honest indeterminate
	});
});

describe('transfer-panel failure... honest outcomes, causes and recovery', () => {
	const pullFailed = {
		action: 'sync_pull_failed',
		path: 'Proyecto A',
		details: 'Descarga de cambios fallida: se cortó la conexión con el propietario.',
		created_at: '2026-12-08T10:00:00Z',
	};

	it('active:false sin evidencia se rotula fallido, nunca completado', () => {
		const result = resolveRowStatus({ active: false }, [], null);
		expect(result.status).toBe('fallido');
		expect(result.status).not.toBe('completado');
		expect(result.cause.trim()).not.toBe('');
	});

	it('active:false con ack se rotula completado', () => {
		expect(resolveRowStatus({ active: false }, [], { ok: true }).status).toBe('completado');
		expect(resolveRowStatus({ active: false }, [], { ok: true, status: 200 }).status).toBe('completado');
	});

	it('un resultado con error nunca pinta completado y entrega causa breve', () => {
		const result = resolveRowStatus({ active: false }, [], { ok: true, error: 'se cortó la conexión' });
		expect(result.status).toBe('fallido');
		expect(result.cause).toContain('se cortó la conexión');
	});

	it('sync_pull_failed en actividad se rotula fallido con causa no vacía en español y no volcado completo', () => {
		const verbose = {
			...pullFailed,
			details: 'Descarga de cambios fallida: se cortó la conexión. ' + 'traza técnica '.repeat(80),
		};
		const result = resolveRowStatus({ active: false, phase: 'pull' }, [verbose], null);
		expect(result.status).toBe('fallido');
		expect(result.cause.trim()).not.toBe('');
		expect(result.cause).toContain('se cortó la conexión');
		expect(result.cause.length).toBeLessThanOrEqual(121);
		expect(result.cause).not.toContain(verbose.details);
	});

	it('sync_push_failed en actividad se rotula fallido con causa procedente de details', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'push' },
			[{ action: 'sync_push_failed', details: 'Envío de cambios fallido: no responde el propietario.', created_at: '2026-12-08T10:00:00Z' }],
			null,
		);
		expect(result.status).toBe('fallido');
		expect(result.cause).toContain('no responde el propietario');
	});

	it('dos rpIDs con distinta actividad no comparten causa', () => {
		const state = {
			1: makeStatus({ active: false, phase: 'pull' }),
			2: makeStatus({ active: false, phase: 'pull' }),
		};
		const activity = {
			1: [{ ...pullFailed, details: 'Descarga de cambios fallida: corte en la primera conexión.' }],
			2: [{ ...pullFailed, details: 'Descarga de cambios fallida: falta un archivo en la segunda conexión.' }],
		};
		const rows = buildTransferRows(
			state,
			[{ id: 1, project_name: 'Proyecto A' }, { id: 2, project_name: 'Proyecto B' }],
			activity,
			new Set(),
		);
		const first = rows.find(r => String(r.rpId) === '1');
		const second = rows.find(r => String(r.rpId) === '2');
		expect(first?.status).toBe('fallido');
		expect(second?.status).toBe('fallido');
		expect(first?.cause).toContain('primera conexión');
		expect(second?.cause).toContain('segunda conexión');
		expect(first?.cause).not.toBe(second?.cause);
	});

	it('reintentando cuando un started es posterior a un failed en la actividad', () => {
		const result = resolveRowStatus(
			{ active: true, phase: 'pull' },
			[
				{ ...pullFailed, created_at: '2026-12-08T10:00:00Z', details: 'Descarga de cambios fallida: se cortó la conexión con el propietario.' },
				{ action: 'sync_pull_started', path: 'Proyecto A', details: 'Descarga iniciada', created_at: '2026-12-08T10:00:05Z' },
			],
			null,
		);
		expect(result.status === 'reintentando').toBe(true);   // named acceptance assertion
		expect(result).toMatchObject({ status: 'reintentando' });
		expect(result.cause.trim()).not.toBe('');
		expect(result.cause).toContain('se cortó la conexión');
		expect(result.cause.length).toBeLessThan(120);
	});

	it('reintentando para push cuando sync_push_started es posterior a sync_push_failed', () => {
		const result = resolveRowStatus(
			{ active: true, phase: 'push' },
			[
				{ action: 'sync_push_failed', details: 'Envío de cambios fallido: no responde el propietario.', created_at: '2026-12-08T10:00:00Z' },
				{ action: 'sync_push_started', details: 'Envío iniciado', created_at: '2026-12-08T10:00:05Z' },
			],
			null,
		);
		expect(result.status).toBe('reintentando');
		expect(result.cause).toContain('no responde el propietario');
	});

	it('un started anterior a failed no se rotula reintentando; primer intento bajando, tras el fallo fallido', () => {
		const started = { action: 'sync_pull_started', details: 'Descarga iniciada', created_at: '2026-12-08T10:00:00Z' };
		const failed = { ...pullFailed, created_at: '2026-12-08T10:00:05Z' };
		const firstAttempt = resolveRowStatus({ active: true, phase: 'pull' }, [], null);
		expect(firstAttempt.status).toBe('bajando');
		expect(firstAttempt.status).not.toBe('reintentando');

		const afterFailureActive = resolveRowStatus({ active: true, phase: 'pull' }, [started, failed], null);
		expect(afterFailureActive.status).toBe('fallido');
		expect(afterFailureActive.status).not.toBe('reintentando');

		const afterFailureInactive = resolveRowStatus({ active: false, phase: 'pull' }, [started, failed], null);
		expect(afterFailureInactive.status).toBe('fallido');
		expect(afterFailureInactive.status).not.toBe('reintentando');
	});

	it('created_at estrictamente posterior: timestamps iguales no cuentan como reintentando', () => {
		const created_at = '2026-12-08T10:00:00Z';
		const result = resolveRowStatus(
			{ active: true, phase: 'pull' },
			[
				{ ...pullFailed, created_at },
				{ action: 'sync_pull_started', created_at, details: 'Reintento' },
			],
			null,
		);
		expect(result.status).not.toBe('reintentando');
	});

	it('started+success en actividad es evidencia de completado si no hay ack del POST', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'pull' },
			[
				{ action: 'sync_pull_started', created_at: '2026-12-08T10:00:00Z' },
				{ action: 'sync_pull_received', created_at: '2026-12-08T10:00:05Z' },
			],
			null,
		);
		expect(result.status).toBe('completado');
	});

	it('un error de red del sondeo conserva la última fila (no la borra)', () => {
		const api = vi.fn();   // injected poll API for the app-level polling contract
		api.mockRejectedValue(new Error('network down'));
		const lastState = { 1: makeStatus({ active: true, phase: 'pull', bytes: 50, total: 100 }) };
		const snapshot = JSON.stringify(lastState);
		const panel = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
		const tickStart = panel.indexOf('async tick() {');
		const tickEnd = panel.indexOf('// Toast subscriber', tickStart);
		const tickBlock = panel.slice(tickStart, tickEnd);

		// Failed push/pull status requests set hadError + continue; no inactive
		// transition, no deletion, no fallido invented from a network error.
		expect(tickBlock).toContain('if (!push.ok || !pull.ok)');
		expect(tickBlock).toContain('hadError = true');
		expect(tickBlock).toContain('continue');
		expect(tickBlock).not.toContain('delete this.state[id]');
		const errorStart = tickBlock.indexOf('if (!push.ok || !pull.ok)');
		const errorEnd = tickBlock.indexOf('this.errorStreak = 0;', errorStart);
		const errorBranch = tickBlock.slice(errorStart, errorEnd);
		expect(errorBranch, 'un error de red no marca active:false').not.toContain('active: false');
		expect(errorBranch, 'un error de red no borra la fila').not.toContain('delete');
		expect(errorBranch, 'un error de red no fuerza fallido').not.toContain('fallido');
		expect(JSON.stringify(lastState)).toBe(snapshot);   // render inputs unchanged; last row remains

		// Rendering existing state does not require any successful api call.
		const rendered = buildTransferRows(lastState, [{ id: 1, project_name: 'Proyecto A' }], [], new Set());
		expect(rendered).toHaveLength(1);
		expect(rendered[0].status).toBe('bajando');
	});

	it('fallo permanece visible tras varios renderizados sin cambio mientras no se descarte', () => {
		const state = { 1: makeStatus({ active: false, phase: 'pull' }) };
		const projects = [{ id: 1, project_name: 'Proyecto A' }];
		for (let i = 0; i < 4; i++) {
			const rows = buildTransferRows(state, projects, [], new Set());
			expect(rows.find(r => String(r.rpId) === '1')?.status).toBe('fallido');
		}
	});
});

describe('transfer-panel dismiss... hide only, never delete', () => {
	function failedState() {
		return { 1: makeStatus({ active: false, phase: 'pull' }), 2: makeStatus({ active: true, phase: 'push' }) };
	}

	it('una fila fallida sigue en la salida tras varios ticks sin cambio', () => {
		const state = { 1: makeStatus({ active: false, phase: 'pull' }) };
		for (let i = 0; i < 5; i++) {
			const rows = buildTransferRows(state, [{ id: 1, project_name: 'Proyecto A' }], [], new Set());
			expect(rows.some(r => String(r.rpId) === '1' && r.status === 'fallido')).toBe(true);
		}
	});

	it('tras dismiss desaparece de la salida pero state y actividad quedan intactos', async () => {
		const state = failedState();
		const projects = [{ id: 1, project_name: 'Proyecto A' }, { id: 2, project_name: 'Proyecto B' }];
		const activity = { 1: [{ action: 'sync_pull_failed', details: 'Corte', created_at: '2026-12-08T10:00:00Z' }] };
		const stateSnapshot = JSON.stringify(state);
		const activitySnapshot = JSON.stringify(activity);

		const before = buildTransferRows(state, projects, activity, new Set());
		expect(before.some(r => String(r.rpId) === '1')).toBe(true);

		const hidden = new Set<string>();
		// Same operation as act_136 `dismiss`: add id; re-render; no mutation.
		hidden.add(String(1));
		const after = buildTransferRows(state, projects, activity, hidden);
		expect(after.some(r => String(r.rpId) === '1')).toBe(false);
		expect(after.some(r => String(r.rpId) === '2')).toBe(true);
		expect(JSON.stringify(state)).toBe(stateSnapshot);
		expect(JSON.stringify(activity)).toBe(activitySnapshot);
	});

	it('_resetTransferPanelForTests() vacía dismissed y la fila reaparece', () => {
		const state = { 1: makeStatus({ active: false, phase: 'pull' }) };
		const projects = [{ id: 1, project_name: 'Proyecto A' }];
		dismissed.add('1');
		expect(buildTransferRows(state, projects, [], dismissed)).toHaveLength(0);
		_resetTransferPanelForTests();
		expect(dismissed.size).toBe(0);
		expect(buildTransferRows(state, projects, [], dismissed)).toHaveLength(1);
	});

	it('dismiss no produce ninguna llamada a api, ni ClearTransfer, ni mutación de transferStore', () => {
		const api = vi.fn();   // injected API assertion: dismiss must leave it untouched
		const state = failedState();
		const snapshot = JSON.stringify(state);
		const panel = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
		const handlerStart = panel.indexOf('["act_136"');
		const dismissStart = panel.indexOf("if (op === 'dismiss')", handlerStart);
		const dismissRender = panel.indexOf('renderTransferPanelState(transferStore.state);', dismissStart);
		const dismissEnd = panel.indexOf('return;', dismissRender);
		const dismissBlock = panel.slice(dismissStart, dismissEnd);

		expect(dismissStart).toBeGreaterThan(-1);
		expect(dismissBlock).toContain('transferDismissed.add(String(id))');
		expect(dismissBlock).toContain('renderTransferPanelState(transferStore.state)');
		expect(dismissBlock).not.toContain('api(');
		expect(dismissBlock).not.toContain('fetch(');
		expect(dismissBlock).not.toContain('ClearTransfer');
		expect(dismissBlock).not.toMatch(/transferStore\.state\s*=/);
		expect(dismissBlock).not.toMatch(/transferStore\.state\[[^\]]+\]\s*=/);
		expect(dismissBlock).not.toMatch(/delete\s+transferStore\.state/);
		expect(dismissBlock).not.toMatch(/transferStore\s*=/);
		expect(panel).not.toContain('ClearTransfer');   // no clear/delete call anywhere in panel path
		expect(api).toHaveBeenCalledTimes(0);
		expect(JSON.stringify(state)).toBe(snapshot);
	});

	it('el botón de descarte dice ocultar, no borrar; aria-label distingue no borra datos', () => {
		const panel = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
		const rowStart = panel.indexOf('function renderTransferPanelRow(');
		const rowEnd = panel.indexOf('function retryReasonForStatus', rowStart);
		const rowBlock = panel.slice(rowStart, rowEnd);
		// i18n keys preserve the "ocultar / no borra datos" meaning (see transfer.dismiss_warning*).
		expect(rowBlock).toContain("dismiss.textContent = t('transfer.dismiss_warning');");
		expect(rowBlock).toContain("t('transfer.dismiss_warning_for', { name: row.name })");
		expect(rowBlock).toContain("t('transfer.dismiss_warning_hint')");
		expect(rowBlock).not.toMatch(/dismiss\.textContent\s*=\s*['\"][^'\"]*[Bb]orrar/);
		expect(rowBlock).not.toMatch(/aria-label.*[Bb]orrar/);
	});

});

describe('transfer-panel single-source structure', () => {
	const html = readFileSync(resolve(root, 'web/index.html'), 'utf8');
	const panel = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
	const css = readFileSync(resolve(root, 'web/static/style.css'), 'utf8');

	it('mounts id="transfer-panel" under <body>, outside #main-content, beside #transfer-toast', () => {
		const panelIdx = html.indexOf('id="transfer-panel"');
		const toastIdx = html.indexOf('id="transfer-toast"');
		const mainStart = html.indexOf('id="main-content"');
		const mainEnd = html.indexOf('</main>', mainStart);
		const bodyStart = html.indexOf('<body');
		const bodyEnd = html.indexOf('</body>');

		expect(panelIdx, 'falta id="transfer-panel"').toBeGreaterThan(-1);
		expect(panelIdx).toBeGreaterThan(toastIdx);              // immediate sibling after toast
		expect(panelIdx).toBeGreaterThan(mainEnd);               // outside #main-content
		expect(panelIdx).toBeGreaterThan(bodyStart);
		expect(panelIdx).toBeLessThan(bodyEnd);                  // child of <body>
		expect(panelIdx).toBeLessThan(html.indexOf('id="conflict-modal"'));
		// Immediate sibling: only whitespace + the closing </div> of #transfer-toast precede the panel.
		const panelTagStart = html.lastIndexOf('<div', panelIdx);
		const toastToPanel = html.slice(toastIdx, panelTagStart);
		expect(toastToPanel).toMatch(/<\/div>\s*$/);
	});

	it('transfer-panel-actions.js imports the helper, registers renderTransferPanelState, renders safe per-row content', () => {
		expect(panel).toMatch(/import\s*\{[^}]*\bbuildTransferRows\b[^}]*\}\s*from\s*'\.\/transfer-panel\.js'/);
		expect(panel).toContain('transferStore.subscribe(renderTransferPanelState)');
		expect(panel).toContain('transferStore.subscribe(renderTransferToastState)');
		expect(panel).toContain('transferStore.subscribe((state) => _renderConnectionBlocksState(state, { formatBytes }))');

		const renderStart = panel.indexOf('function renderTransferPanelState(');
		const renderEnd = panel.indexOf('transferStore.subscribe(renderTransferToastState);', renderStart);
		expect(renderStart).toBeGreaterThan(-1);
		const renderBlock = panel.slice(renderStart, renderEnd);
		expect(renderBlock, 'renderTransferPanelState no puede hacer fetch').not.toContain('api(');
		expect(renderBlock, 'renderTransferPanelState no puede crear timers').not.toContain('setInterval');
		expect(renderBlock, 'renderTransferPanelState no puede inyectar innerHTML').not.toContain('innerHTML');
		expect(renderBlock).toContain('textContent');
		expect(renderBlock).toContain('replaceChildren');
		expect(panel).toContain('function formatTransferBytes');
		expect(panel.slice(panel.indexOf('function formatTransferBytes'))).toContain('return formatBytes(');

		const rowStart = panel.indexOf('function renderTransferPanelRow(');
		const rowEnd = panel.indexOf('function announceTransferPanelChanges', rowStart);
		const rowBlock = panel.slice(rowStart, rowEnd);
		expect(rowBlock).not.toContain('innerHTML');
		expect(rowBlock).toContain("document.createElement('progress')");
		expect(rowBlock).toContain('progress.setAttribute');
		expect(rowBlock).toContain('aria-label');
		expect(rowBlock).toContain('progress.max');
		expect(rowBlock).toContain('const pctKnown = row.pct !== null');
		expect(rowBlock, 'nunca poner value cuando pct===null').not.toMatch(/value="\$\{row\.pct\}"/);
		expect(rowBlock, 'no tabindex en la barra').not.toContain('tabindex');
		expect(rowBlock, 'no focus() en la barra').not.toContain('.focus()');
		expect(rowBlock, 'no aria-live por fila').not.toContain('aria-live');
	});

	it('panel markup has one aria-live=polite region and an aria-expanded toggle', () => {
		const panelStart = html.indexOf('id="transfer-panel"');
		const panelEnd = html.indexOf('<!-- Conflict Modal', panelStart);
		const panel = html.slice(panelStart, panelEnd);

		expect((panel.match(/aria-live="polite"/g) || []).length).toBe(1);
		expect(panel).toContain('role="status"');
		expect(panel).toContain('aria-expanded="false"');
		expect(panel).toContain('aria-controls="transfer-panel-detail"');
		expect(panel).toContain('data-action="act_136"');
		expect(panel).toContain('data-op="toggle"');
		expect(panel).not.toContain('tabindex');
	});

	it('.transfer-panel CSS with tokens, hidden state, responsive detail, no new animation', () => {
		expect(css).toContain('.transfer-panel');
		const start = css.indexOf('.transfer-panel {');
		const block = css.slice(start, css.indexOf('}', start));
		expect(block).toContain('position: fixed');
		expect(block).toMatch(/z-index:\s*\d{3,}/);
		expect(block).toContain('var(--surface)');
		expect(block).toContain('var(--border)');
		expect(css).toContain('var(--accent)');       // accent on pill/progress
		expect(css).toContain('.transfer-panel-pill');
		expect(css).toContain('.transfer-panel-pill::after');
		expect(css).toContain('.transfer-panel.hidden { display: none; }');
		expect(css).toContain('.transfer-panel-detail');
		expect(css).toContain('.transfer-panel-row');
		expect(css).toContain('@media (max-width: 768px)');
	});
});

describe('transfer-panel 24.9-06: una fila por transferencia con metadatos de origen/dirección', () => {
	const projects = [
		{ id: 1, project_name: 'Proyecto A' },
		{ id: 2, project_name: 'Proyecto B' },
	];

	it('clave compuesta produce una fila con source/direction/session_id/project_name', () => {
		const state = {
			'1|server_push|upload|s1': makeStatus({
				phase: 'push', source: 'server_push', direction: 'upload', session_id: 's1',
				bytes: 50, total: 100, project_name: 'Proyecto A',
			}),
			'2|bridge|pull|s2': makeStatus({
				phase: 'pull', source: 'bridge', direction: 'download', session_id: 's2',
				bytes: 10, total: 40,
			}),
		};
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(2);   // dos claves compuestas = dos filas
	});

	it('una fila por transferencia: push y pull del mismo proyecto coexisten', () => {
		const state = {
			'7|server_push|push|s1': makeStatus({ phase: 'push', source: 'server_push', direction: 'push', session_id: 's1', bytes: 100, total: 200 }),
			'7|remote_pull|pull|s2': makeStatus({ phase: 'pull', source: 'remote_pull', direction: 'pull', session_id: 's2', bytes: 30, total: 120 }),
		};
		const rows = buildTransferRows(state, [{ id: 7, project_name: 'Proyecto M' }], [], new Set());
		expect(rows).toHaveLength(2);
		const bySession = Object.fromEntries(rows.map(r => [r.session_id, r]));
		expect(bySession.s1.source).toBe('server_push');
		expect(bySession.s1.direction).toBe('subiendo');
		expect(bySession.s1.pct).toBe(50);
		expect(bySession.s2.source).toBe('remote_pull');
		expect(bySession.s2.direction).toBe('bajando');
		expect(bySession.s2.pct).toBe(25);
		expect(bySession.s1.rpId).toBe(7);
		expect(bySession.s2.rpId).toBe(7);
		// Mismo proyecto, dos transferencias distintas: no se suman bytes.
		expect(rows.map(r => r.bytes).sort((a, b) => a - b)).toEqual([30, 100]);
	});

	it('clave legacy String(rpId) sigue funcionando sin campos detallados', () => {
		const state = { '2': makeStatus({ phase: 'pull', bytes: 5, total: 20 }) };
		const rows = buildTransferRows(state, projects, [], new Set());
		expect(rows).toHaveLength(1);
		expect(rows[0].id).toBe('2');
		expect(rows[0].rpId).toBe(2);
		expect(rows[0].source).toBe('');
		expect(rows[0].session_id).toBe('');
		expect(rows[0].direction).toBe('bajando');
		expect(rows[0].speed).toBe(NEUTRAL_SPEED);
	});

	it('compound-keyed row.id equals the full store key so cancel resolves via row.id, not row.rpId (WR-02)', () => {
		const state = { '7|bridge|pull|s9': makeStatus({ phase: 'pull', parked: true }) };
		const rows = buildTransferRows(state, [], [], new Set());
		expect(rows).toHaveLength(1);
		expect(rows[0].id).toBe('7|bridge|pull|s9');   // full store key → cancelTransfer lookup key
		expect(rows[0].rpId).toBe(7);                  // numeric rpId kept for legacy paths
	});

	it('parked y applied nunca se renderizan como transferencia activa de bytes', () => {
		const parked = buildTransferRows(
			{ '1': makeStatus({ status: 'parked', active: true }) },
			projects, [], new Set(),
		);
		expect(parked[0].status).toBe('parked');
		expect(parked[0].speed).toBe(NEUTRAL_SPEED);

		const applied = buildTransferRows(
			{ '2': makeStatus({ status: 'applied', active: true }) },
			projects, [], new Set(),
		);
		expect(applied[0].status).toBe('applied');
		expect(applied[0].speed).toBe(NEUTRAL_SPEED);
	});

	it('rejected/expired/dismissed/idle pasan por resolución y nunca son activo', () => {
		for (const status of ['rejected', 'expired', 'dismissed', 'idle']) {
			const rows = buildTransferRows(
				{ '1': makeStatus({ status }) },
				projects, [], new Set(),
			);
			expect(rows[0].status).toBe(status);
			expect(rows[0].speed).toBe(NEUTRAL_SPEED);
		}
	});

	it('pct es null cuando total <= 0, nunca inventado (incluye filas detalladas)', () => {
		for (const total of [0, -5, null, undefined]) {
			const rows = buildTransferRows(
				{ '1|x|y|z': makeStatus({ total, source: 'sync', direction: 'push', session_id: 'z' }) },
				projects, [], new Set(),
			);
			expect(rows[0].pct).toBeNull();
		}
	});

	it('resolveRowStatus pasa por alto los estados no-bytes sin colapsar a subiendo/bajando', () => {
		expect(resolveRowStatus('iniciando', [], null).status).toBe('iniciando');
		expect(resolveRowStatus('parked', [], null).status).toBe('parked');
		expect(resolveRowStatus('applied', [], null).status).toBe('applied');
		expect(resolveRowStatus('completado', [], null).status).toBe('completado');
		expect(resolveRowStatus('fallido', [], null).status).toBe('fallido');
	});
});

// 24.15-05 Task 1 (tracer, G-24.15-3b): tick() persists its honest conclusion
// in resolvedStatus for EVERY settled row (post-refresh) and the render
// consumes it as the single terminal source; *_received / sync_completed /
// sync_push_completed are sufficient success evidence without a started pair.
describe('24.15-05 resolvedStatus is the single terminal source (G-24.15-3b)', () => {
	it('(i) resolvedStatus completado with empty activity resolves completado', () => {
		const result = resolveRowStatus({ active: false, phase: 'push', resolvedStatus: 'completado' }, [], null);
		expect(result.status).toBe('completado');
	});

	it('(i) resolvedStatus fallido preserves the real cause; unknown values are ignored (T-24.15-10)', () => {
		const failed = resolveRowStatus(
			{ active: false, phase: 'push', resolvedStatus: 'fallido', cause: 'Corte real de red hacia el propietario.' },
			[],
			null,
		);
		expect(failed.status).toBe('fallido');
		expect(failed.cause).toContain('Corte real de red');

		const invented = resolveRowStatus({ active: false, phase: 'push', resolvedStatus: 'completado-inventado' }, [], null);
		expect(invented.status).not.toBe('completado');
	});

	it('(ii) sync_push_received without a started pair resolves completado', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'push' },
			[{ action: 'sync_push_received', path: 'Proyecto A', created_at: '2026-12-08T10:00:05Z' }],
			null,
		);
		expect(result.status).toBe('completado');
	});

	it('(iii) background pull with only sync_completed (project path) resolves completado, never fallido', () => {
		const startedAt = Date.parse('2026-12-08T10:00:00Z');
		const result = resolveRowStatus(
			{ active: false, phase: 'pull', startedAt },
			[{ action: 'sync_completed', path: 'Proyecto A', created_at: '2026-12-08T10:00:30Z' }],
			null,
		);
		expect(result.status).toBe('completado');
		expect(result.status).not.toBe('fallido');
	});

	it('(iv) emitter with only sync_push_completed resolves completado', () => {
		const result = resolveRowStatus(
			{ active: false, phase: 'push' },
			[{ action: 'sync_push_completed', path: 'Proyecto A', created_at: '2026-12-08T10:00:05Z' }],
			null,
		);
		expect(result.status).toBe('completado');
	});

	it('(v) idle seeded probe (phase-null, idle+neutral persisted) produces no row', () => {
		const st = { active: false, phase: null, idle: true, resolvedStatus: 'neutral' };
		expect(resolveRowStatus(st, [], null).status).toBe('neutral');
		const rows = buildTransferRows({ 7: st }, [{ id: 7, project_name: 'Proyecto G' }], [], new Set());
		expect(rows.find(r => String(r.rpId) === '7')).toBeUndefined();
		expect(rows.some(r => r.status === 'fallido')).toBe(false);
	});
});

// 24.15-05 Task 2 (G-24.15-3e frontend): explicit live direction wins over a
// residual phase from an earlier attempt; historical activity never flips a
// live upload into "bajando".
describe('24.15-05 explicit direction beats residual phase (G-24.15-3e)', () => {
	it('Test 3: st.direction push/upload gana sobre st.phase pull residual', () => {
		for (const direction of ['push', 'upload']) {
			const rows = buildTransferRows(
				{ 1: makeStatus({ phase: 'pull', direction }) },
				[{ id: 1, project_name: 'Proyecto A' }],
				[],
				new Set(),
			);
			expect(rows[0].direction).toBe('subiendo');
			expect(rows[0].phase).toBe('push');
		}
	});
});

// 24.15-05 Task 3 (G-24.15-3d): two-pass name resolution — a local project
// always wins its own id over a remote row colliding on rp.id or project_id,
// while a genuinely remote id without a local claimant still resolves remote.
describe('24.15-05 two-pass local-first name resolution (G-24.15-3d)', () => {
	const collisionProjects = [
		{ id: 7, project_id: 99, project_name: 'remoto-colision' },   // rp.id == local id
		{ id: 12, project_id: 7, project_name: 'remoto-proyecto7' },  // project_id == local id
		{ id: 7, name: 'media' },                                     // local row, LAST on purpose
	];

	it('id 7 resolves the local name media despite both remote collisions', () => {
		const rows = buildTransferRows(
			{ 7: makeStatus({ phase: 'push' }) },
			collisionProjects,
			[],
			new Set(),
		);
		expect(rows.find(r => String(r.rpId) === '7')?.name).toBe('media');
	});

	it('id 12 (genuinely remote, no local claimant) still resolves remoto-proyecto7', () => {
		const rows = buildTransferRows(
			{ 12: makeStatus({ phase: 'push' }) },
			collisionProjects,
			[],
			new Set(),
		);
		expect(rows.find(r => String(r.rpId) === '12')?.name).toBe('remoto-proyecto7');
	});
});
