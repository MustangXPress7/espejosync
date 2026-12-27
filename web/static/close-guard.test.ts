// @vitest-environment jsdom
/**
 * Guardia de cierre con cancelación por transferencia (24.9-06, task 2).
 *
 * activeTransfersForClose / buildCloseGuardMessage / interruptTransfers /
 * requestAppClose se extraen del fuente real de web/static/app.js y se ejercitan
 * con dependencias inyectadas, sin tocar el servidor ni la red.
 *
 * Cubre: activas (subida/bajada reales con evidencia), negativas
 * (parked/applied/rejected/expired/completado/fallido/dismissed/idle/empty),
 * confirm+cancel, antes de cargar /api/app/close en el flujo de relocación.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const appSource = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
// 24.14-06 (etapa 1a): doRelocate moved from app.js to sync-actions.js.
const syncActionsSource = readFileSync(resolve(root, 'web/static/features/sync/sync-actions.js'), 'utf8');
// 24.14-05: the guard moved verbatim to close-guard.js; extraction and the
// listener wiring pins retarget there (same strength, no assertion dropped).
const guardSource = readFileSync(resolve(root, 'web/static/features/sync/close-guard.js'), 'utf8');

function sliceBetween(source: string, startMarker: string, endMarker: string, from = 0): string {
	const start = source.indexOf(startMarker, from);
	if (start === -1) throw new Error(`Missing start marker: ${startMarker}`);
	const end = source.indexOf(endMarker, start + startMarker.length);
	if (end === -1) return source.slice(start);
	return source.slice(start, end);
}

// Bloque de la guardia de cierre, tal como vive en close-guard.js (24.14-05).
// `window` está disponible en el entorno jsdom; las referencias a
// transferAborts / transferStore / cancelParkingEntry / showToast solo se
// invocan cuando el llamador las provee como dependencias (los fakes de
// prueba no las tocan). Los prefijos `export` se retiran para el eval.
const GUARD_START = '// ==== Guardia de cierre: transferencias activas con bytes en vuelo ====';
const GUARD_END = 'let closeGuardInstalled';

function extractGuard() {
	const block = sliceBetween(guardSource, GUARD_START, GUARD_END).replace(/^export\s+/gm, '');
	// 24.14-05: requestAppClose defaults reference the imported owners
	// (transferStore/transferAborts/ConfirmationModal/cancelParkingEntry/
	// showToast) when deps omits them; stub those bindings here so the
	// eval'd block resolves them (tests always pass their own deps fakes).
	// 24.17-07: close-guard.js now uses t() from i18n; provide a minimal ES mock.
	const t = (key: string, params: Record<string, unknown> = {}) => {
		const dict: Record<string, string> = {
			'sync.close_guard_message': 'Hay transferencias en curso. Si cierras, se intentará interrumpirlas. ¿Cerrar?',
			'sync.close_guard_message_counts': 'Hay {{up}} subida(s) y {{down}} bajada(s) en curso. Si cierras, se intentará interrumpirlas. ¿Cerrar?',
			'sync.close_guard_title': 'Cerrar con transferencias en curso',
			'sync.close_guard_confirm': 'Cerrar e interrumpir',
			'transfer.interrupt_failed': 'No se pudo interrumpir la transferencia; el servidor sigue ejecutándola.',
		};
		let out = dict[key] ?? key;
		for (const [k, v] of Object.entries(params)) out = out.replaceAll(`{{${k}}}`, String(v));
		return out;
	};
	return new Function(
		'transferStore', 'transferAborts', 'ConfirmationModal', 'cancelParkingEntry', 'showToast', 't', 'getLocale',
		`${block}\nreturn { activeTransfersForClose, buildCloseGuardMessage, interruptTransfers, requestAppClose };`,
	)({ state: {} }, new Map(), undefined, undefined, undefined, t, () => 'es');
}

const { activeTransfersForClose, buildCloseGuardMessage, interruptTransfers, requestAppClose } = extractGuard();

function makeState(entries: Record<string, unknown>): Record<string, unknown> {
	return entries;
}

describe('close-guard: activeTransfersForClose', () => {
	it('subida real con bytes es activa y bloquea el cierre', () => {
		const active = activeTransfersForClose(makeState({
			'1': { active: true, phase: 'push', bytes: 100, total: 200, project_name: 'Proyecto A' },
		}));
		expect(active).toHaveLength(1);
		expect(active[0].phase).toBe('push');
		expect(active[0].project_name).toBe('Proyecto A');
	});

	it('bajada real con bytes es activa y bloquea el cierre', () => {
		const active = activeTransfersForClose(makeState({
			'2': { active: true, phase: 'pull', bytes: 50, total: 100, project_name: 'Proyecto B' },
		}));
		expect(active).toHaveLength(1);
		expect(active[0].phase).toBe('pull');
	});

	it('fases upload y download también cuentan como bytes en vuelo', () => {
		const active = activeTransfersForClose(makeState({
			'3': { active: true, phase: 'upload', bytes: 10, source: 'sync' },
			'4': { active: true, phase: 'download', bytes: 10, source: 'bridge' },
		}));
		expect(active).toHaveLength(2);
		expect(active.map(t => t.phase).sort()).toEqual(['download', 'upload']);
	});

	it('push y pull del mismo proyecto producen dos entradas (una por transferencia)', () => {
		const active = activeTransfersForClose(makeState({
			'7|push|push|s1': { active: true, phase: 'push', bytes: 100, source: 'server_push', session_id: 's1', project_name: 'Proyecto M' },
			'7|pull|pull|s2': { active: true, phase: 'pull', bytes: 30, source: 'remote_pull', session_id: 's2', project_name: 'Proyecto M' },
		}));
		expect(active).toHaveLength(2);
		expect(active.map(t => t.session_id).sort()).toEqual(['s1', 's2']);
	});

	it('sawActive sin bytes aún cuenta como evidencia de transferencia en vuelo', () => {
		const active = activeTransfersForClose(makeState({
			'1': { active: true, phase: 'push', bytes: 0, total: 0, sawActive: true },
		}));
		expect(active).toHaveLength(1);
	});

	it('actionResult cuenta como evidencia de transferencia en vuelo', () => {
		const active = activeTransfersForClose(makeState({
			'1': { active: true, phase: 'pull', bytes: 0, total: 0, actionResult: { status: 200 } },
		}));
		expect(active).toHaveLength(1);
	});

	it('parked aunque active===true nunca bloquea el cierre', () => {
		const active = activeTransfersForClose(makeState({
			'1': { active: true, phase: 'push', bytes: 100, status: 'parked', parked: true },
		}));
		expect(active).toHaveLength(0);
	});

	it.each([
		'applied', 'rejected', 'expired', 'completado', 'fallido', 'dismissed', 'idle',
	])('estado %s nunca se cuenta como transferencia activa de bytes', (status) => {
		const active = activeTransfersForClose(makeState({
			'1': { active: true, phase: 'push', bytes: 100, status },
		}));
		expect(active).toHaveLength(0);
	});

	it('active===false nunca bloquea el cierre', () => {
		const active = activeTransfersForClose(makeState({
			'1': { active: false, phase: 'push', bytes: 100, total: 200 },
		}));
		expect(active).toHaveLength(0);
	});

	it('iniciando sin evidencia de bytes no bloquea el cierre', () => {
		const active = activeTransfersForClose(makeState({
			'1': { active: true, phase: null, bytes: 0, total: 0, status: 'iniciando' },
		}));
		expect(active).toHaveLength(0);
	});

	it('store vacío no bloquea el cierre', () => {
		expect(activeTransfersForClose({})).toHaveLength(0);
		expect(activeTransfersForClose(null as unknown as Record<string, unknown>)).toHaveLength(0);
	});
});

describe('close-guard: buildCloseGuardMessage', () => {
	it('copia en español por defecto', () => {
		expect(buildCloseGuardMessage([])).toBe('Hay transferencias en curso. Si cierras, se intentará interrumpirlas. ¿Cerrar?');
	});

	it('cuenta subidas y bajadas por separado', () => {
		const msg = buildCloseGuardMessage([
			{ phase: 'push', direction: 'subiendo' },
			{ phase: 'push', direction: 'subiendo' },
			{ phase: 'pull', direction: 'bajando' },
		]);
		expect(msg).toBe('Hay 2 subida(s) y 1 bajada(s) en curso. Si cierras, se intentará interrumpirlas. ¿Cerrar?');
	});
});

describe('close-guard: interruptTransfers', () => {
	beforeEach(() => {
		vi.restoreAllMocks();
	});

	it('aborta la petición en vuelo cuando hay abortTransfer', () => {
		const abortTransfer = vi.fn(() => true);
		const cancelParkingEntry = vi.fn();
		const showToast = vi.fn();
		const active = [{ id: '1', phase: 'push' }];
		interruptTransfers(active, { abortTransfer, cancelParkingEntry, showToast });
		expect(abortTransfer).toHaveBeenCalledWith('1');
		expect(cancelParkingEntry).not.toHaveBeenCalled();
		expect(showToast).not.toHaveBeenCalled();
	});

	it('cancela la entrada aparcada vía cancelParkingEntry', () => {
		const abortTransfer = vi.fn(() => false);
		const cancelParkingEntry = vi.fn();
		const showToast = vi.fn();
		const active = [{ id: '5', rpId: 5, source: 'inbox', parked: true }];
		interruptTransfers(active, { abortTransfer, cancelParkingEntry, showToast });
		expect(cancelParkingEntry).toHaveBeenCalledWith(5, 'inbox');
		expect(showToast).not.toHaveBeenCalled();
	});

	it('cuando no hay medio de interrupción avisa honestamente sin éxito', () => {
		const abortTransfer = vi.fn(() => false);
		const cancelParkingEntry = vi.fn();
		const showToast = vi.fn();
		const active = [{ id: '9', phase: 'pull', parked: false }];
		interruptTransfers(active, { abortTransfer, cancelParkingEntry, showToast });
		expect(showToast).toHaveBeenCalledWith(
			'No se pudo interrumpir la transferencia; el servidor sigue ejecutándola.',
			'warning',
		);
		expect(cancelParkingEntry).not.toHaveBeenCalled();
	});
});

describe('close-guard: requestAppClose', () => {
	let confirmShow: ReturnType<typeof vi.fn>;

	beforeEach(() => {
		confirmShow = vi.fn();
	});

	function deps(showResult: boolean, activeState: Record<string, unknown>) {
		return {
			state: activeState,
			ConfirmationModal: { show: confirmShow.mockResolvedValue(showResult) },
			interrupt: vi.fn(),
		};
	}

	it('sin transferencias activas permite cerrar sin mostrar el modal', async () => {
		const d = deps(true, {});
		const ok = await requestAppClose('¿Cerrar?', d);
		expect(ok).toBe(true);
		expect(confirmShow).not.toHaveBeenCalled();
		expect(d.interrupt).not.toHaveBeenCalled();
	});

	it('confirmar interrumpe las activas y permite cerrar', async () => {
		const interrupt = vi.fn();
		const d = { state: { '1': { active: true, phase: 'push', bytes: 10 } }, ConfirmationModal: { show: confirmShow.mockResolvedValue(true) }, interrupt };
		const ok = await requestAppClose('¿Cerrar?', d);
		expect(ok).toBe(true);
		expect(confirmShow).toHaveBeenCalledTimes(1);
		expect(interrupt).toHaveBeenCalled();
	});

	it('cancelar no cierra ni interrumpe ni muestra toast', async () => {
		const interrupt = vi.fn();
		const d = { state: { '1': { active: true, phase: 'pull', bytes: 10 } }, ConfirmationModal: { show: confirmShow.mockResolvedValue(false) }, interrupt };
		const ok = await requestAppClose('¿Cerrar?', d);
		expect(ok).toBe(false);
		expect(confirmShow).toHaveBeenCalledTimes(1);
		expect(interrupt).not.toHaveBeenCalled();
	});
});

describe('close-guard: cableado en close-guard.js + shell (24.14-05)', () => {
	it('beforeunload avisa y aborta cuando hay transferencias activas', () => {
		expect(guardSource).toContain("window.addEventListener('beforeunload'");
		expect(guardSource).toContain('e.returnValue = message');
		expect(guardSource).toContain('e.preventDefault()');
		expect(guardSource).toContain('activeTransfersForClose(transferStore.state).length');
	});

	it('pagehide es fallback de aborto de peticiones en vuelo', () => {
		expect(guardSource).toContain("window.addEventListener('pagehide'");
		expect(guardSource).toContain('guardCloseIntent()');
	});

	it('installCloseGuard instala ambos listeners idempotentemente y el shell lo invoca', () => {
		expect(guardSource).toContain('export function installCloseGuard()');
		expect(guardSource).toContain('if (closeGuardInstalled) return;');
		expect(appSource).toContain('installCloseGuard();');
	});

	it('closeApp queda solo en el módulo: sin window.closeApp en código productivo', () => {
		expect(guardSource).not.toContain('window.closeApp');
		expect(appSource).not.toContain('window.closeApp');
		expect(guardSource).toContain('function closeApp(');
	});

	it('doRelocate consulta la guardia de cierre antes de POST /api/app/close', () => {
		const doRelocate = sliceBetween(syncActionsSource, 'export async function doRelocate(location) {', '// pullNewRemoteProject');
		expect(doRelocate).toContain('requestAppClose(CLOSE_GUARD_MESSAGE');
		expect(syncActionsSource).toContain("import { CLOSE_GUARD_MESSAGE, requestAppClose } from './close-guard.js';");
		expect(doRelocate).toContain('if (!mayClose) return;');
		expect(doRelocate).toContain("await apiRaw('/api/app/close', { method: 'POST', body: '{}' })");
	});

	it('no se añade endpoint ni ruta nueva: /api/app/close y /api/parking/cancel ya existían', () => {
		expect(syncActionsSource).toContain("'/api/app/close'");
	});
});
