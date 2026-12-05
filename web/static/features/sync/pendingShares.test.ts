/**
 * 22.12-04 (tracer, D-03 retargeted): incoming store-stability contract.
 *
 * The Conexiones pending block re-renders from pendingSharesStore on every
 * publication. The 10s dashboard poll re-fetches identical payloads most of
 * the time; without a deep-compare gate each identical poll tore down and
 * rebuilt the same nodes (F-UAT-18 flicker). These tests lock the gate:
 * identical polls publish nothing (zero re-render, zero toast), the first
 * poll is the baseline paint, and only real content changes re-publish.
 *
 * Pure-logic module under test (zero DOM, zero imports) so the node
 * environment needs no mocks.
 */

import { describe, it, expect, beforeEach, vi } from 'vitest';
import { pendingSharesStore, sharesEqual, canonicalSharesKey } from './shares-store.js';

function resetStore() {
	pendingSharesStore.state = [];
	pendingSharesStore.subscribers.length = 0;
	pendingSharesStore.seenIds.clear();
	pendingSharesStore.primed = false;
	(pendingSharesStore as any)._lastKey = null;
}

const shareA = { id: 1, status: 'pending', project_name: 'Docu', from_name: 'Maria', folder_path: '/docu' };
const shareB = { id: 2, status: 'pending', project_name: 'Video', from_name: 'Joan', folder_path: '/video' };

describe('pendingShares deep-compare publish gate', () => {
	beforeEach(resetStore);

	it('first poll is the baseline: publishes once so the list paints', () => {
		const render = vi.fn();
		pendingSharesStore.subscribe(render);
		const published = pendingSharesStore.setShares([shareA]);
		expect(published).toBe(true);
		expect(render).toHaveBeenCalledTimes(1);
		expect(render).toHaveBeenCalledWith([shareA]);
	});

	it('identical polls (reordered, fresh object identities) publish nothing', () => {
		const render = vi.fn();
		pendingSharesStore.subscribe(render);
		expect(pendingSharesStore.setShares([shareA, shareB])).toBe(true);
		expect(render).toHaveBeenCalledTimes(1);
		// Same content, different order, brand-new objects — the wire shape
		// of a repeated 10s poll.
		const repoll = [
			{ id: 2, status: 'pending', project_name: 'Video', from_name: 'Joan', folder_path: '/video' },
			{ id: 1, status: 'pending', project_name: 'Docu', from_name: 'Maria', folder_path: '/docu' },
		];
		expect(pendingSharesStore.setShares(repoll)).toBe(false);
		expect(render).toHaveBeenCalledTimes(1);
	});

	it('a real arrival re-publishes exactly once', () => {
		const render = vi.fn();
		pendingSharesStore.subscribe(render);
		pendingSharesStore.setShares([shareA]);
		const arrival = { id: 3, status: 'pending', project_name: 'Audio', from_name: 'Pau', folder_path: '/audio' };
		expect(pendingSharesStore.setShares([shareA, arrival])).toBe(true);
		expect(render).toHaveBeenCalledTimes(2);
		expect(pendingSharesStore.state).toHaveLength(2);
	});

	it('a withdrawal (accept/reject shrinking the list) re-publishes', () => {
		const render = vi.fn();
		pendingSharesStore.subscribe(render);
		pendingSharesStore.setShares([shareA, shareB]);
		expect(pendingSharesStore.setShares([shareA])).toBe(true);
		expect(render).toHaveBeenCalledTimes(2);
	});

	it('a field change on an existing share re-publishes', () => {
		const render = vi.fn();
		pendingSharesStore.subscribe(render);
		pendingSharesStore.setShares([shareA]);
		expect(
			pendingSharesStore.setShares([{ ...shareA, project_name: 'Docu v2' }]),
		).toBe(true);
		expect(render).toHaveBeenCalledTimes(2);
	});

	it('transient fetch errors keep last-known state: no publish, no blank', () => {
		const render = vi.fn();
		pendingSharesStore.subscribe(render);
		pendingSharesStore.setShares([shareA]);
		// The poller catch-path never calls setShares: the store keeps its
		// state and subscribers never see an emptied list.
		expect(pendingSharesStore.state).toEqual([shareA]);
		expect(render).toHaveBeenCalledTimes(1);
	});

	it('empty-to-empty polls stay silent after the baseline', () => {
		const render = vi.fn();
		pendingSharesStore.subscribe(render);
		expect(pendingSharesStore.setShares([])).toBe(true);
		expect(pendingSharesStore.setShares([])).toBe(false);
		expect(pendingSharesStore.setShares(null as any)).toBe(false);
		expect(render).toHaveBeenCalledTimes(1);
	});
});

describe('sharesEqual canonicalization', () => {
	it('ignores order and object identity', () => {
		expect(sharesEqual([shareA, shareB], [shareB, shareA])).toBe(true);
		expect(
			sharesEqual([shareA], [{ ...shareA }]),
		).toBe(true);
	});

	it('detects content differences', () => {
		expect(sharesEqual([shareA], [shareB])).toBe(false);
		expect(sharesEqual([shareA], [])).toBe(false);
		expect(sharesEqual(null as any, [])).toBe(true);
	});

	it('canonical key is a stable string', () => {
		expect(typeof canonicalSharesKey([shareB, shareA])).toBe('string');
		expect(canonicalSharesKey([shareB, shareA])).toBe(canonicalSharesKey([shareA, shareB]));
	});
});
