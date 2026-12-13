import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { buildTransferRows, resolveRowStatus } from './features/sync/transfer-panel.js';

const root = process.cwd();
const html = readFileSync(resolve(root, 'web/index.html'), 'utf8');
const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
const css = readFileSync(resolve(root, 'web/static/style.css'), 'utf8');
const panelSource = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel.js'), 'utf8');
// 24.14-05: panel render/store/actions moved verbatim; panel-slice
// assertions retarget to transfer-panel-actions.js (same strength).
const panelActions = readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
// 24.14-07: the central DOM_ACTIONS registry moved from app.js to
// features/shell/dom-actions.js; act_135 assertions read it there.
const domActions = readFileSync(resolve(root, 'web/static/features/shell/dom-actions.js'), 'utf8');
// D-24.11-01: renderConnectionBlocksState moved to server-dashboard.js; the
// same assertions now read that module where noted below.
const dashboardMod = readFileSync(resolve(root, 'web/static/features/server/server-dashboard.js'), 'utf8');

function sliceBetween(source: string, startMarker: string, endMarker: string, from = 0): string {
	const start = source.indexOf(startMarker, from);
	if (start === -1) return '';
	const end = source.indexOf(endMarker, start + startMarker.length);
	return end === -1 ? source.slice(start) : source.slice(start, end);
}

function ruleBodies(source: string, selector: string): string[] {
	const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
	const re = new RegExp('(^|\\n)[ \\t]*' + escaped + '[ \\t]*\\{([^}]*)\\}', 'g');
	const bodies: string[] = [];
	let match: RegExpExecArray | null;
	while ((match = re.exec(source)) !== null) bodies.push(match[2]);
	return bodies;
}

function flat(body: string): string {
	return body.replace(/\s+/g, ' ').trim();
}

