// @vitest-environment jsdom
/**
 * 24.14-04: retargeted D-24.13 gate for auth/session. The session bodies
 * no longer take a dependency bag — state is imported from
 * features/shell/app-state.js — so the bag doubles are replaced by a
 * vi.mock of that module (stateful setter spy + live currentUser getter)
 * plus fetch/location stubs. Behavior pins are equivalent to the old
 * gate; only bag-plumbing pins (factory, shell wrappers, partial-bag
 * fail-fast) are dropped, replaced by the no-bag surface assertion.
 *
 * - checkAuth: legacy contract preserved EXACTLY (T-24.10-04) — seeds the
 *   optimistic operator user, repaints synchronously, loads the profile
 *   with same-origin credentials and returns true synchronously. The boot
 *   gate decision is the caller's /api/status unlock check in the shell
 *   init(), not checkAuth; a failed/absent profile simply keeps the seed.
 * - lock/logout: POST /api/gate/lock, stored user removed, currentUser
 *   nulled, /gate redirect — same order, same observables; logout
 *   delegates to the module-local lock primitive.
 * - getAuthHeader: fresh empty object per call — UI auth is the
 *   espejosync_gate cookie.
 * - updateUserDisplay: topbar/mobile painting from the imported state.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

type FakeUser = { id?: number; username?: string; display_name?: string } | null;

// Stateful app-state double: the setter spy really stores the user and
// the live getter reads it back, mirroring the real module's binding.
const state = vi.hoisted(() => {
    let currentUser: { id?: number; username?: string; display_name?: string } | null = null;
    return {
        getCurrentUser: () => currentUser,
        setCurrentUser: vi.fn((user: { id?: number; username?: string; display_name?: string } | null) => {
            currentUser = user;
        }),
        reset: () => {
            currentUser = null;
        },
    };
});

vi.mock('../shell/app-state.js', () => ({
    get currentUser() {
        return state.getCurrentUser();
    },
    setCurrentUser: state.setCurrentUser,
}));

import { checkAuth, logout, lock, getAuthHeader, updateUserDisplay } from './auth-session.js';

// IN-01 (24.13 review): resolve the repo root from this file's own
// location (web/static/features/auth/ up four levels), not the launch
// cwd, so the gate runs standalone from any directory.
const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../../..');

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

// 25.6-10: account triggers carry the static EspejoSync emblem (no circular
// avatar / initials), so auth paint must only touch #user-name.
function emblemHtml(id: string) {
    return `<svg class="account-brand-icon" id="${id}" aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M10.5 3 4 6v12l6.5 3V3Z"/></svg>`;
}

function expectStaticEmblems() {
    expect(document.querySelectorAll('.user-avatar')).toHaveLength(0);
    for (const id of ['user-avatar', 'mobile-user-avatar']) {
        const el = document.getElementById(id);
        expect(el?.tagName.toLowerCase(), `${id} is an SVG emblem`).toBe('svg');
        expect(el?.innerHTML, `${id} keeps its paths`).toContain('<path');
        expect(el?.textContent, `${id} has no initials`).toBe('');
    }
}

// Drain the fetch -> json -> adopt microtask chain (two macrotask turns
// for margin; callbacks are microtasks, so one turn already suffices).
async function flushChain() {
    await flush();
    await flush();
}

beforeEach(() => {
    document.body.innerHTML = `
        ${emblemHtml('user-avatar')}
        <span id="user-name">---</span>
        ${emblemHtml('mobile-user-avatar')}`;
    state.reset();
    state.setCurrentUser.mockClear();
    localStorage.clear();
});

afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
});

describe('getAuthHeader', () => {
    it('returns a fresh empty header even with a gate cookie / stored token present (UI auth is the same-origin cookie)', () => {
        document.cookie = 'espejosync_gate=test-token';
        localStorage.setItem('token', 'stored-token');

        const header = getAuthHeader();

        expect(header).toEqual({});
        expect(Object.keys(header)).toHaveLength(0);
        expect(getAuthHeader()).not.toBe(header);
    });
});

describe('no-bag surface (24.14-04)', () => {
    it('session entry points declare zero parameters', () => {
        expect(checkAuth.length).toBe(0);
        expect(logout.length).toBe(0);
        expect(updateUserDisplay.length).toBe(0);
        expect(lock.length).toBe(0);
        expect(getAuthHeader.length).toBe(0);
    });
});

describe('lock', () => {
    it('clears the session with the legacy observables in order: POST lock, stored user removed, currentUser null, /gate redirect', async () => {
        const fetchMock = vi.fn(async () => ({ ok: true }));
        vi.stubGlobal('fetch', fetchMock);
        vi.stubGlobal('location', { href: '/' });
        // Fake Storage: spying the real jsdom Storage does not record
        // calls in this environment, so the stored-user removal is pinned
        // against a stubbed global with the same observable contract.
        const backing = new Map<string, string>([['user', '{"id":1}']]);
        const removeSpy = vi.fn((key: string) => { backing.delete(key); });
        vi.stubGlobal('localStorage', {
            getItem: (key: string) => (backing.has(key) ? backing.get(key) as string : null),
            setItem: (key: string, value: string) => { backing.set(key, value); },
            removeItem: removeSpy,
        });
        state.setCurrentUser({ id: 1, username: 'Operador' });
        state.setCurrentUser.mockClear();

        await lock();

        expect(fetchMock).toHaveBeenCalledTimes(1);
        expect(fetchMock).toHaveBeenCalledWith('/api/gate/lock', { method: 'POST', credentials: 'same-origin' });
        expect(removeSpy).toHaveBeenCalledWith('user');
        expect(localStorage.getItem('user')).toBeNull();
        expect(state.setCurrentUser).toHaveBeenCalledWith(null);
        expect(state.getCurrentUser()).toBeNull();
        expect(String(window.location.href)).toContain('/gate');
        const fetchOrder = fetchMock.mock.invocationCallOrder[0];
        const removeOrder = removeSpy.mock.invocationCallOrder[0];
        const nullOrder = state.setCurrentUser.mock.invocationCallOrder[0];
        expect(fetchOrder).toBeLessThan(removeOrder);
        expect(removeOrder).toBeLessThan(nullOrder);
    });

    it('still clears the session when the lock POST rejects', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => { throw new Error('network down'); }));
        vi.stubGlobal('location', { href: '/' });
        localStorage.setItem('user', '{"id":1}');
        state.setCurrentUser({ id: 1, username: 'Operador' });
        state.setCurrentUser.mockClear();

        await lock();

        expect(localStorage.getItem('user')).toBeNull();
        expect(state.setCurrentUser).toHaveBeenCalledWith(null);
        expect(state.getCurrentUser()).toBeNull();
        expect(String(window.location.href)).toContain('/gate');
    });
});

describe('logout', () => {
    it('delegates to the module-local lock primitive exactly once with its observables intact', async () => {
        const fetchMock = vi.fn(async () => ({ ok: true }));
        vi.stubGlobal('fetch', fetchMock);
        vi.stubGlobal('location', { href: '/' });
        localStorage.setItem('user', '{"id":1}');
        state.setCurrentUser({ id: 1, username: 'Operador' });
        state.setCurrentUser.mockClear();

        const result = logout();

        // Legacy fire-and-forget: logout() discards lock()'s promise.
        expect(result).toBeUndefined();
        expect(fetchMock).toHaveBeenCalledTimes(1);
        expect(fetchMock).toHaveBeenCalledWith('/api/gate/lock', { method: 'POST', credentials: 'same-origin' });

        await flushChain();

        expect(fetchMock).toHaveBeenCalledTimes(1);
        expect(localStorage.getItem('user')).toBeNull();
        expect(state.setCurrentUser).toHaveBeenCalledWith(null);
        expect(state.getCurrentUser()).toBeNull();
        expect(String(window.location.href)).toContain('/gate');
    });

    it('needs no argument bag: calling it bare never throws', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => ({ ok: true })));
        vi.stubGlobal('location', { href: '/' });

        expect(() => logout()).not.toThrow();
        await flushChain();
        expect(state.getCurrentUser()).toBeNull();
    });
});

describe('checkAuth', () => {
    it('seeds the optimistic user and repaints synchronously, fetches the profile same-origin, returns true', async () => {
        const fetchMock = vi.fn(async () => ({
            ok: true,
            json: async () => ({ id: 7, username: 'ada', display_name: 'Ada L.' }),
        }));
        vi.stubGlobal('fetch', fetchMock);

        const result = checkAuth();

        // Synchronous legacy contract, before any promise settles.
        expect(result).toBe(true);
        expect(state.setCurrentUser).toHaveBeenCalledTimes(1);
        expect(state.setCurrentUser).toHaveBeenCalledWith({ id: 1, username: 'Operador' });
        expect(state.getCurrentUser()).toEqual({ id: 1, username: 'Operador' });
        // The synchronous paint OBSERVED the optimistic seed (setter ran
        // before the repaint inside the same call). The emblem is static SVG
        // (25.6-10, D-25.6-16) so only the name is painted.
        expectStaticEmblems();
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('Operador');
        expect(fetchMock).toHaveBeenCalledWith('/api/user/profile', { credentials: 'same-origin' });

        await flushChain();

        // The fetched profile replaces the optimistic user and repaints.
        expect(state.setCurrentUser).toHaveBeenCalledTimes(2);
        expect(state.setCurrentUser).toHaveBeenLastCalledWith({ id: 7, username: 'ada', display_name: 'Ada L.' });
        expectStaticEmblems();
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('Ada L.');
    });

    it('falls back display_name -> visible_name -> username when adopting the profile', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => ({
            ok: true,
            json: async () => ({ id: 9, username: 'beto', visible_name: 'Beto V.' }),
        })));
        checkAuth();
        await flushChain();
        expect(state.setCurrentUser).toHaveBeenLastCalledWith({ id: 9, username: 'beto', display_name: 'Beto V.' });

        state.reset();
        state.setCurrentUser.mockClear();
        vi.stubGlobal('fetch', vi.fn(async () => ({
            ok: true,
            json: async () => ({ id: 10, username: 'cora' }),
        })));
        checkAuth();
        await flushChain();
        expect(state.setCurrentUser).toHaveBeenLastCalledWith({ id: 10, username: 'cora', display_name: 'cora' });
    });

    it('unauthenticated profile (non-ok response): keeps the optimistic user, still returns true, never throws', async () => {
        const fetchMock = vi.fn(async () => ({
            ok: false,
            json: async () => { throw new Error('json must not be read on a non-ok response'); },
        }));
        vi.stubGlobal('fetch', fetchMock);

        expect(checkAuth()).toBe(true);
        await flushChain();

        expect(state.setCurrentUser).toHaveBeenCalledTimes(1);
        expect(state.setCurrentUser).toHaveBeenCalledWith({ id: 1, username: 'Operador' });
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('Operador');
    });

    it('profile without an id is not adopted', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => ({
            ok: true,
            json: async () => ({ username: 'sin-id' }),
        })));

        expect(checkAuth()).toBe(true);
        await flushChain();

        expect(state.setCurrentUser).toHaveBeenCalledTimes(1);
        expect(state.getCurrentUser()).toEqual({ id: 1, username: 'Operador' });
    });

    it('a rejected profile fetch is swallowed (optimistic user kept, no unhandled rejection)', async () => {
        vi.stubGlobal('fetch', vi.fn(async () => { throw new Error('network down'); }));

        expect(checkAuth()).toBe(true);
        await flushChain();

        expect(state.setCurrentUser).toHaveBeenCalledTimes(1);
        expect(state.getCurrentUser()).toEqual({ id: 1, username: 'Operador' });
    });
});

describe('updateUserDisplay', () => {
    it('paints the visible name and keeps the emblem SVGs static (25.6-10, D-25.6-16)', () => {
        state.setCurrentUser({ id: 1, username: 'ada', display_name: 'Ada L.' } as FakeUser);

        updateUserDisplay();

        expectStaticEmblems();
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('Ada L.');
    });

    it('falls back to username without a display name and keeps the emblems static', () => {
        state.setCurrentUser({ username: 'beto' } as FakeUser);

        updateUserDisplay();

        expectStaticEmblems();
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('beto');
    });

    it('leaves name and emblem untouched without a current user', () => {
        state.setCurrentUser(null);

        updateUserDisplay();

        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('---');
        expectStaticEmblems();
    });
});

describe('D-24.13 static wiring gate (auth/session), retargeted in 24.14-04', () => {
    // WR-02 (24.13 review): match any declaration form with a word
    // boundary — `const getAuthHeader = …` is a second home the old
    // `function NAME` substring missed, and `function checkAuthDiagnostics`
    // must not count as a checkAuth home.
    const countDecl = (source: string, name: string) =>
        (source.match(new RegExp('(?:function|const|let|var)\\s+' + name + '\\b', 'g')) || []).length;

    it('single-home: five bodies declared once in auth-session.js and zero times in app.js; no bag aliases remain', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const authSession = readFileSync(resolve(root, 'web/static/features/auth/auth-session.js'), 'utf8');

        for (const name of ['checkAuth', 'logout', 'getAuthHeader', 'updateUserDisplay', 'lock']) {
            expect(countDecl(authSession, name)).toBe(1);
        }
        for (const name of ['checkAuth', 'logout', 'updateUserDisplay', 'lock', 'getAuthHeader']) {
            expect(countDecl(app, name)).toBe(0);
        }
        expect(app).not.toContain('_checkAuth');
        expect(app).not.toContain('_logout');
        expect(app).not.toContain('_updateUserDisplay');
        expect(app).not.toContain('authDeps');
        expect(authSession).not.toContain('authDeps');
        expect(/(checkAuth|logout|updateUserDisplay|lock|getAuthHeader)\(deps/.test(authSession)).toBe(false);
        // The shell imports the bodies under their original names.
        expect(app).toContain("import { checkAuth, updateUserDisplay } from './features/auth/auth-session.js';");
        expect(app).not.toContain('pure pass-through');
    });

    it('session state home: app-state.js owns the live currentUser binding and its setter', () => {
        const appState = readFileSync(resolve(root, 'web/static/features/shell/app-state.js'), 'utf8');
        expect(appState).toContain('export let currentUser');
        expect(appState).toContain('export function setCurrentUser(v) {');
        expect(appState).toContain('currentUser = v;');
    });

    it('exposures: no window exposure for any session body remains in app.js', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        expect(app).not.toContain('window.logout = logout;');
        expect(app).not.toContain('window.lock = lock;');
        expect(app).not.toContain('window.getAuthHeader');
        expect(app).not.toContain("window['getAuthHeader']");
        expect(app).not.toContain('window.checkAuth');
        expect(app).not.toContain('window.updateUserDisplay');
    });

    it('live wiring: act_2 calls lock() then closes the mobile menu, lock() literals intact in auth-session.js, gate status precedes the checkAuth boot guard', () => {
        const app = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');
        const usersActions = readFileSync(resolve(root, 'web/static/features/users/users-actions.js'), 'utf8');
        const act2Idx = usersActions.indexOf("'act_2'");
        expect(act2Idx).toBeGreaterThan(-1);
        const act10Idx = usersActions.indexOf("'act_10'", act2Idx);
        expect(act10Idx).toBeGreaterThan(-1);
        const act2 = usersActions.slice(act2Idx, act10Idx);
        expect(act2).toContain('lock(); closeMobileUserMenu();');

        const authSession = readFileSync(resolve(root, 'web/static/features/auth/auth-session.js'), 'utf8');
        const lockIdx = authSession.indexOf('export async function lock()');
        expect(lockIdx).toBeGreaterThan(-1);
        const nextFnIdx = authSession.indexOf('export function getAuthHeader', lockIdx);
        expect(nextFnIdx).toBeGreaterThan(-1);
        const lockSeg = authSession.slice(lockIdx, nextFnIdx);
        // WR-03 (24.13 review): pin the full clearing request — the POST
        // is the server-side session-clearing primitive; a bare
        // `fetch('/api/gate/lock'` prefix let a GET/no-credentials
        // regression pass while the gate session stayed alive.
        expect(lockSeg).toContain("fetch('/api/gate/lock', { method: 'POST', credentials: 'same-origin' })");
        expect(lockSeg).toContain("localStorage.removeItem('user')");
        expect(lockSeg).toContain('setCurrentUser(null);');
        // Bare `location.href`: same navigation observable, and it keeps the
        // features window-assignment ratchet from counting a redirect as a
        // window.* exposure (24.14-04).
        expect(lockSeg).toContain("location.href = '/gate';");
        // Operation order: fetch, stored-user removal, state null, redirect.
        expect(lockSeg.indexOf("fetch('/api/gate/lock'"))
            .toBeLessThan(lockSeg.indexOf("localStorage.removeItem('user')"));
        expect(lockSeg.indexOf("localStorage.removeItem('user')"))
            .toBeLessThan(lockSeg.indexOf('setCurrentUser(null);'));
        expect(lockSeg.indexOf('setCurrentUser(null);'))
            .toBeLessThan(lockSeg.indexOf("location.href = '/gate';"));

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
