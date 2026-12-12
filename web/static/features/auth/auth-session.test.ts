// @vitest-environment jsdom
/**
 * D-24.10-04: auth/session helpers moved out of app.js into this module
 * (updateUserDisplay relocated here from app-modals.js). These tests pin
 * the extracted contracts directly against the module, with state and
 * services crossing via the same deps bag app.js builds in authDeps():
 *
 * - checkAuth: legacy contract preserved EXACTLY (T-24.10-04) — seeds the
 *   optimistic operator user, repaints synchronously, loads the profile
 *   with same-origin credentials and returns true synchronously. The boot
 *   gate decision is the caller's /api/status unlock check in app.js
 *   init(), not checkAuth; a failed/absent profile simply keeps the
 *   optimistic user. Do not "fix" this into a gate without a plan change.
 * - logout: defers to app.js lock() (POST /api/gate/lock, stored user
 *   removed, currentUser nulled, /gate redirect — untouched there) and
 *   fails loudly without it instead of silently leaving the session.
 * - getAuthHeader: empty object — UI auth is the espejosync_gate cookie.
 * - updateUserDisplay: topbar/mobile painting (relocated from
 *   app-modals.test.ts in this plan, assertions unchanged).
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { checkAuth, logout, getAuthHeader, updateUserDisplay } from './auth-session.js';

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

// Drain the fetch -> json -> adopt microtask chain (two macrotask turns
// for margin; callbacks are microtasks, so one turn already suffices).
async function flushChain() {
    await flush();
    await flush();
}

type FakeUser = { id?: number; username?: string; display_name?: string } | null;

function makeDisplayDeps(user: FakeUser) {
    return { getCurrentUser: () => user };
}

function makeCheckAuthDeps() {
    const setCurrentUser = vi.fn();
    const paint = vi.fn();
    return { deps: { setCurrentUser, updateUserDisplay: paint }, setCurrentUser, paint };
}

beforeEach(() => {
    document.body.innerHTML = `
        <div class="user-avatar" id="user-avatar">?</div>
        <span id="user-name">---</span>
        <div class="user-avatar" id="mobile-user-avatar">?</div>`;
});

afterEach(() => {
    vi.unstubAllGlobals();
});

describe('getAuthHeader', () => {
    it('returns an empty header object (UI auth is the same-origin cookie)', () => {
        expect(getAuthHeader()).toEqual({});
    });
});

describe('logout', () => {
    it('defers to lock() exactly once — lock() is the session-clearing primitive in app.js', () => {
        const lock = vi.fn();

        const result = logout({ lock });

        expect(lock).toHaveBeenCalledTimes(1);
        // Legacy fire-and-forget: logout() discards lock()'s promise.
        expect(result).toBeUndefined();
    });

    it('fails loudly without a lock in the bag instead of leaving the session alive', () => {
        expect(() => logout({})).toThrow();
        expect(() => logout()).toThrow();
    });
});

describe('checkAuth', () => {
    it('seeds the optimistic user and repaints synchronously, fetches the profile same-origin, returns true', async () => {
        const fetchMock = vi.fn(async () => ({
            ok: true,
            json: async () => ({ id: 7, username: 'ada', display_name: 'Ada L.' }),
        }));
        vi.stubGlobal('fetch', fetchMock);
        const { deps, setCurrentUser, paint } = makeCheckAuthDeps();

        const result = checkAuth(deps);

        // Synchronous legacy contract, before any promise settles.
        expect(result).toBe(true);
        expect(setCurrentUser).toHaveBeenCalledTimes(1);
        expect(setCurrentUser).toHaveBeenCalledWith({ id: 1, username: 'Operador' });
        expect(paint).toHaveBeenCalledTimes(1);
        expect(fetchMock).toHaveBeenCalledWith('/api/user/profile', { credentials: 'same-origin' });

        await flushChain();

        // The fetched profile replaces the optimistic user and repaints.
        expect(setCurrentUser).toHaveBeenCalledTimes(2);
        expect(setCurrentUser).toHaveBeenLastCalledWith({ id: 7, username: 'ada', display_name: 'Ada L.' });
        expect(paint).toHaveBeenCalledTimes(2);
    });

    it('falls back display_name -> visible_name -> username when adopting the profile', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => ({
            ok: true,
            json: async () => ({ id: 9, username: 'beto', visible_name: 'Beto V.' }),
        })));
        const first = makeCheckAuthDeps();
        checkAuth(first.deps);
        await flushChain();
        expect(first.setCurrentUser).toHaveBeenLastCalledWith({ id: 9, username: 'beto', display_name: 'Beto V.' });

        vi.stubGlobal('fetch', vi.fn(async () => ({
            ok: true,
            json: async () => ({ id: 10, username: 'cora' }),
        })));
        const second = makeCheckAuthDeps();
        checkAuth(second.deps);
        await flushChain();
        expect(second.setCurrentUser).toHaveBeenLastCalledWith({ id: 10, username: 'cora', display_name: 'cora' });
    });

    it('unauthenticated profile (non-ok response): keeps the optimistic user, still returns true, never throws', async () => {
        const fetchMock = vi.fn(async () => ({
            ok: false,
            json: async () => { throw new Error('json must not be read on a non-ok response'); },
        }));
        vi.stubGlobal('fetch', fetchMock);
        const { deps, setCurrentUser, paint } = makeCheckAuthDeps();

        expect(checkAuth(deps)).toBe(true);
        await flushChain();

        expect(setCurrentUser).toHaveBeenCalledTimes(1);
        expect(setCurrentUser).toHaveBeenCalledWith({ id: 1, username: 'Operador' });
        expect(paint).toHaveBeenCalledTimes(1);
    });

    it('profile without an id is not adopted', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => ({
            ok: true,
            json: async () => ({ username: 'sin-id' }),
        })));
        const { deps, setCurrentUser, paint } = makeCheckAuthDeps();

        expect(checkAuth(deps)).toBe(true);
        await flushChain();

        expect(setCurrentUser).toHaveBeenCalledTimes(1);
        expect(paint).toHaveBeenCalledTimes(1);
    });

    it('WR-03: a partial bag fails fast before seeding, painting or fetching', () => {
        const fetchMock = vi.fn(async () => ({ ok: true, json: async () => ({}) }));
        vi.stubGlobal('fetch', fetchMock);
        const setCurrentUser = vi.fn();

        expect(() => checkAuth({ setCurrentUser })).toThrow(TypeError);
        expect(() => checkAuth({ updateUserDisplay: vi.fn() })).toThrow(TypeError);
        expect(() => checkAuth()).toThrow(TypeError);

        expect(setCurrentUser).not.toHaveBeenCalled();
        expect(fetchMock).not.toHaveBeenCalled();
    });

    it('a rejected profile fetch is swallowed (optimistic user kept, no unhandled rejection)', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => { throw new Error('network down'); }));
        const { deps, setCurrentUser, paint } = makeCheckAuthDeps();

        expect(checkAuth(deps)).toBe(true);
        await flushChain();

        expect(setCurrentUser).toHaveBeenCalledTimes(1);
        expect(paint).toHaveBeenCalledTimes(1);
    });
});

describe('updateUserDisplay', () => {
    it('paints avatar initial, visible name and the mobile avatar from the current user', () => {
        updateUserDisplay(makeDisplayDeps({ id: 1, username: 'ada', display_name: 'Ada L.' }));

        expect((document.getElementById('user-avatar') as HTMLElement).textContent).toBe('A');
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('Ada L.');
        expect((document.getElementById('mobile-user-avatar') as HTMLElement).textContent).toBe('A');
    });

    it('falls back to username (uppercased initial) without a display name', () => {
        updateUserDisplay(makeDisplayDeps({ username: 'beto' }));

        expect((document.getElementById('user-avatar') as HTMLElement).textContent).toBe('B');
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('beto');
    });

    it('leaves the topbar text untouched without a current user, still syncing the mobile avatar', () => {
        (document.getElementById('user-avatar') as HTMLElement).textContent = 'Z';

        updateUserDisplay(makeDisplayDeps(null));

        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('---');
        expect((document.getElementById('mobile-user-avatar') as HTMLElement).textContent).toBe('Z');
    });
});
