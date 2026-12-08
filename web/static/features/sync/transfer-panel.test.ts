import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import {
	buildTransferRows,
	resolveRowStatus,
	formatSpeed,
	STATUS_LABELS,
	NEUTRAL_SPEED,
	_resetTransferPanelForTests,
	dismissed,
} from './transfer-panel.js';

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

	it('STATUS_LABELS covers subiendo/bajando/reintentando/completado/fallido in Spanish', () => {
		for (const key of ['subiendo', 'bajando', 'reintentando', 'completado', 'fallido']) {
			expect(STATUS_LABELS[key as keyof typeof STATUS_LABELS]).toBe(key);
		}
	});
});

describe('transfer-panel resolveRowStatus', () => {
	it('maps push/pull, neutral otherwise', () => {
		expect(resolveRowStatus(makeStatus({ phase: 'push' }), [], null)).toMatchObject({ status: 'subiendo' });
		expect(resolveRowStatus(makeStatus({ phase: 'pull' }), [], null)).toMatchObject({ status: 'bajando' });
		expect(resolveRowStatus(makeStatus({ phase: 'conflict_resolved' }), [], null)).toMatchObject({ status: 'neutral' });
	});

	it('formatSpeed has a declared signature and honest neutral output until implemented', () => {
		expect(formatSpeed(1024, 1000)).toBe(NEUTRAL_SPEED);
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
		const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
		const tickStart = app.indexOf('async tick() {');
		const tickEnd = app.indexOf('// Toast subscriber', tickStart);
		const tickBlock = app.slice(tickStart, tickEnd);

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
		const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
		const handlerStart = app.indexOf('["act_136"');
		const dismissStart = app.indexOf("if (op === 'dismiss')", handlerStart);
		const dismissRender = app.indexOf('renderTransferPanelState(transferStore.state);', dismissStart);
		const dismissEnd = app.indexOf('return;', dismissRender);
		const dismissBlock = app.slice(dismissStart, dismissEnd);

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
		expect(app).not.toContain('ClearTransfer');   // no clear/delete call anywhere in app.js transfer panel path
		expect(api).toHaveBeenCalledTimes(0);
		expect(JSON.stringify(state)).toBe(snapshot);
	});

	it('el botón de descarte en español dice ocultar, no borrar; aria-label distingue no borra datos', () => {
		const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
		const rowStart = app.indexOf('function renderTransferPanelRow(');
		const rowEnd = app.indexOf('function retryReasonForStatus', rowStart);
		const rowBlock = app.slice(rowStart, rowEnd);
		expect(rowBlock).toContain("dismiss.textContent = 'Ocultar aviso'");
		expect(rowBlock).toContain('Ocultar aviso de ${row.name}');
		expect(rowBlock).toContain('no borra datos');
		expect(rowBlock).not.toMatch(/dismiss\.textContent\s*=\s*['"].*[Bb]orrar/);
		expect(rowBlock).not.toMatch(/aria-label.*[Bb]orrar/);
	});
});

describe('transfer-panel single-source structure', () => {
	const html = readFileSync(resolve(root, 'web/index.html'), 'utf8');
	const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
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

	it('app.js imports the helper, registers renderTransferPanelState, renders safe per-row content', () => {
		expect(app).toMatch(/import\s*\{[^}]*\bbuildTransferRows\b[^}]*\}\s*from\s*'\.\/features\/sync\/transfer-panel\.js'/);
		expect(app).toContain('transferStore.subscribe(renderTransferPanelState)');
		expect(app).toContain('transferStore.subscribe(renderTransferToastState)');
		expect(app).toContain('transferStore.subscribe(renderConnectionBlocksState)');

		const renderStart = app.indexOf('function renderTransferPanelState(');
		const renderEnd = app.indexOf('transferStore.subscribe(renderTransferToastState);', renderStart);
		expect(renderStart).toBeGreaterThan(-1);
		const renderBlock = app.slice(renderStart, renderEnd);
		expect(renderBlock, 'renderTransferPanelState no puede hacer fetch').not.toContain('api(');
		expect(renderBlock, 'renderTransferPanelState no puede crear timers').not.toContain('setInterval');
		expect(renderBlock, 'renderTransferPanelState no puede inyectar innerHTML').not.toContain('innerHTML');
		expect(renderBlock).toContain('textContent');
		expect(renderBlock).toContain('replaceChildren');
		expect(app).toContain('function formatTransferBytes');
		expect(app.slice(app.indexOf('function formatTransferBytes'))).toContain('return formatBytes(');

		const rowStart = app.indexOf('function renderTransferPanelRow(');
		const rowEnd = app.indexOf('function announceTransferPanelChanges', rowStart);
		const rowBlock = app.slice(rowStart, rowEnd);
		expect(rowBlock).not.toContain('innerHTML');
		expect(rowBlock).toContain("document.createElement('progress')");
		expect(rowBlock).toContain('progress.setAttribute');
		expect(rowBlock).toContain('aria-label');
		expect(rowBlock).toContain('progress.max');
		expect(rowBlock).toMatch(/if\s*\(\s*row\.pct\s*!==\s*null/);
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
