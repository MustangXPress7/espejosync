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

const appSource = readFileSync(resolve(process.cwd(), 'web/static/app.js'), 'utf8');

function sliceBetween(source: string, startMarker: string, endMarker: string, from = 0): string {
	const start = source.indexOf(startMarker, from);
	if (start === -1) throw new Error(`Missing start marker: ${startMarker}`);
	const end = source.indexOf(endMarker, start + startMarker.length);
	if (end === -1) throw new Error(`Missing end marker after ${startMarker}: ${endMarker}`);
	return source.slice(start, end);
}

function makeTransferStore() {
	const resetSource = sliceBetween(appSource, 'function resetTransferAttempt', 'function hasCachedTransferConclusion');
	const transferStoreSource = sliceBetween(appSource, 'const transferStore = {', '// Toast subscriber');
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
