/**
 * Pending-shares store — the single source of pending-invitation truth.
 *
 * 22.10-03 (F-13/F-14, D-09..D-12): subscribers re-render from this array on
 * every data arrival (same shape as the transferStore.subscribe precedent);
 * the old hash anti-flicker is retired so no double source of pending truth
 * remains.
 *
 * 22.12-04 (tracer, D-03 retargeted): publish ONLY on deep change. The
 * dashboard poll re-fetches /api/network/shares every 10s and every repaint
 * re-renders the Conexiones pending block; without the gate below, identical
 * polls tore down and rebuilt the same DOM nodes (F-UAT-18 flicker). Now an
 * identical poll is a no-op: zero re-render, zero toast. First poll always
 * publishes (baseline paint); transient fetch errors never reach setShares,
 * so the last-known list is kept and never blanked (transferStore posture).
 *
 * Living here (not inline in app.js) so the gate is unit-testable under
 * vitest without booting the 9000-line SPA: this module is pure logic, zero
 * DOM, zero imports. app.js imports the singleton; esbuild inlines the copy
 * into dist/app.js (no new entry, no second singleton at runtime).
 */

function stableShareFields(s) {
	const share = s || {};
	return {
		id: share.id,
		status: share.status,
		project_name: share.project_name || '',
		from_name: share.from_name || '',
		folder_path: share.folder_path || '',
	};
}

/**
 * Stable canonical key for a pending-shares payload. Order-insensitive
 * (sorted by id) and identity-insensitive (fresh objects, same content):
 * only content that reaches the render counts.
 */
export function canonicalSharesKey(pending) {
	const list = Array.isArray(pending) ? pending : [];
	const rows = list.map(stableShareFields).sort((a, b) => {
		const ai = Number(a.id);
		const bi = Number(b.id);
		if (!Number.isNaN(ai) && !Number.isNaN(bi)) return ai - bi;
		return String(a.id) < String(b.id) ? -1 : 1;
	});
	return JSON.stringify(rows);
}

export function sharesEqual(a, b) {
	return canonicalSharesKey(a) === canonicalSharesKey(b);
}

export const pendingSharesStore = {
	state: [], // pending shares from GET /api/network/shares
	subscribers: [],
	seenIds: new Set(), // share ids already notified (badge/toast fired)
	primed: false, // first poll is the baseline: no badge, no toast
	_lastKey: null, // canonical key of the last PUBLISHED payload
	subscribe(fn) {
		if (typeof fn === 'function' && !this.subscribers.includes(fn)) this.subscribers.push(fn);
	},
	/**
	 * Publish only when the fetched state differs from the last published
	 * one. Returns true when subscribers ran, false when the poll was
	 * identical and correctly swallowed.
	 */
	setShares(pending) {
		const key = canonicalSharesKey(pending);
		if (key === this._lastKey) return false;
		this._lastKey = key;
		this.state = pending || [];
		this.subscribers.forEach((fn) => fn(this.state));
		return true;
	},
};
