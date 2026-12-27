// @vitest-environment jsdom
/**
 * RED test for 24.9-03 Task 2: transferStore compound keying.
 *
 * transferStore.state entries accept additive source/direction/session_id/etc.
 * alongside the legacy String(rpId) key. When detailed id/source/direction/
 * session_id are available, rows are keyed by those so one row per transfer
 * coexists with the legacy rpId row; bytes are never summed across rows.
 *
 * Target behaviour (missing → RED): startPolling carrying source/direction/
 * session_id keys the row by id|source|direction|session_id instead of only
 * String(rpId).
 */
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { t } from '../../lib/i18n.js';

const appSource = readFileSync(resolve(process.cwd(), 'web/static/app.js'), 'utf8');
const panelSource = readFileSync(resolve(process.cwd(), 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');

function sliceBetween(source: string, startMarker: string, endMarker: string, from = 0): string {
	const start = source.indexOf(startMarker, from);
	if (start === -1) throw new Error(`Missing start marker: ${startMarker}`);
	const end = source.indexOf(endMarker, start + startMarker.length);
	if (end === -1) throw new Error(`Missing end marker after ${startMarker}: ${endMarker}`);
	return source.slice(start, end);
}

function makeTransferStore() {
	const resetSource = sliceBetween(panelSource, 'function resetTransferAttempt', 'function hasCachedTransferConclusion');
	const transferStoreSource = sliceBetween(panelSource, 'const transferStore = {', '// Toast subscriber');
	const transferActionResults: Record<string, unknown> = {};
	const transferActivityCache: Record<string, unknown[]> = {};
	const transferActivityLoaded = new Set<string>();
	const factory = new Function(
		'setInterval',
		'clearInterval',
		'transferActionResults',
		'transferActivityCache',
		'transferActivityLoaded',
		`${resetSource}\n${transferStoreSource}\nreturn transferStore;`,
	);
	return factory(
		() => 1,
		() => {},
		transferActionResults,
		transferActivityCache,
		transferActivityLoaded,
	) as {
		state: Record<string, Record<string, unknown>>;
		startPolling: (id: number, phase: string | null, source?: string, direction?: string, sessionID?: string) => void;
	};
}

describe('transferStore compound keying (24.9-03)', () => {
	it('startPolling with detailed source/direction/session_id keys by compound key', () => {
		const store = makeTransferStore();
		store.startPolling(1, 'push', 'server_push', 'upload', 's1');
		// One row per transfer: compound key coexists with legacy rpId row.
		expect(store.state['1|server_push|upload|s1']).toBeDefined();
		expect(store.state['1|server_push|upload|s1'].phase).toBe('push');
		expect(store.state['1|server_push|upload|s1'].source).toBe('server_push');
		expect(store.state['1|server_push|upload|s1'].direction).toBe('upload');
		expect(store.state['1|server_push|upload|s1'].session_id).toBe('s1');
	});

	it('startPolling without detailed info keeps legacy String(rpId) key', () => {
		const store = makeTransferStore();
		store.startPolling(1, 'pull');
		expect(store.state['1']).toBeDefined();
		expect(store.state['1'].phase).toBe('pull');
		expect(store.state['1'].source).toBeUndefined();
	});

	it('legacy rpId row and detailed compound row for the same project coexist; bytes not summed', () => {
		const store = makeTransferStore();
		store.startPolling(1, 'push');   // legacy String(rpId) row
		store.startPolling(1, 'push', 'server_push', 'upload', 's1'); // compound row
		(store.state['1'] as Record<string, unknown>).bytes = 100;
		(store.state['1|server_push|upload|s1'] as Record<string, unknown>).bytes = 50;
		const keys = Object.keys(store.state).filter(k => k.startsWith('1'));
		expect(keys).toContain('1');
		expect(keys).toContain('1|server_push|upload|s1');
		// Bytes are per-row, never summed across rows.
		expect(Number(store.state['1'].bytes)).toBe(100);
		expect(Number(store.state['1|server_push|upload|s1'].bytes)).toBe(50);
	});
});

describe('transferStore cancelTransfer / interruptTransfers on compound keys (WR-02/IN-01)', () => {
	// cancelTransfer calls the *global* cancelParkingEntry / renderTransferPanelState
	// (factory scope), not deps.cancelParkingEntry; interruptTransfers uses deps.*.
	// Thread the test impls as factory arguments so cancelTransfer's global calls are
	// observable.
	function makeTransferActions(impls: {
		cancelParkingEntry: (id: number, source: string) => void;
		renderTransferPanelState: (state: unknown) => void;
		showToast: (msg: string, kind: string) => void;
		abortTransfer: () => boolean;
		transferAborts: Map<string, unknown>;
	}) {
		const appSource = readFileSync(resolve(process.cwd(), 'web/static/app.js'), 'utf8');
		const panelSource = readFileSync(resolve(process.cwd(), 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
		const resetSource = sliceBetween(panelSource, 'function resetTransferAttempt', 'function hasCachedTransferConclusion');
		const transferStoreSource = sliceBetween(panelSource, 'const transferStore = {', '// Toast subscriber');
		const cancelSource = sliceBetween(panelSource, 'function cancelTransfer(key) {', 'function setTransferBar(');
		const guardSource = readFileSync(resolve(process.cwd(), 'web/static/features/sync/close-guard.js'), 'utf8');
		const interruptSource = sliceBetween(guardSource, 'function interruptTransfers(active, deps) {', '// Pide confirmación al usuario').replace(/^export\s+/m, '');
		const factory = new Function(
			'setInterval',
			'clearInterval',
			'transferActionResults',
			'transferActivityCache',
			'transferActivityLoaded',
			'transferAborts',
			'cancelParkingEntry',
			'renderTransferPanelState',
			'showToast',
			'abortTransfer',
			't',
			`${resetSource}\n${transferStoreSource}\n${cancelSource}\n${interruptSource}\nreturn {cancelTransfer, interruptTransfers, transferStore};`,
		);
		return factory(
			() => 1,
			() => {},
			{},
			{},
			new Set(),
			impls.transferAborts,
			impls.cancelParkingEntry,
			impls.renderTransferPanelState,
			impls.showToast,
			impls.abortTransfer,
			t,
			impls.abortTransfer,
		) as {
			cancelTransfer: (key: string, deps: { showToast?: () => void }) => void;
			interruptTransfers: (active: Array<{ id: string | number; parked: boolean; rpId?: number; source?: string }>, deps: {
				abortTransfer?: () => boolean;
				cancelParkingEntry?: (id: number, source: string) => void;
				showToast?: (msg: string, kind: string) => void;
			}) => void;
			transferStore: { state: Record<string, Record<string, unknown>> };
		};
	}

	function baseImpls() {
		return {
			cancelParkingEntry: vi.fn(),
			renderTransferPanelState: () => {},
			showToast: vi.fn(),
			abortTransfer: () => false,
			transferAborts: new Map<string, unknown>(),
		};
	}

	it('cancelTransfer finds a compound-keyed entry via row.id (full store key), not row.rpId', () => {
		const impls = baseImpls();
		const { cancelTransfer, transferStore } = makeTransferActions(impls);
		transferStore.startPolling(7, 'pull', 'bridge', 'download', 's9');
		const key = '7|bridge|download|s9';
		expect(transferStore.state[key]).toBeDefined();
		expect(transferStore.state[key]!.rpId).toBe(7);   // IN-01: rpId stored on entry
		(transferStore.state[key] as Record<string, unknown>).parked = true;
		cancelTransfer(key);
		// Compound key resolves to its stored rpId and cancels the parking entry.
		expect(impls.cancelParkingEntry).toHaveBeenCalledWith(7, 'bridge');
		expect(impls.showToast).not.toHaveBeenCalled();
	});

	it('cancelTransfer on an unknown compound key reports not found, no garbage parking call', () => {
		const impls = baseImpls();
		const { cancelTransfer, transferStore } = makeTransferActions(impls);
		transferStore.startPolling(7, 'pull', 'bridge', 'download', 's9');
		cancelTransfer('9|bridge|pull|s9');
		expect(impls.cancelParkingEntry).not.toHaveBeenCalled();
		expect(impls.showToast).toHaveBeenCalledWith(t('transfer.not_found'), 'error');
	});

	it('interruptTransfers resolves the parking id from the stored entry (rpId), not t.rpId/key', () => {
		const impls = baseImpls();
		const { interruptTransfers, transferStore } = makeTransferActions(impls);
		transferStore.startPolling(7, 'pull', 'bridge', 'download', 's9');
		interruptTransfers(
			[{ id: '7|bridge|download|s9', parked: true, rpId: undefined as unknown as number, source: 'bridge' }],
			{ abortTransfer: impls.abortTransfer, cancelParkingEntry: impls.cancelParkingEntry, showToast: impls.showToast } as never,
		);
		// Parking id resolved from the stored entry's rpId (7), not from the compound key.
		expect(impls.cancelParkingEntry).toHaveBeenCalledWith(7, 'bridge');
		expect(impls.showToast).not.toHaveBeenCalled();
	});

	it('interruptTransfers with no resolvable rpId does not call cancelParkingEntry and warns honestly', () => {
		const impls = baseImpls();
		const { interruptTransfers } = makeTransferActions(impls);
		interruptTransfers(
			[{ id: '7|bridge|download|s9', parked: true, source: 'bridge' }],
			{ abortTransfer: impls.abortTransfer, cancelParkingEntry: impls.cancelParkingEntry, showToast: impls.showToast } as never,
		);
		expect(impls.cancelParkingEntry).not.toHaveBeenCalled();
		expect(impls.showToast).toHaveBeenCalledWith(t('transfer.interrupt_failed'), 'warning');
	});
});
