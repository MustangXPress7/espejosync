// @vitest-environment jsdom
/**
 * 24.14-04 Task 3: domain gate for contacts/users on the DESTINATION
 * files (same mold as the P2/P3 gates). Pins: single ownership of the
 * moved bodies (declared once in users-contacts.js, zero times in
 * app.js), no window.* literal as a contract in the domain modules,
 * the historical act_N keys registered only in users-actions.js, the
 * poller handles owned solely by network-polling.js, the Q6 boot order
 * in the shell, and — functionally — that contacts handlers receive the
 * REAL ev.target (checkbox `checked` through delegateActions) and read
 * escaped data-* context from the dataset.
 */
import { describe, it, expect, vi, beforeAll, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

// 24.14-05 follow-up: the P05 inbox-parking imports (cancelParkingEntry,
// loadDashboard) pull projects-dashboard.js -> app-tabs.js -> detail.js
// into this suite's graph; detail.js is TS-flavoured JS that Rolldown
// cannot parse, so mock it like inbox-parking.test.ts / app-tabs.test.ts.
vi.mock('../projects/detail.js', () => ({ initProjectDetailRules: vi.fn() }));
vi.mock('../../ui/confirm.js', () => ({ confirmDangerous: vi.fn(async () => true) }));
vi.mock('../../ui/dialogs.js', () => ({
    ConfirmationModal: { show: vi.fn(async () => true) },
}));
// 24.14-06 (etapa 1b): ui/modal.js and core/join-utils.js are TS-flavoured JS
// now reached via the new owner-import edges; stub both seams.
vi.mock('../../ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
vi.mock('../../core/join-utils.js', () => ({ decodeJoinToken: vi.fn(() => null), extractJoinToken: vi.fn(() => null) }));

const root = process.cwd();
const read = (rel: string) => readFileSync(resolve(root, rel), 'utf8');
const appJs = () => read('web/static/app.js');
const usersContacts = () => read('web/static/features/users/users-contacts.js');
const usersActions = () => read('web/static/features/users/users-actions.js');
const networkPolling = () => read('web/static/features/network/network-polling.js');

const countDecl = (src: string, name: string) =>
    (src.match(new RegExp('(?:function|const|let|var)\\s+' + name + '\\b', 'g')) || []).length;
const countWindowAssign = (src: string) =>
    src.split('\n').filter((l) => /^\s*\(?window\)?(\.[A-Za-z_$][\w$]*|\[).*=(?![=>])/.test(l)).length;

const MOVED_BODIES = [
    'loadContacts', 'renderSharedProjects', 'renderContactHub', 'loadUsers',
    'createUser', 'deleteUser', 'deleteContactMutual', 'deleteContact',
    'showContactShareModal', 'toggleContactShareOptIn', 'generateContactLink',
    'buildContactLink', 'copyContactLink', 'copyContactLinkDirect', 'editContactName', 'saveContactName', 'cancelContactEdit',
    'showAddContactDidModal', 'submitAddContactDid', 'parseContactLink',
];
const MOVED_ACT_KEYS = ['act_2', 'act_10', 'act_15', 'act_24', 'act_30', 'act_77', 'act_83', 'act_90', 'act_92', 'act_93'];

describe('24.14-04 users domain gate — destination ownership', () => {
    it('moved bodies are declared once in users-contacts.js/contact-link.js and zero times in app.js', () => {
        const bodies = usersContacts();
        const link = read('web/static/features/users/contact-link.js');
        const app = appJs();
        for (const name of MOVED_BODIES) {
            const inBodies = countDecl(bodies, name) + countDecl(link, name);
            expect(inBodies, `${name} single home`).toBe(1);
            expect(countDecl(app, name), `${name} gone from app.js`).toBe(0);
        }
    });

    it('no window.* assignment literal acts as a contract in the domain modules', () => {
        expect(countWindowAssign(usersContacts())).toBe(0);
        expect(countWindowAssign(usersActions())).toBe(0);
        expect(countWindowAssign(read('web/static/features/users/contact-link.js'))).toBe(0);
        const app = appJs();
        for (const name of ['loadContacts', 'deleteUser', 'deleteContactMutual', 'createUser', 'showContactShareModal', 'toggleContactShareOptIn', 'generateContactLink', 'copyContactLink', 'showAddContactDidModal', 'submitAddContactDid', 'logout', 'lock']) {
            expect(app, `window.${name} slice gone`).not.toContain(`window.${name} = ${name};`);
        }
        expect(app).not.toContain('authDeps');
    });

    it('historical act keys are registered in users-actions.js only and invoked once from the shell', () => {
        const actions = usersActions();
        const app = appJs();
        for (const key of MOVED_ACT_KEYS) {
            expect(actions, `${key} registered in domain`).toContain(`['${key}'`);
            expect(app, `${key} out of the central registry`).not.toContain(`["${key}",`);
        }
        expect(app).toContain("import { initUsersActions } from './features/users/users-actions.js';");
        expect((app.match(/initUsersActions\(\);/g) || []).length).toBe(1);
        expect((app.match(/initNetworkActions\(\);/g) || []).length).toBe(1);
    });

    it('templates carry escaped data-* context instead of inline handlers', () => {
        const bodies = usersContacts();
        expect(bodies).not.toMatch(/\son(click|change)\s*=/);
        expect(bodies).toContain('data-action="user-delete" data-user-id="${escapeHtml(String(u.id))}"');
        expect(bodies).toContain('data-action="contact-delete-mutual" data-contact-id="${escapeHtml(String(c.id))}"');
        expect(bodies).toContain("dataAction: 'act_30'");
    });

    it('session bodies live in auth-session.js with no bag signature', () => {
        const auth = read('web/static/features/auth/auth-session.js');
        const app = appJs();
        for (const name of ['checkAuth', 'logout', 'lock', 'updateUserDisplay']) {
            expect(countDecl(auth, name), `${name} in auth-session`).toBe(1);
            expect(countDecl(app, name), `${name} out of app.js`).toBe(0);
        }
        expect(/(checkAuth|logout|updateUserDisplay|lock)\(deps/.test(auth)).toBe(false);
    });

    it("contacts' separate store still emits contacts-updated from its own home", () => {
        expect(read('web/static/features/users/contacts.js')).toContain('contacts-updated');
    });
});

describe('24.14-04 network pollers — single handle owner', () => {
    it('each poller handle is declared once in network-polling.js and never in app.js', () => {
        const polling = networkPolling();
        const app = appJs();
        for (const handle of ['readinessPollInterval', 'networkStatusPollInterval', 'dashboardPollInterval']) {
            expect(countDecl(polling, handle), `${handle} owner`).toBe(1);
            expect(countDecl(app, handle), `${handle} out of app.js`).toBe(0);
        }
    });

    it('starters keep the verbatim intervals and clear the previous handle first', () => {
        const polling = networkPolling();
        const readiness = polling.slice(polling.indexOf('export function startReadinessPolling'));
        expect(readiness).toContain('if (readinessPollInterval) clearInterval(readinessPollInterval);');
        expect(readiness).toContain('}, 5000);');
        const network = polling.slice(polling.indexOf('export function startNetworkStatusPolling'));
        expect(network).toContain('if (networkStatusPollInterval) clearInterval(networkStatusPollInterval);');
        expect(network).toContain('}, 10000);');
        const dashboard = polling.slice(polling.indexOf('export function startDashboardPolling'));
        expect(dashboard).toContain('if (dashboardPollInterval) clearInterval(dashboardPollInterval);');
        expect(dashboard).toContain('}, 10000);');
    });
});

describe('24.14-04 shell boot order (Q6, Task 1 gate re-run on final state)', () => {
    it('gate status precedes the checkAuth guard, views, server mode and the imported poller starters', () => {
        const app = appJs();
        const idx = (s: string) => app.indexOf(s);
        const status = idx('/api/gate/status');
        const guard = idx('if (!checkAuth()) return;');
        const views = idx('await loadViews()');
        const serverMode = idx('await syncServerMode()');
        const readiness = idx('startReadinessPolling()');
        for (const [label, i] of [['status', status], ['guard', guard], ['views', views], ['serverMode', serverMode], ['readiness', readiness]] as const) {
            expect(i, label).toBeGreaterThan(-1);
        }
        expect(status).toBeLessThan(guard);
        expect(guard).toBeLessThan(views);
        expect(views).toBeLessThan(serverMode);
        expect(serverMode).toBeLessThan(readiness);
        expect(app).toContain("startReadinessPolling, startNetworkStatusPolling, startDashboardPolling } from './features/network/network-polling.js';");
    });
});

describe('24.14-04 users handlers — functional (real ev.target, dataset context)', () => {
    let initUsersActions: () => void;

    beforeAll(async () => {
        ({ initUsersActions } = await import('./users-actions.js'));
        initUsersActions();
    });

    afterEach(() => {
        vi.unstubAllGlobals();
    });

    it('act_90 checkbox: the real target checked state drives the generate button, on change only', () => {
        document.body.innerHTML = `
            <input type="checkbox" id="contact-share-optin" data-action="act_90">
            <button id="contact-share-generate" disabled>Generar</button>`;
        const box = document.getElementById('contact-share-optin') as HTMLInputElement;
        const cta = document.getElementById('contact-share-generate') as HTMLButtonElement;

        box.checked = true;
        box.dispatchEvent(new Event('click', { bubbles: true }));
        // Click must not dispatch checkbox actions (delegateActions guard):
        // the button stays disabled until the change event arrives.
        expect(cta.disabled).toBe(true);

        box.dispatchEvent(new Event('change', { bubbles: true }));
        expect(cta.disabled).toBe(false);

        box.checked = false;
        box.dispatchEvent(new Event('change', { bubbles: true }));
        expect(cta.disabled).toBe(true);
    });

    it('act_93 from the account dialog builds a fresh link with an EMPTY modal field (CR-01, no silent return)', async () => {
        document.body.innerHTML = `
            <div id="toast-container"></div>
            <input id="contact-share-link" value="">
            <button id="account-copy-contact" data-action="act_93">Copiar mi enlace de contacto</button>`;
        const writeText = vi.fn(async () => undefined);
        Object.defineProperty(navigator, 'clipboard', {
            value: { writeText },
            configurable: true,
        });
        const fetchMock = vi.fn(async (url: unknown) => {
            const u = String(url);
            if (u.includes('/api/identity')) {
                return { ok: true, status: 200, json: async () => ({ user_id: 'did:ed25519:cr01test', display_name: 'Yo' }) };
            }
            if (u.includes('/api/network/status')) {
                return { ok: true, status: 200, json: async () => ({ details: { tailcat_addr: 'tailcat.example:9091', lan_ip: '192.168.1.5' } }) };
            }
            return { ok: true, status: 200, json: async () => ({}) };
        });
        vi.stubGlobal('fetch', fetchMock);

        document.getElementById('account-copy-contact')!
            .dispatchEvent(new MouseEvent('click', { bubbles: true }));

        await vi.waitFor(() => expect(writeText).toHaveBeenCalledTimes(1));
        const copied = String(writeText.mock.calls[0][0]);
        expect(copied.startsWith('espejosync://contacto/')).toBe(true);
        // The modal field stays empty: act_93 must never read it.
        expect((document.getElementById('contact-share-link') as HTMLInputElement).value).toBe('');
        const urls = fetchMock.mock.calls.map((c) => String(c[0]));
        expect(urls.some((u) => u.includes('/api/identity'))).toBe(true);
        expect(urls.some((u) => u.includes('/api/network/status'))).toBe(true);
        const toast = document.querySelector('.toast-success');
        expect(toast, 'success toast shown (no silent no-op)').toBeTruthy();
        expect(toast!.textContent).toContain('Enlace de contacto copiado');
        // And the copied payload decodes to the fresh identity/tailcat pair.
        const { parseContactLink } = await import('./contact-link.js');
        const parsed: any = parseContactLink(copied);
        expect(parsed.did).toBe('did:ed25519:cr01test');
        expect(parsed.tailcat_addr).toBe('tailcat.example:9091');
    });

    it('user-delete: the escaped data-user-id in the dataset drives the DELETE call', async () => {
        document.body.innerHTML = `
            <div id="my-users-grid"></div><div id="all-users-grid"></div>
            <button data-action="user-delete" data-user-id="7">Eliminar</button>`;
        const fetchMock = vi.fn(async () => ({ ok: true, json: async () => [] }));
        vi.stubGlobal('fetch', fetchMock);

        document.querySelector('[data-action="user-delete"]')!
            .dispatchEvent(new MouseEvent('click', { bubbles: true }));
        await new Promise((r) => setTimeout(r, 0));
        await new Promise((r) => setTimeout(r, 0));

        const deleteCall = fetchMock.mock.calls.find((c) => String(c[0]).includes('/api/users/delete?id=7'));
        expect(deleteCall, 'DELETE /api/users/delete?id=7 issued from dataset').toBeTruthy();
        expect(deleteCall![1]).toMatchObject({ method: 'DELETE' });
    });

    it('contact-alerts: dispatches espejo:open-contact-alerts with the dataset remote user id and button id', async () => {
        document.body.innerHTML = `
            <button id="contact-alerts-trigger-3" data-action="contact-alerts" data-remote-user-id="42">🔔</button>`;
        const seen: Array<Record<string, unknown>> = [];
        const listener = (ev: Event) => seen.push((ev as CustomEvent).detail);
        document.addEventListener('espejo:open-contact-alerts', listener);
        try {
            document.getElementById('contact-alerts-trigger-3')!
                .dispatchEvent(new MouseEvent('click', { bubbles: true }));
            await new Promise((r) => setTimeout(r, 0));
        } finally {
            document.removeEventListener('espejo:open-contact-alerts', listener);
        }
        expect(seen).toEqual([{ remoteUserId: 42, btnId: 'contact-alerts-trigger-3' }]);
    });
});

describe('SC3 delete-user UI: Eliminar hidden on the caller row, backend errors shown', () => {
    afterEach(() => {
        vi.unstubAllGlobals();
    });

    it('renderAllUsers hides Eliminar on the currentUser row only', async () => {
        document.body.innerHTML = `
            <div id="my-users-grid"></div><div id="all-users-grid"></div>`;
        const [{ loadUsers }, { setCurrentUser }] = await Promise.all([
            import('./users-contacts.js'),
            import('../shell/app-state.js'),
        ]);
        const userList = [
            { id: 1, username: 'operator', confirmed: true },
            { id: 2, username: 'yo', confirmed: true },
        ];
        vi.stubGlobal('fetch', vi.fn(async (url: unknown) => ({
            ok: true,
            json: async () => (String(url).includes('/api/contacts') ? [] : userList),
        })));

        try {
            setCurrentUser({ id: 2 });
            await loadUsers();
            let buttons = document.querySelectorAll('#all-users-grid [data-action="user-delete"]');
            expect(buttons.length).toBe(1);
            expect((buttons[0] as HTMLElement).dataset.userId).toBe('1');

            // Without a known caller every row keeps its button; the
            // backend fence (403) still decides (INV-11/13).
            setCurrentUser(null);
            await loadUsers();
            buttons = document.querySelectorAll('#all-users-grid [data-action="user-delete"]');
            expect(buttons.length).toBe(2);
        } finally {
            setCurrentUser(null);
        }
    });
});
