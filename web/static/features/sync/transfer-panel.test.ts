import { describe, it, expect, beforeEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import {
	buildTransferRows,
	resolveRowStatus,
	formatSpeed,
	STATUS_LABELS,
	NEUTRAL_SPEED,
	_resetTransferPanelForTests,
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

	it('inactive entries are skipped; dismissed ids are hidden', () => {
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
		expect(rows.map(r => String(r.rpId))).toEqual(['2']);
	});

	it('STATUS_LABELS covers subiendo/bajando/reintentando/completado/fallido in Spanish', () => {
		for (const key of ['subiendo', 'bajando', 'reintentando', 'completado', 'fallido']) {
			expect(STATUS_LABELS[key as keyof typeof STATUS_LABELS]).toBe(key);
		}
	});
});

describe('transfer-panel resolveRowStatus', () => {
	it('maps push/pull, neutral otherwise', () => {
		expect(resolveRowStatus(makeStatus({ phase: 'push' }), [], null)).toBe('subiendo');
		expect(resolveRowStatus(makeStatus({ phase: 'pull' }), [], null)).toBe('bajando');
		expect(resolveRowStatus(makeStatus({ phase: 'conflict_resolved' }), [], null)).toBe('neutral');
	});

	it('formatSpeed has a declared signature and honest neutral output until implemented', () => {
		expect(formatSpeed(1024, 1000)).toBe(NEUTRAL_SPEED);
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
