// @vitest-environment jsdom
/**
 * Regression: joining a SECOND remote project in the same login left the
 * "Unirse" button stuck on "Uniéndose" (disabled).
 *
 * Root cause (fase 24.3, bug 2): `performJoinProjectWithToken` awaited
 * `trackBackgroundSync(...)` (and `loadDashboard()`), which `await`ed
 * `loadRemoteProjects()`, which `await`ed app `api()` — and `api()` had NO
 * timeout. A hanging `GET /api/remote-projects` (slow/asleep LAN custodian)
 * meant `joinProjectWithToken`'s `finally { setJoinSubmitting(false) }` was
 * never reached. INV-12 (no false/temporary success state) + INV-13 (a
 * rendered button works or is disabled with a reason, never dead).
 *
 * Fix, pinned here:
 *  - app `api()` is time-boxed (AbortController + timeout, caller signal chained).
 *  - `trackBackgroundSync` is NOT awaited (its own contract says it never
 *    blocks) and is itself per-tick time-boxed.
 *  - `showJoinProjectModal` resets `setJoinSubmitting(false)` on every open.
 *  - `joinProjectWithToken` always restores in `finally`.
 *  - the `POST /api/remote-projects` save uses time-boxed `api()`, not raw fetch.
 */
import { describe, it, expect, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { t } from './lib/i18n.js';
import { resolve } from 'node:path';
// 24.14-01: the time-boxed raw facade lives in core/api.ts now; these pins
// exercise the imported apiRaw behaviorally (same assertions as the former
// app.js text-extraction version).
import { apiRaw } from './core/api.js';

const root = process.cwd();
// 24.14-06 (etapa 1b): the join bodies moved from app.js to server-actions.js.
const appSource = () => readFileSync(resolve(root, 'web/static/features/server/server-actions.js'), 'utf8');
// 24.14-05: trackBackgroundSync moved verbatim to transfer-panel-actions.js.
const panelSource = () => readFileSync(resolve(root, 'web/static/features/sync/transfer-panel-actions.js'), 'utf8');
const indexHtml = () => readFileSync(resolve(root, 'web/index.html'), 'utf8');
const appBundle = () => readFileSync(resolve(root, 'web/static/dist/app.js'), 'utf8').replace(/\nexport \{[\s\S]*$/, '');

function slice(src: string, startMarker: string, endMarker: string): string {
    const s = src.indexOf(startMarker);
    expect(s, `no aparece el inicio ${startMarker}`).toBeGreaterThan(-1);
    const e = src.indexOf(endMarker, s);
    expect(e, `no aparece el fin ${endMarker}`).toBeGreaterThan(s);
    // 24.14-06 (etapa 1b): bodies moved into ES modules — strip export prefixes
    // (and a trailing partial 'export ') so extracted slices stay eval-able.
    return src.slice(s, e).replace(/export\s+(async\s+function|function|const)/g, '$1').replace(/\bexport\s*$/, '');
}

function makeToken(payload: Record<string, unknown>): string {
    const b64 = (o: unknown) => Buffer.from(JSON.stringify(o)).toString('base64')
        .replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    return `${b64(payload)}.sig`;
}

function jsonResp(body: any, ok = true, status = 200): any {
    return { ok, status, headers: { get: () => 'application/json' }, json: async () => body, text: async () => JSON.stringify(body) };
}

describe('app api() is time-boxed (root cause of stuck Uniéndose)', () => {
    it('aborts a fetch that never settles after the timeout', async () => {
        vi.useFakeTimers();
        const fetchMock = vi.fn((_url: string, opts: any) => new Promise((_res, rej) => {
            opts.signal.addEventListener('abort', () => { const e = new Error('aborted'); (e as any).name = 'AbortError'; rej(e); });
        }));
        (globalThis as any).fetch = fetchMock;

        const p = apiRaw('/api/remote-projects');
        const assertion = expect(p).rejects.toThrow();
        await vi.advanceTimersByTimeAsync(31000);
        await assertion;
        expect(fetchMock).toHaveBeenCalled();
        vi.useRealTimers();
    });

    it('does not leak `signal`/`timeout` into fetch and clears its timer on settle', async () => {
        let captured: any;
        (globalThis as any).fetch = vi.fn(async (_url: string, opts: any) => { captured = opts; return jsonResp({}); });
        await apiRaw('/api/x', { timeout: 123, signal: undefined, method: 'POST' });
        // `timeout` must not be forwarded as a fetch init key; an internal signal is always used.
        expect(captured).not.toHaveProperty('timeout');
        expect(captured.signal).toBeInstanceOf(AbortSignal);
        expect(captured.method).toBe('POST');
    });
});

describe('joinProjectWithToken + trackBackgroundSync wiring', () => {
    it('trackBackgroundSync is NOT awaited before the join completes', () => {
        const perform = slice(appSource(), 'async function performJoinProjectWithToken()', 'function sleep(');
        expect(perform).not.toMatch(/await\s+trackBackgroundSync/);
        expect(perform).toMatch(/trackBackgroundSync\([^)]*\)\.catch\(/);
        // never holds the join button on background sync
        expect(perform).toContain('never holds the join button');
    });

    it('the POST /api/remote-projects save uses time-boxed api(), not raw fetch', () => {
        const perform = slice(appSource(), 'async function performJoinProjectWithToken()', 'function sleep(');
        expect(perform).not.toMatch(/await\s+fetch\('\/api\/remote-projects'/);
        expect(perform).toMatch(/apiRaw\('\/api\/remote-projects',\s*\{\s*method:\s*'POST'/);
    });

    it('trackBackgroundSync time-boxes each refresh independently of its overall deadline', () => {
        const track = slice(panelSource(), 'async function trackBackgroundSync(', '// removeRemoteProject');
        expect(track).toContain('Promise.race');
        expect(track).toContain('loadRemoteProjects()');
    });

    it('joinProjectWithToken always restores the button in finally', () => {
        const wrapper = slice(appSource(), 'async function joinProjectWithToken()', 'async function performJoinProjectWithToken()');
        expect(wrapper).toContain('setJoinSubmitting(true);');
        expect(wrapper).toMatch(/finally\s*\{\s*setJoinSubmitting\(false\);/);
    });
});

describe('showJoinProjectModal resets the join control on every open', () => {
    it('clears Uniéndose + disabled + aria-busy (second project same login)', () => {
        const show = slice(appSource(), 'function showJoinProjectModal()', 'function setJoinSubmitting(');
        const setter = slice(appSource(), 'function setJoinSubmitting(', 'async function joinProjectWithToken()');
        document.body.innerHTML = `
            <div class="modal" id="join-project-modal"><div class="modal-content"></div>
            <input id="join-token"><input id="join-local"><input id="join-display-name">
            <button id="join-submit" data-action="act_81">${t('server.joining')}</button></div>`;
        const btn = document.getElementById('join-submit') as HTMLButtonElement;
        btn.disabled = true; btn.setAttribute('aria-busy', 'true');
        // eslint-disable-next-line no-new-func
        const factory = new Function('document', 'setupServerPathPicker', 'markBrowsePath', 'trapFocus', 't',
            `${setter}\n${show}\nreturn showJoinProjectModal;`);
        const showJoinProjectModal = factory(document, () => {}, () => {}, () => {}, t);
        showJoinProjectModal();
        expect(btn.textContent).toBe(t('server.join_action'));
        expect(btn.disabled).toBe(false);
        expect(btn.getAttribute('aria-busy')).toBe('false');
    });
});

describe('end-to-end: hanging background sync cannot strand Uniéndose', () => {
    it('second project restores Unirse even when GET /api/remote-projects hangs', async () => {
        vi.useFakeTimers();
        const bundle = appBundle();
        const bodyMatch = indexHtml().match(/<body[^>]*>([\s\S]*)<\/body>/);
        document.body.innerHTML = bodyMatch ? bodyMatch[1].replace(/<script[\s\S]*?<\/script>/g, '') : '';

        (globalThis as any).fetch = vi.fn((url: string, opts?: any) => {
            const u = String(url);
            if (u.includes('/static/views/')) return Promise.resolve({ ok: true, status: 200, text: async () => '' } as any);
            if (u.includes('/api/remote-projects/preview-join')) return Promise.resolve(jsonResp({ server_url: 'http://owner-a:9091', project_id: 'p', project_name: 'P', folder_path: '/x', access: 'rw', username: 'u', password: 'pw', tc_addr: '', tc_port: 0 }));
            if (u.endsWith('/api/remote-projects') && opts?.method === 'POST') return Promise.resolve(jsonResp({ remote_project_id: 5, id: 5 }));
            if (u.endsWith('/api/remote-projects')) {
                return new Promise((_res, rej) => { opts?.signal?.addEventListener('abort', () => { const e = new Error('aborted'); (e as any).name = 'AbortError'; rej(e); }); });
            }
            return Promise.resolve(jsonResp({}));
        });

        (window as any).localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} };
        // eslint-disable-next-line no-new-func
        new Function(bundle)();

        const btn = () => document.getElementById('join-submit') as HTMLButtonElement;
        // 24.14-06 (etapa 1b): no window.* — open via the real act_8 delegation.
        document.querySelector('[data-action="act_8"]')?.dispatchEvent(new window.MouseEvent('click', { bubbles: true, cancelable: true }));
        document.querySelector('#join-project-modal')?.classList.add('active');
        (document.getElementById('join-token') as HTMLInputElement).value = makeToken({ server_url: 'http://owner-a:9091', project_id: 'p1', project_name: 'A' });
        (document.getElementById('join-local') as HTMLInputElement).value = '/tmp/a';

        btn().dispatchEvent(new window.MouseEvent('click', { bubbles: true, cancelable: true }));
        await vi.advanceTimersByTimeAsync(0);
        expect(btn().textContent).toBe(t('server.joining')); // honest in-flight state (INV-12)

        await vi.advanceTimersByTimeAsync(60000); // let timeouts + trackBackgroundSync ticks settle

        expect(btn().textContent).toBe(t('server.join_action'));
        expect(btn().disabled).toBe(false);
        expect(btn().getAttribute('aria-busy')).toBe('false');
        vi.useRealTimers();
    }, 30000);
});
