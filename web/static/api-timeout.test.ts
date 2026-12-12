// @vitest-environment jsdom
// apiRaw (core/api.ts, transplanted from the former app.js local api in
// 24.14-01): `timeout: 0` disables the timer; positive timeouts arm it;
// default is 30 s. `clearTimeout` only runs when a timer was armed.
// 401 redirects to /gate and throws; an external signal is chained.
import { describe, it, expect, vi, afterEach } from 'vitest';
import { apiRaw } from './core/api.js';

const realFetch = globalThis.fetch;
const realSetTimeout = globalThis.setTimeout;
const realClearTimeout = globalThis.clearTimeout;

function stubGlobals(status = 200) {
	const scheduled: Array<{ ms: number; fn: () => void }> = [];
	let cleared = 0;
	const setTimeoutStub = vi.fn((fn: () => void, ms: number) => {
		scheduled.push({ ms, fn });
		return scheduled.length as unknown as ReturnType<typeof setTimeout>;
	});
	const clearTimeoutStub = vi.fn(() => { cleared++; });
	const fetchStub = vi.fn(async () => ({ status } as unknown as Response));
	globalThis.setTimeout = setTimeoutStub as unknown as typeof setTimeout;
	globalThis.clearTimeout = clearTimeoutStub as unknown as typeof clearTimeout;
	globalThis.fetch = fetchStub as unknown as typeof fetch;
	return { scheduled, setTimeoutStub, clearTimeoutStub, fetchStub, clearedRef: () => cleared };
}

afterEach(() => {
	globalThis.fetch = realFetch;
	globalThis.setTimeout = realSetTimeout;
	globalThis.clearTimeout = realClearTimeout;
	vi.restoreAllMocks();
});

describe('apiRaw timeout contract (24.14-01 retarget)', () => {
	it('timeout: 0 disables the timer — no immediate abort', async () => {
		const ctx = stubGlobals();
		await apiRaw('/api/remote-projects/push?id=1', { method: 'POST', timeout: 0 });
		expect(ctx.setTimeoutStub).not.toHaveBeenCalled();
		expect(ctx.clearTimeoutStub).not.toHaveBeenCalled();
	});

	it('positive timeout arms a timer and clears it after response', async () => {
		const ctx = stubGlobals();
		await apiRaw('/api/projects/members', { method: 'POST', timeout: 30000 });
		expect(ctx.setTimeoutStub).toHaveBeenCalledOnce();
		expect(ctx.setTimeoutStub.mock.calls[0][1]).toBe(30000);
		expect(ctx.clearTimeoutStub).toHaveBeenCalledOnce();
	});

	it('default uses 30000 ms', async () => {
		const ctx = stubGlobals();
		await apiRaw('/api/x');
		expect(ctx.setTimeoutStub.mock.calls[0][1]).toBe(30000);
	});

	it('abort timer when armed would abort; when disabled it can never fire', async () => {
		const ctx = stubGlobals();
		const p = apiRaw('/api/remote-projects/push?id=1', { timeout: 0 });
		expect(ctx.scheduled.length).toBe(0);
		await p;
	});

	it('401 redirects to /gate and throws «Sesión expirada.»', async () => {
		stubGlobals(401);
		// jsdom does not navigate on href assignment; observe the assignment
		// through a plain location stand-in (configurable in jsdom).
		const fakeLocation = { href: '' };
		Object.defineProperty(window, 'location', { value: fakeLocation, configurable: true });
		await expect(apiRaw('/api/x')).rejects.toThrow('Sesión expirada.');
		expect(fakeLocation.href).toBe('/gate');
	});

	it('chains an external AbortSignal onto the internal controller', async () => {
		const ctx = stubGlobals();
		const external = new AbortController();
		external.abort();
		await apiRaw('/api/x', { signal: external.signal, timeout: 0 });
		const passedSignal = (ctx.fetchStub.mock.calls[0][1] as RequestInit).signal as AbortSignal;
		expect(passedSignal.aborted).toBe(true);
	});
});
