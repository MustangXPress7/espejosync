// @vitest-environment jsdom
// api(): `timeout: 0` disables the timer; positive timeouts arm it; default
// uses API_TIMEOUT_MS. `clearTimeout` only runs when a timer was armed.
import { describe, it, expect, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const appSource = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');

function extractFunction(source: string, name: string): string {
    const startMarker = `function ${name}(`;
    const start = source.indexOf(startMarker);
    if (start === -1) throw new Error(`Missing function ${name}`);
    const asyncStart = source.lastIndexOf('async ', start);
    const actualStart = asyncStart === start - 6 ? asyncStart : start;
    const rest = source.slice(start);
    const close = rest.indexOf('\n}');
    if (close === -1) throw new Error(`Missing function-level close for ${name}`);
    return source.slice(actualStart, start + close + 2);
}

function makeApi() {
    const scheduled: Array<{ ms: number; fn: () => void }> = [];
    let cleared = 0;
    const setTimeoutStub = vi.fn((fn: () => void, ms: number) => { scheduled.push({ ms, fn }); return scheduled.length; });
    const clearTimeoutStub = vi.fn(() => { cleared++; });
    const fetchStub = vi.fn(async () => ({ status: 200 } as unknown as Response));
    const api = new Function(
        'setTimeout', 'clearTimeout', 'fetch', 'window', 'API_TIMEOUT_MS',
        `${extractFunction(appSource, 'api')}; return api;`,
    )(setTimeoutStub, clearTimeoutStub, fetchStub, { location: { href: '' } }, 30000) as (url: string, opts?: Record<string, unknown>) => Promise<unknown>;
    return { api, scheduled, setTimeoutStub, clearTimeoutStub, fetchStub, clearedRef: () => cleared };
}

describe('api timeout contract (Bug 7 + long transfers + invites)', () => {
    it('timeout: 0 disables the timer — no immediate abort', async () => {
        const ctx = makeApi();
        await ctx.api('/api/remote-projects/push?id=1', { method: 'POST', timeout: 0 });
        expect(ctx.setTimeoutStub).not.toHaveBeenCalled();
        expect(ctx.clearTimeoutStub).not.toHaveBeenCalled();
    });

    it('positive timeout arms a timer and clears it after response', async () => {
        const ctx = makeApi();
        await ctx.api('/api/projects/members', { method: 'POST', timeout: 30000 });
        expect(ctx.setTimeoutStub).toHaveBeenCalledOnce();
        expect(ctx.setTimeoutStub.mock.calls[0][1]).toBe(30000);
        expect(ctx.clearTimeoutStub).toHaveBeenCalledOnce();
    });

    it('default uses API_TIMEOUT_MS', async () => {
        const ctx = makeApi();
        await ctx.api('/api/x');
        expect(ctx.setTimeoutStub.mock.calls[0][1]).toBe(30000);
    });

    it('abort timer when armed would abort; when disabled it can never fire', async () => {
        const ctx = makeApi();
        const p = ctx.api('/api/remote-projects/push?id=1', { timeout: 0 });
        // Nothing scheduled; no abort can fire.
        expect(ctx.scheduled.length).toBe(0);
        await p;
    });
});
