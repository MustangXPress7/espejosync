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
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// IN-01 (24.13 review): resolve the repo root from this file's own
// location (web/static/features/auth/ up four levels), not the launch
// cwd, so the gate runs standalone from any directory.
const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../../..');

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
    // IN-03 (24.10 review): stateful fake mirroring app.js authDeps() —
    // setCurrentUser really stores the user and the paint callback reads it
    // back, recording what it observed. This pins the set-before-paint
    // ordering (optimistic seed painted synchronously; adopted profile
    // painted after the fetch) instead of only counting calls.
    let currentUser: FakeUser = null;
    const painted: FakeUser[] = [];
    const setCurrentUser = vi.fn((user: Exclude<FakeUser, null>) => { currentUser = user; });
    const paint = vi.fn(() => { painted.push(currentUser ? { ...currentUser } : null); });
    const deps = { setCurrentUser, updateUserDisplay: paint };
    return { deps, setCurrentUser, paint, painted, getCurrentUser: () => currentUser };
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
    it('returns a fresh empty header even with a gate cookie / stored token present (UI auth is the same-origin cookie)', () => {
        // IN-03: not a restatement of the one-line body — pins that no
        // Authorization-style header is ever derived from stored state or
        // from the gate cookie itself; same-origin credentials carry auth.
        document.cookie = 'espejosync_gate=test-token';
        localStorage.setItem('token', 'stored-token');

        const header = getAuthHeader();

        expect(header).toEqual({});
        expect(Object.keys(header)).toHaveLength(0);
        expect(getAuthHeader()).not.toBe(header);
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
        const { deps, setCurrentUser, paint, painted } = makeCheckAuthDeps();

        const result = checkAuth(deps);

        // Synchronous legacy contract, before any promise settles.
        expect(result).toBe(true);
        expect(setCurrentUser).toHaveBeenCalledTimes(1);
        expect(setCurrentUser).toHaveBeenCalledWith({ id: 1, username: 'Operador' });
        expect(paint).toHaveBeenCalledTimes(1);
        // The synchronous paint OBSERVED the optimistic seed: set ran before
        // paint (a reorder would record null here).
        expect(painted).toEqual([{ id: 1, username: 'Operador' }]);
        expect(fetchMock).toHaveBeenCalledWith('/api/user/profile', { credentials: 'same-origin' });

        await flushChain();

        // The fetched profile replaces the optimistic user and repaints.
        expect(setCurrentUser).toHaveBeenCalledTimes(2);
        expect(setCurrentUser).toHaveBeenLastCalledWith({ id: 7, username: 'ada', display_name: 'Ada L.' });
        expect(paint).toHaveBeenCalledTimes(2);
        // Second paint observed the ADOPTED profile, not the optimistic seed.
        expect(painted).toEqual([
            { id: 1, username: 'Operador' },
            { id: 7, username: 'ada', display_name: 'Ada L.' },
        ]);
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

describe('D-24.13 static wiring gate (auth/session)', () => {
    // WR-02 (24.13 review): match any declaration form with a word
    // boundary — `const getAuthHeader = …` is a second home the old
    // `function NAME` substring missed, and `function checkAuthDiagnostics`
    // must not count as a checkAuth home.
    const countDecl = (source: string, name: string) =>
        (source.match(new RegExp('(?:function|const|let|var)\\s+' + name + '\\b', 'g')) || []).length;

    it('single-home: four bodies declared once in auth-session.js; retained wrappers once in app.js, getAuthHeader zero and no alias', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const authSession = readFileSync(resolve(root, 'web/static/features/auth/auth-session.js'), 'utf8');

        for (const name of ['checkAuth', 'logout', 'getAuthHeader', 'updateUserDisplay']) {
            expect(countDecl(authSession, name)).toBe(1);
        }
        expect(countDecl(app, 'checkAuth')).toBe(1);
        expect(countDecl(app, 'logout')).toBe(1);
        expect(countDecl(app, 'updateUserDisplay')).toBe(1);
        expect(countDecl(app, 'getAuthHeader')).toBe(0);
        expect(app).not.toContain('_getAuthHeader');
        expect(app).toContain('_checkAuth');
        expect(app).toContain('_logout');
        expect(app).toContain('_updateUserDisplay');
        // WR-01 (24.13 review): pin the exact delegation lines, not just
        // the import aliases — an empty/no-op wrapper body would otherwise
        // keep this gate green while deadening window.logout and the boot.
        expect(app).toContain('function checkAuth() { return _checkAuth(authDeps()); }');
        expect(app).toContain('function logout() { return _logout(authDeps()); }');
        expect(app).toContain('function updateUserDisplay() { return _updateUserDisplay(authDeps()); }');
        // IN-02 (24.13 review): pin the comment rewrite — the stale
        // "pure pass-through" claim (D-24.10-04c rationale) must not return.
        expect(app).not.toContain('pure pass-through');
    });

    it('authDeps is live: segment to the checkAuth wrapper contains the live getter/setter literals', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        // WR-04 (24.13 review): guard anchors before slicing so a renamed
        // signature fails on the wiring assertion, not an opaque
        // split(...)[1] TypeError.
        const authDepsIdx = app.indexOf('function authDeps()');
        expect(authDepsIdx).toBeGreaterThan(-1);
        const checkAuthIdx = app.indexOf('function checkAuth()', authDepsIdx);
        expect(checkAuthIdx).toBeGreaterThan(-1);
        const seg = app.slice(authDepsIdx, checkAuthIdx);
        expect(seg).toContain('getCurrentUser: () => currentUser');
        // 24.14-03: currentUser lowered to app-state.js; the bag passes the
        // imported setter by shorthand and the live body is pinned there.
        expect(seg).toContain('setCurrentUser,');
        const appState = readFileSync(resolve(root, 'web/static/features/shell/app-state.js'), 'utf8');
        expect(appState).toContain('export function setCurrentUser(v) {');
        expect(appState).toContain('currentUser = v;');
        // WR-01: the two fields the module contract actually requires —
        // checkAuth fails fast without updateUserDisplay, logout calls
        // deps.lock() unguarded — dropping either silently kills boot /
        // window.logout while every getter literal above stays green.
        expect(seg).toContain('updateUserDisplay,');
        expect(seg).toContain('lock,');
    });

    it('exposures: window.logout present, window.lock exactly once, no new window exposures for the other three', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        expect(app).toContain('window.logout = logout;');
        expect((app.match(/window\.lock = lock;/g) || []).length).toBe(1);
        expect(app).not.toContain('window.getAuthHeader');
        expect(app).not.toContain("window['getAuthHeader']");
        expect(app).not.toContain('window.checkAuth');
        expect(app).not.toContain('window.updateUserDisplay');
    });

    it('live wiring: act_2 calls lock() then closes the mobile menu, lock() literals intact, gate status precedes the checkAuth boot guard', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const act2Idx = app.indexOf('"act_2"');
        expect(act2Idx).toBeGreaterThan(-1);
        const act3Idx = app.indexOf('"act_3"', act2Idx);
        expect(act3Idx).toBeGreaterThan(-1);
        const act2 = app.slice(act2Idx, act3Idx);
        expect(act2).toContain('lock(); closeMobileUserMenu();');

        const lockIdx = app.indexOf('async function lock()');
        expect(lockIdx).toBeGreaterThan(-1);
        const nextFnIdx = app.indexOf('async function waitForBackendReady', lockIdx);
        expect(nextFnIdx).toBeGreaterThan(-1);
        const lockSeg = app.slice(lockIdx, nextFnIdx);
        // WR-03 (24.13 review): pin the full clearing request — the POST
        // is the server-side session-clearing primitive; a bare
        // `fetch('/api/gate/lock'` prefix let a GET/no-credentials
        // regression pass while the gate session stayed alive.
        expect(lockSeg).toContain("fetch('/api/gate/lock', { method: 'POST', credentials: 'same-origin' })");
        expect(lockSeg).toContain("localStorage.removeItem('user')");
        // 24.14-03: the state let lives in app-state.js; lock() clears it
        // through the imported setter (same clearing request above).
        expect(lockSeg).toContain('setCurrentUser(null);');
        expect(lockSeg).toContain("window.location.href = '/gate';");
        // Operation order: stored user removed before the redirect makes
        // the remaining statements unreachable.
        expect(lockSeg.indexOf("localStorage.removeItem('user')"))
            .toBeLessThan(lockSeg.indexOf("window.location.href = '/gate';"));

        const statusIdx = app.indexOf('/api/gate/status');
        const guardIdx = app.indexOf('if (!checkAuth()) return;');
        expect(statusIdx).toBeGreaterThan(-1);
        expect(guardIdx).toBeGreaterThan(-1);
        expect(statusIdx).toBeLessThan(guardIdx);
        // WR-03: the segment between the status fetch and the boot guard
        // must carry the unlocked handling — string order alone let
        // deleting `if (!status.unlocked) { redirect; }` stay green.
        const bootSeg = app.slice(statusIdx, guardIdx);
        expect(bootSeg).toContain('if (!status.unlocked)');
        expect(bootSeg).toContain("window.location.href = '/gate';");
    });
});