describe('transfer-panel single-surface gate (24.5-01)', () => {
	it('id="transfer-panel" aparece fuera de #main-content y como hermano de #transfer-toast', () => {
		const panelIdx = html.indexOf('id="transfer-panel"');
		const toastIdx = html.indexOf('id="transfer-toast"');
		const mainStart = html.indexOf('id="main-content"');
		const mainEnd = html.indexOf('</main>', mainStart);
		const panelTagStart = html.lastIndexOf('<div', panelIdx);

		expect(panelIdx, 'falta id="transfer-panel" en web/index.html').toBeGreaterThan(-1);
		expect(toastIdx, 'falta id="transfer-toast"').toBeGreaterThan(-1);
		expect(mainStart, 'falta id="main-content"').toBeGreaterThan(-1);
		expect(mainEnd, 'falta el cierre de #main-content').toBeGreaterThan(mainStart);

		// Panel is a direct child of <body>, outside #main-content, not in a [data-view-mount].
		expect(panelIdx, 'el panel no puede vivir dentro de #main-content').toBeGreaterThan(mainEnd);
		expect(panelIdx, 'el panel debe estar bajo <body>').toBeGreaterThan(html.indexOf('<body'));
		expect(panelIdx, 'el panel debe estar antes de </body>').toBeLessThan(html.indexOf('</body>'));

		const layoutEnd = html.indexOf('</div>', mainEnd);   // never rely on view-mount scanning; check explicit mounts
		void layoutEnd;

		const dataViewMounts = [...html.matchAll(/<div[^>]*data-view-mount="[^"]+"[^>]*>/g)];
		for (const m of dataViewMounts) {
			const mStart = m.index ?? 0;
			expect(panelIdx, 'el panel no puede estar dentro de un [data-view-mount]').not.toBe(mStart);
		}

		// Sibling of #transfer-toast: #transfer-toast closes, then #transfer-panel opens.
		const toastToPanel = html.slice(toastIdx, panelTagStart);
		expect(toastToPanel, '#transfer-panel debe ser hermano inmediato de #transfer-toast').toMatch(/<\/div>\s*$/);
	});

	it('transferStore sigue siendo el único poseedor de setInterval para progreso; pollAcceptPullProgress solo registra y limpia', () => {
		const storeStart = panelActions.indexOf('const transferStore = {');
		const storeEnd = panelActions.indexOf('// Toast subscriber', storeStart);
		const storeBlock = panelActions.slice(storeStart, storeEnd);
		expect(storeStart, 'falta transferStore').toBeGreaterThan(-1);
		expect(storeEnd).toBeGreaterThan(storeStart);

		const storeIntervals = storeBlock.match(/setInterval\s*\(/g) || [];
		expect(storeIntervals, 'transferStore perdió su setInterval').toHaveLength(1);
		expect(storeBlock, 'el sondeo compartido debe ser setInterval(...,500)').toContain(
			'setInterval(() => this.tick(), 500)',
		);

		// 24.14-06 (etapa 1a): pollAcceptPullProgress moved to sync-actions.js.
		const syncActions = readFileSync(resolve(root, 'web/static/features/sync/sync-actions.js'), 'utf8');
		const pollStart = syncActions.indexOf('function pollAcceptPullProgress');
		const pollEnd = syncActions.indexOf('async function rejectShare', pollStart);
		const pollBlock = syncActions.slice(pollStart, pollEnd);
		expect(pollStart, 'falta pollAcceptPullProgress').toBeGreaterThan(-1);

		expect(pollBlock, 'pollAcceptPullProgress no puede tener setInterval propio').not.toContain('setInterval');
		expect(pollBlock, 'pollAcceptPullProgress no puede tener clearInterval propio').not.toContain('clearInterval');
		expect(pollBlock, 'pollAcceptPullProgress no puede sondear pull/status').not.toContain('pull/status');
		expect(pollBlock, 'pollAcceptPullProgress no puede pintar slots conn-*').not.toContain('conn-');
		expect(pollBlock, 'pollAcceptPullProgress no puede pintar progreso ad-hoc').not.toContain('paint');
		expect(pollBlock, 'pollAcceptPullProgress no puede mostrar toast de terminada').not.toContain('showToast');
		expect(pollBlock, 'pollAcceptPullProgress no puede mostrar SyncCompletedToast').not.toContain(
			'showSyncCompletedToast',
		);
		expect(pollBlock, 'pollAcceptPullProgress no puede contener el literal de toast terminada').not.toContain(
			'Sincronización en segundo plano terminada',
		);
		expect(pollBlock, 'pollAcceptPullProgress registra en transferStore').toContain('transferStore.startPolling');
		expect(pollBlock, 'cleanup registrado').toContain('transferStore.onCompleteOnce');

		// No stray `setInterval` reading pull/status anywhere in the transfer-panel render path.
		const renderStart = panelActions.indexOf('function renderTransferPanelState(');
		const renderEnd = panelActions.indexOf('transferStore.subscribe(renderTransferToastState);', renderStart);
		const renderBlock = panelActions.slice(renderStart, renderEnd);
		expect(renderBlock, 'renderTransferPanelState no puede crear timers').not.toContain('setInterval');
		expect(renderBlock, 'renderTransferPanelState no puede hacer fetch').not.toContain('api(');
	});

	it('act_136: única acción registrada; handler reusa flujos de sync, sin peticiones push/pull propias', () => {
		const act136Defs = [...panelActions.matchAll(/\["act_136",/g)];
		expect(act136Defs, 'act_136 debe aparecer exactamente una vez en DOM_ACTIONS').toHaveLength(1);
		expect(panelActions, 'act_136 no puede redefinir act_135').not.toContain('["act_136", function invoke_this_135');

		// act_135 permanece intacto.
		const act135 = sliceBetween(domActions, '["act_135"', ']);');
		expect(act135, 'act_135 debe seguir borrando el toast actual').toContain('_this.parentElement.remove();');

		const htmlAct136 = [...html.matchAll(/data-action="act_136"/g)];
		expect(htmlAct136.length, 'data-action="act_136" estático de expansión').toBeGreaterThanOrEqual(1);
		expect(panelActions, 'data-action único para todas las filas; sin id por transferencia').not.toMatch(
			/data-action="act_13\d_/,
		);

		const handlerStart = panelActions.indexOf('["act_136"');
		const handlerEnd = panelActions.indexOf(']));', handlerStart);
		const block = panelActions.slice(handlerStart, handlerEnd);

		expect(block, 'lee data-op').toContain('btn.dataset.op');
		expect(block, 'lee data-id').toContain('btn.dataset.id');
		expect(block, 'data-id numérico antes de usarse').toContain('/^\\d+$/.test(String(rawId))');
		expect(block, 'toggle conmuta aria-expanded').toContain('aria-expanded');
		expect(block, 'toggle delega en el único helper de expansión').toContain('setTransferPanelExpanded(!expanded)');
		expect(panelActions, 'el helper conmuta la visibilidad del detalle').toContain('detail.hidden = !expanded');
		expect(panelActions, 'el helper sincroniza aria-expanded de la pastilla').toContain("btn.setAttribute('aria-expanded', expanded ? 'true' : 'false')");
		expect(block, 'op toggle').toContain("op === 'toggle'");
		expect(block, 'op retry').toContain("op === 'retry'");
		expect(block, 'op dismiss').toContain("op === 'dismiss'");

		// Retry reuses existing per-project sync flows, no parallel POST/push/pull.
		expect(block, 'Reintentar reusa pullRemoteChanges').toContain('pullRemoteChanges(id);');
		expect(block, 'Reintentar reusa pushRemoteChanges').toContain('pushRemoteChanges(id);');
		expect(block, 'sin api() propio en el handler').not.toContain('api(');
		expect(block, 'sin POST propio en el handler').not.toContain('method: \'POST\'');
		expect(block, 'sin POST propio en el handler').not.toContain('method: "POST"');
		expect(block, 'sin petición pull propia').not.toContain('/api/remote-projects/pull?');
		expect(block, 'sin petición push propia').not.toContain('/api/remote-projects/push?');
		expect(block, 'sin segundo temporizador').not.toContain('setInterval');
		expect(block, 'sin fetch propio').not.toContain('fetch(');
	});

	it('render seguro: ningún dato del backend se interpola como markup; sin barra agregada', () => {
		const renderStart = panelActions.indexOf('function renderTransferPanelState(');
		const renderEnd = panelActions.indexOf('transferStore.subscribe(renderTransferToastState);', renderStart);
		const renderBlock = panelActions.slice(renderStart, renderEnd);
		const rowBlock = sliceBetween(panelActions, 'function renderTransferPanelRow(', 'function announceTransferPanelChanges');
		const panel = sliceBetween(html, 'id="transfer-panel"', '<!-- Conflict Modal');

		expect(renderBlock + rowBlock, 'sin innerHTML en el panel').not.toContain('innerHTML');
		expect(renderBlock + rowBlock, 'sin insertAdjacentHTML').not.toContain('insertAdjacentHTML');
		expect(renderBlock + rowBlock, 'sin outerHTML').not.toContain('outerHTML');
		expect(renderBlock + rowBlock, 'sin document.write').not.toContain('document.write');
		expect(renderBlock + rowBlock, 'sin escapeHtml omitido por innerHTML; usar textContent').toContain('textContent');

		expect(renderBlock + rowBlock, 'una fila por rpID').toContain('row.rpId');
		expect(renderBlock + rowBlock, 'nombre por textContent').toContain('row.name');
		expect(renderBlock + rowBlock, 'nunca publica TransferState.Path').not.toContain('st.Path');
		expect(renderBlock + rowBlock, 'nunca publica TransferState.Path').not.toContain('.path');

		// <progress> nativo por fila; indeterminado = omitir value; nunca inventar 0%.
		expect(rowBlock).toContain("document.createElement('progress')");
		expect(rowBlock).toContain('aria-label');
		expect(rowBlock).not.toContain('tabindex');
		expect(rowBlock).not.toContain('.focus()');
		expect(rowBlock, 'value solo se pone con pct real').not.toMatch(/\bvalue\s*=\s*0\b/);

		// Una sola región polite para el panel; no una por fila.
		expect((panel.match(/aria-live="polite"/g) || []).length).toBe(1);
		expect(rowBlock, 'no aria-live por fila').not.toContain('aria-live');

		const panelScope = ruleBodies(css, '.transfer-panel').map(flat).join('\n');
		expect(panelScope, 'falta .transfer-panel').not.toBe('');
		expect(panelScope).toContain('position: fixed');
	});
});

describe('transfer-panel retry... per-row retry reuses existing sync, never a parallel request', () => {
	function handlerBlock(): string {
		const handlerStart = panelActions.indexOf('["act_136"');
		const handlerEnd = panelActions.indexOf(']));', handlerStart);
		return panelActions.slice(handlerStart, handlerEnd);
	}

	function retryBlock(): string {
		const block = handlerBlock();
		const retryStart = block.indexOf("if (op === 'retry')");
		const pushPos = block.indexOf('pushRemoteChanges', retryStart);
		const end = pushPos === -1 ? -1 : block.indexOf('return;', pushPos);
		return block.slice(retryStart, end === -1 ? retryStart + 600 : end);
	}

	function rowBlock(): string {
		return sliceBetween(panelActions, 'function renderTransferPanelRow(', 'function retryReasonForStatus');
	}

	it('retry: la rama retry invoca pullRemoteChanges( y pushRemoteChanges( y no construye peticiones propias', () => {
		const retry = retryBlock();
		expect(retryStartIsPresent(retry), 'falta rama retry en act_136').toBe(true);
		expect(retry, 'Reintentar reusa pullRemoteChanges').toContain('pullRemoteChanges(id);');
		expect(retry, 'Reintentar reusa pushRemoteChanges').toContain('pushRemoteChanges(id);');
		expect(retry, 'dirección leída de transferStore.state[id].phase').toContain('transferStore.state[id].phase');
		expect(retry, 'sin api() propio en retry').not.toContain('api(');
		expect(retry, 'sin fetch() propio en retry').not.toContain('fetch(');
		expect(retry, 'sin POST propio en retry').not.toMatch(/method\s*:\s*['"]POST['"]/);
		expect(retry, 'sin petición pull propia').not.toContain('/api/remote-projects/pull?');
		expect(retry, 'sin petición push propia').not.toContain('/api/remote-projects/push?');
		expect(retry, 'sin petición pull/push remota propia').not.toMatch(/\/api\/remote-projects\/(?:pull|push)/);
	});

	it('retry: data-id se valida con Number.parseInt y valores no finitos se descartan', () => {
		const block = handlerBlock();
		expect(block).toContain('Number.parseInt(String(rawId), 10)');
		expect(block).toContain('Number.isInteger(parsedId)');
		expect(block).toContain('/^\\d+$/.test(String(rawId))');
		expect(block).toContain('if (id === null) return;');
	});

	it('retry: renderiza Reintentar por fila; habilitado solo en fallido con dirección conocida', () => {
		const row = rowBlock();
		expect(row).toContain("retry.textContent = 'Reintentar'");
		expect(row).toContain("retry.dataset.action = 'act_136'");
		expect(row).toContain("retry.dataset.op = 'retry'");
		expect(row).toContain('retry.dataset.id');
		expect(row).toContain("retry.disabled = row.status !== 'fallido' || !retryDirectionKnown;");
		expect(row).toContain('retryDisabledReason');
		expect(row).toContain('retry.title = retryDisabledReason');
		expect(row).toContain('reason.textContent = retryDisabledReason');
		expect(row).toContain("retry.setAttribute('aria-label', `Reintentar transferencia de ${row.name}`)");
		// D-24.15-03 deliberately flips this pin: fallido renders Reintentar
		// only when the direction is known, never as a disabled terminal button.
		expect(row).toContain("['subiendo', 'bajando', 'reintentando'].includes(row.status)");
		expect(row).toContain("(row.status === 'fallido' && retryDirectionKnown)");
	});

	it('retry: botones deshabilitados con motivo para subiendo/bajando/reintentando; habilitado en fallido', () => {
		const row = rowBlock();
		expect(row).toContain("['subiendo', 'bajando', 'reintentando'].includes(row.status)");
		expect(row).toContain("(row.status === 'fallido' && retryDirectionKnown)");
		expect(panelActions).toContain("if (status === 'subiendo') return 'No se puede reintentar mientras la transferencia está subiendo.';");
		expect(panelActions).toContain("if (status === 'bajando') return 'No se puede reintentar mientras la transferencia está bajando.';");
		expect(panelActions).toContain("if (status === 'reintentando') return 'La transferencia ya se está reintentando; espera a que termine.';");
	});

	it('retry: el estado reintentando concreto deshabilita reintento; fallido con dirección real lo habilita', () => {
		const reintentandoActivity = {
			1: [
				{
					action: 'sync_pull_failed',
					path: 'Proyecto A',
					details: 'Descarga de cambios fallida: se cortó la conexión.',
					created_at: '2026-12-08T10:00:00Z',
				},
				{
					action: 'sync_pull_started',
					path: 'Proyecto A',
					details: 'Reintento',
					created_at: '2026-12-08T10:00:05Z',
				},
			],
		};
		const reintentando = resolveRowStatus({ active: true, phase: 'pull' }, reintentandoActivity[1], null);
		expect(reintentando.status).toBe('reintentando');

		const rowsReintentando = buildTransferRows(
			{ 1: { active: true, phase: 'pull' } },
			[{ id: 1, project_name: 'Proyecto A' }],
			reintentandoActivity,
			new Set(),
		);
		expect(rowsReintentando[0].status).toBe('reintentando');
		// Source gate ties the rendered disabled flag to this resolved status.
		expect(panelActions).toContain("if (status === 'reintentando') return 'La transferencia ya se está reintentando; espera a que termine.';");

		const failed = buildTransferRows(
			{ 1: { active: false, phase: 'pull' } },
			[{ id: 1, project_name: 'Proyecto A' }],
			[],
			new Set(),
		);
		expect(failed[0].status).toBe('fallido');
	});

	function retryStartIsPresent(value: string): boolean {
		return value.includes("if (op === 'retry')");
	}
});

describe('24.5-GAP: the pill opens even with no transfers', () => {
	it('zero rows is an explained empty state, not a forced hidden panel', () => {
		const start = panelActions.indexOf('function renderTransferPanelState(');
		const end = panelActions.indexOf('transferStore.subscribe(renderTransferToastState);', start);
		const block = panelActions.slice(start, end);
		expect(block).toContain("empty.textContent = 'Sin transferencias en curso ni pendientes.'");
		expect(block).toContain("hint.textContent = 'Aquí aparecerán las subidas y bajadas cuando sincronices un proyecto.'");
		const emptyBranch = sliceBetween(block, 'if (rows.length === 0)', 'return;');
		expect(emptyBranch).toContain("panel.classList.toggle('hidden', !expanded)");
		expect(emptyBranch).not.toContain("panel.classList.add('hidden')");
		expect(emptyBranch).toContain('detail.hidden = !expanded');
	});

	it('the topbar control always has an accessible name', () => {
		const start = panelActions.indexOf('function syncTransferTopbarButton(');
		const end = panelActions.indexOf('function renderTransferPanelState(', start);
		const block = panelActions.slice(start, end);
		expect(block).toContain("label.textContent = 'Transferencias';");
	});
});

describe('24.5-GAP: no fake in-progress or failed transfers', () => {
	it('the per-project line only shows progress for a genuinely active attempt', () => {
		const blockStart = dashboardMod.indexOf('export function renderConnectionBlocksState(');
		const blockEnd = dashboardMod.indexOf('export async function loadServerDashboard(', blockStart);
		const block = dashboardMod.slice(blockStart, blockEnd);
		expect(block).toContain('if (isActivePhase) {');
		expect(block).not.toContain('if (st && (!st.initial || isActivePhase))');
	});

	it('inactive without current failure evidence is retired, never rendered as fallido', () => {
		expect(panelActions).toContain('function isCurrentAttemptFailure(entry, startedAt)');
		expect(panelActions).toContain("(resolvedStatus === 'fallido' && realFailure)");
		expect(panelActions).toContain('idle: true, resolvedStatus: resolvedStatus');
		expect(panelActions).toContain("if (st && st.idle === true) return { status: 'neutral', cause: '' };");
	});

	it('settling a clean attempt flushes completion callbacks before retiring it', () => {
		const start = panelActions.indexOf('async function settleTransfer(');
		const end = panelActions.indexOf('async function seedTransferPollingFromRemoteProjects', start);
		const block = panelActions.slice(start, end);
		expect(block).toContain('transferStore.flushCompletion(key)');
		expect(block).toContain("idle: true, resolvedStatus: 'completado'");
	});
});

describe('24.5-GAP: compact topbar pill, clear completed, honest cause', () => {
	it('the only pill is the topbar button; the floating box is a compact dropdown', () => {
		expect(html, 'falta la etiqueta compacta en la topbar').toContain('id="transfer-topbar-label"');
		expect(html, 'la pastilla debe ser el botón de la topbar').toContain('id="btn-transferencias"');
		expect(css, 'el panel debe anclarse bajo la topbar').toContain('top: 52px');
		expect(ruleBodies(css, '.transfer-panel').map(flat).join('\n'), 'no puede quedar la caja flotante inferior').not.toContain('bottom: 20px');
		expect(css, 'la pastilla interna queda oculta').toContain('.transfer-panel > .transfer-panel-pill { display: none; }');
	});

	it('completed transfers can be removed: row + state, no files, no endpoint', () => {
		const handler = sliceBetween(panelActions, '["act_136"', ']));');
		expect(handler).toContain("op === 'clear'");
		expect(handler).toContain('transferClearCompleted(id);');
		expect(panelActions).toContain('transferStore.clear(id);');
		expect(panelActions).toContain("clearBtn.dataset.op = 'clear'");
		// D-24.15-03 deliberately flips this pin: Eliminar is completado-only now.
		expect(panelActions).toContain("const renderClear = row.status === 'completado';");
		expect(handler).not.toContain('fetch(');
		expect(handler).not.toContain('api(');
	});

	it('failure cause comes from the real payload before the generic fallback', () => {
		expect(panelActions).toContain('transferFailureCause(this.state[id], actionResult)');
		expect(panelSource).toContain('statusPayloadCause(status) || actionResultCause(actionResult)');
	});
});

describe('transfer-panel direction is explicit, not colour-only (GAP UI-SPEC)', () => {
	it('no literal blue upload colour survives in the transfer UI', () => {
		// Plan 04 coloured uploads #3b82f6; the later, authoritative UI-SPEC
		// forbids blue because lilac/yellow already mean other things in EXTRA3.
		expect(css).not.toMatch(/#3b82f6/i);
		expect(app).not.toMatch(/#3b82f6/i);
		expect(panelActions).not.toMatch(/#3b82f6/i);
		expect(ruleBodies(css, '.progress-ring.is-push').map(flat).join('\n')).toBe('');
		expect(ruleBodies(css, '.conn-progress[data-direction="push"]').map(flat).join('\n')).toBe('');
		expect(ruleBodies(css, '.transfer-panel-row--subiendo').map(flat).join('\n')).toBe('');
		expect(ruleBodies(css, '.transfer-panel-row--push').map(flat).join('\n')).toBe('');
	});

	it('direction is carried by an arrow glyph plus the Spanish label', () => {
		expect(panelActions).toContain("if (direction === 'subiendo') return '↑ subiendo';");
		expect(panelActions).toContain("if (direction === 'bajando') return '↓ bajando';");
		expect(dashboardMod).toContain("const dirIcon = isPush ? '↑ ' : (isPull ? '↓ ' : '');");
		expect(panelActions).toContain("relevant.direction === 'subiendo' ? '↑ Subiendo'");
		expect(panelActions).toContain("relevant.direction === 'bajando' ? '↓ Bajando'");
	});

	it('soft directional hints reuse existing tokens; no new colour tokens', () => {
		const pushHint = ruleBodies(css, '.transfer-panel-row[data-direction="push"]').map(flat).join('\n');
		const pullHint = ruleBodies(css, '.transfer-panel-row[data-direction="pull"]').map(flat).join('\n');
		expect(pushHint).toContain('background: var(--accent-soft)');
		expect(pullHint).toContain('background: var(--warning-soft)');
		expect(css).not.toMatch(/--(?:upload|push|pull|transfer)[-a-z]*color/i);
	});
});
