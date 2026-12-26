// @vitest-environment jsdom
/**
 * D-24.10-02: profile modal, mobile user menu and dialog-close helpers moved
 * out of app.js into this module. These tests pin the extracted contracts
 * directly against the module: showProfileModal open/close (including the
 * trigger-focus return consumed by ui/modal-dropdown.js closeModal),
 * bindDialogClose cancel/close/backdrop routing, toggleMobileUserMenu
 * open/close with topbar sync, and getCurrentUserName fallbacks.
 * (updateUserDisplay moved to auth-session.js in 24.10-04; its tests live
 * in features/auth/auth-session.test.ts.) State and services cross via
 * the same deps bag app.js builds in modalsDeps(), so a fresh module
 * instance with an explicit bag is the
 * real surface.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
// 24.14-06 (etapa 1b): ui/modal.js carries TS syntax in a .js file; the new
// owner-import edges reach it under vitest, so stub it like the sync suites.
vi.mock('../../ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
// 24.14-06 (etapa 1b): features/projects/detail.js carries TS syntax in a .js file; the new
// owner-import edges reach it under vitest, so stub it like other suites.
vi.mock('../projects/detail.js', () => ({ initProjectDetailRules: vi.fn() }));
// 24.14-06 (etapa 1b): core/join-utils.js carries TS syntax in a .js file; reached via the new
// server-actions import edge, so stub it like the other TS-in-.js modules.
vi.mock('../../core/join-utils.js', () => ({ decodeJoinToken: vi.fn(() => null), extractJoinToken: vi.fn(() => null) }));
const qrToDataURL = vi.hoisted(() => vi.fn(async (_value: string, _opts?: unknown) => 'data:image/png;base64,FAKEQR'));
vi.mock('qrcode', () => ({ default: { toDataURL: qrToDataURL } }));

type ModalsModule = typeof import('./app-modals.js');

let modals: ModalsModule;

type FakeUser = { id?: number; username?: string; display_name?: string } | null;

function makeDeps(user: FakeUser = { id: 1, username: 'ada', display_name: 'Ada L.' }, overrides: Record<string, unknown> = {}) {
    return {
        getCurrentUser: () => user,
        trapFocus: vi.fn(),
        fetchIdentity: vi.fn(async () => ({ user_id: 'did:ed25519:TOKEN' })),
        ...overrides,
    };
}

// 24.10-05: superset bag for the project/remote modals (the same shape
// app.js builds in modalsDeps()). escapeHtml is a minimal real escaper so
// the purge dialog's escaping is exercised, not stubbed away.
function makeProjectDeps(overrides: Record<string, unknown> = {}) {
    return {
        ...makeDeps(),
        getCurrentProject: vi.fn(() => ({ id: 7 })),
        resetInviteKnownMember: vi.fn(),
        refreshProjectStorageSuggestions: vi.fn(async () => {}),
        escapeHtml: (value: unknown) => String(value ?? '')
            .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;'),
        releaseFocusTrap: vi.fn(),
        ...overrides,
    };
}

// jsdom does not implement <dialog> showModal/close semantics with the
// `close` event the production handlers listen to; stub them per element
// (same approach as ui-batch-e19.test.ts) so open/close flows run for real.
function stubDialog(el: HTMLElement) {
    const dialog = el as unknown as {
        open: boolean;
        showModal: () => void;
        close: () => void;
    };
    dialog.showModal = function () { this.open = true; };
    dialog.close = function () {
        this.open = false;
        el.dispatchEvent(new Event('close'));
    };
    return dialog;
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0));

// 25.6-10 (P-08/D-25.6-16): static twin-mirror emblem, no circular avatar/initials.
function emblemHtml(id: string) {
    return `<svg class="account-brand-icon" id="${id}" aria-hidden="true" focusable="false" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M10.5 3 4 6v12l6.5 3V3Z"/></svg>`;
}

beforeEach(async () => {
    vi.resetModules();
    document.body.innerHTML = `
        <button id="btn-perfil" type="button">Mi Perfil</button>
        ${emblemHtml('user-avatar')}
        <span id="user-name">---</span>
        ${emblemHtml('mobile-user-avatar')}
        <dialog class="mobile-user-menu hidden" id="mobile-user-menu">
            <div class="modal-content">
                <span id="mobile-user-menu-name">---</span>
                <button id="mobile-menu-profile" type="button">Mi Perfil</button>
            </div>
        </dialog>
        <div id="mobile-user-menu-overlay" class="hidden"></div>
        <div class="modal" id="profile-modal">
            <div class="modal-content">
                <input type="text" id="profile-name">
                <input type="password" id="profile-identity-token" readonly>
            </div>
        </div>
        <dialog id="test-dialog">
            <button id="test-dialog-child" type="button">Cerrar</button>
        </dialog>`;
    stubDialog(document.getElementById('mobile-user-menu') as HTMLElement);
    stubDialog(document.getElementById('test-dialog') as HTMLElement);
    modals = await import('./app-modals.js');
});

describe('showProfileModal', () => {
    it('opens the profile modal prefilled with the visible name and the identity token', async () => {
        const deps = makeDeps();
        (document.getElementById('btn-perfil') as HTMLElement).focus();

        modals.showProfileModal(deps);

        const modal = document.getElementById('profile-modal') as HTMLElement;
        expect((document.getElementById('profile-name') as HTMLInputElement).value).toBe('Ada L.');
        expect(modal.classList.contains('active')).toBe(true);
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
        // The invoker is remembered so closeModal can return focus to it.
        expect(modal.querySelector('.modal-content')!.getAttribute('data-trigger-id')).toBe('btn-perfil');
        expect(document.activeElement).toBe(document.getElementById('profile-name'));
        expect(deps.fetchIdentity).toHaveBeenCalled();

        await flush();
        expect((document.getElementById('profile-identity-token') as HTMLInputElement).value).toBe('did:ed25519:TOKEN');
    });

    it('WR-03: a partial bag fails fast before touching the modal (no silent skips)', () => {
        const deps = makeDeps();
        (document.getElementById('profile-name') as HTMLInputElement).value = 'previous';
        const modal = document.getElementById('profile-modal') as HTMLElement;

        expect(() => modals.showProfileModal({ ...deps, trapFocus: undefined })).toThrow(TypeError);

        expect((document.getElementById('profile-name') as HTMLInputElement).value).toBe('previous');
        expect(modal.classList.contains('active')).toBe(false);
        expect(deps.trapFocus).not.toHaveBeenCalled();
        expect(deps.fetchIdentity).not.toHaveBeenCalled();
    });

    it('closes through closeModal and returns focus to the invoker', async () => {
        const trigger = document.getElementById('btn-perfil') as HTMLElement;
        trigger.focus();
        modals.showProfileModal(makeDeps());

        const { closeModal } = await import('../../ui/modal-dropdown.js');
        closeModal('profile-modal');

        const modal = document.getElementById('profile-modal') as HTMLElement;
        expect(modal.classList.contains('active')).toBe(false);
        expect(document.activeElement).toBe(trigger);
    });

    it('prefills empty name/token when there is no current user or identity', async () => {
        const deps = makeDeps(null, { fetchIdentity: vi.fn(async () => null) });
        (document.getElementById('profile-name') as HTMLInputElement).value = 'previous';

        modals.showProfileModal(deps);
        await flush();

        expect((document.getElementById('profile-name') as HTMLInputElement).value).toBe('');
        expect((document.getElementById('profile-identity-token') as HTMLInputElement).value).toBe('');
    });
});

describe('bindDialogClose / handleDialogBackdropClick', () => {
    it('routes cancel and close events to onClose', () => {
        const panel = document.getElementById('test-dialog') as HTMLElement;
        const onClose = vi.fn();
        modals.bindDialogClose('test-dialog', onClose);

        panel.dispatchEvent(new Event('cancel'));
        panel.dispatchEvent(new Event('close'));

        expect(onClose).toHaveBeenCalledTimes(2);
    });

    it('bindDialogClose is a no-op for a missing panel', () => {
        expect(() => modals.bindDialogClose('no-such-dialog', vi.fn())).not.toThrow();
    });

    it('closes only on backdrop clicks (target is the dialog itself while open)', () => {
        const panel = document.getElementById('test-dialog') as unknown as HTMLElement & { open: boolean };
        modals.bindDialogClose('test-dialog', vi.fn());
        panel.open = true;

        // Click on a child bubbles with target != dialog: menu stays open.
        (document.getElementById('test-dialog-child') as HTMLElement)
            .dispatchEvent(new MouseEvent('click', { bubbles: true }));
        expect(panel.open).toBe(true);

        // Click on the dimmed area targets the dialog itself: it closes.
        panel.dispatchEvent(new MouseEvent('click', { bubbles: true }));
        expect(panel.open).toBe(false);
    });

    it('handleDialogBackdropClick honours this/target/open like a DOM listener', () => {
        const panel = document.getElementById('test-dialog') as unknown as { open: boolean };
        const child = document.getElementById('test-dialog-child') as HTMLElement;

        panel.open = true;
        modals.handleDialogBackdropClick.call(panel, { target: child } as unknown as MouseEvent);
        expect(panel.open).toBe(true);

        const closeSpy = vi.spyOn(panel as unknown as HTMLElement, 'close');
        modals.handleDialogBackdropClick.call(panel, { target: panel } as unknown as MouseEvent);
        expect(closeSpy).toHaveBeenCalled();

        panel.open = false;
        closeSpy.mockClear();
        modals.handleDialogBackdropClick.call(panel, { target: panel } as unknown as MouseEvent);
        expect(closeSpy).not.toHaveBeenCalled();
    });
});

describe('toggleMobileUserMenu / closeMobileUserMenu', () => {
    function seedTopbar() {
        (document.getElementById('user-name') as HTMLElement).textContent = 'Ada L.';
    }

    it('toggle opens the menu synced with the topbar name, keeps the emblem static, and focuses the first button', () => {
        seedTopbar();
        const menu = document.getElementById('mobile-user-menu') as unknown as HTMLElement & { open: boolean };
        const emblemBefore = (document.getElementById('user-avatar') as HTMLElement).innerHTML;

        modals.toggleMobileUserMenu();

        expect(menu.open).toBe(true);
        expect(menu.classList.contains('hidden')).toBe(false);
        expect(document.querySelectorAll('.user-avatar')).toHaveLength(0);
        expect(document.getElementById('mobile-user-menu-avatar')).toBeNull();
        expect((document.getElementById('user-avatar') as HTMLElement).innerHTML).toBe(emblemBefore);
        expect((document.getElementById('mobile-user-menu-name') as HTMLElement).textContent).toBe('Ada L.');
        expect(document.activeElement).toBe(document.getElementById('mobile-menu-profile'));
    });

    it('toggle on an open menu closes it and the close cleanup hides menu and overlay', () => {
        seedTopbar();
        const menu = document.getElementById('mobile-user-menu') as unknown as HTMLElement & { open: boolean };
        const overlay = document.getElementById('mobile-user-menu-overlay') as HTMLElement;
        modals.toggleMobileUserMenu();
        overlay.classList.remove('hidden');

        modals.toggleMobileUserMenu();

        expect(menu.open).toBe(false);
        expect(menu.classList.contains('hidden')).toBe(true);
        expect(overlay.classList.contains('hidden')).toBe(true);
    });

    it('closeMobileUserMenu closes an open menu; handleMobileUserMenuClose hides menu and overlay', () => {
        const menu = document.getElementById('mobile-user-menu') as unknown as HTMLElement & { open: boolean };
        const overlay = document.getElementById('mobile-user-menu-overlay') as HTMLElement;
        menu.open = true;
        menu.classList.remove('hidden');
        overlay.classList.remove('hidden');

        modals.closeMobileUserMenu();
        expect(menu.open).toBe(false);

        menu.classList.remove('hidden');
        modals.handleMobileUserMenuClose();
        expect(menu.classList.contains('hidden')).toBe(true);
        expect(overlay.classList.contains('hidden')).toBe(true);
    });

    it('toggle/close are no-ops when the menu element is missing', () => {
        document.getElementById('mobile-user-menu')!.remove();
        expect(() => modals.toggleMobileUserMenu()).not.toThrow();
        expect(() => modals.closeMobileUserMenu()).not.toThrow();
        expect(() => modals.handleMobileUserMenuClose()).not.toThrow();
    });
});

describe('getCurrentUserName', () => {
    it('prefers display_name, falls back to username, and returns empty without a user', () => {
        expect(modals.getCurrentUserName(makeDeps())).toBe('Ada L.');
        expect(modals.getCurrentUserName(makeDeps({ username: 'beto' }))).toBe('beto');
        expect(modals.getCurrentUserName(makeDeps(null))).toBe('');
        expect(modals.getCurrentUserName()).toBe('');
    });
});

// 24.10-05 (gap G-01): project/remote modals extracted from app.js.
// Each function validates its slice of the deps bag fail-fast (WR-03)
// before touching the DOM, so every happy-path test is paired with a
// partial-bag throw that pins "no mutation happened".
describe('showCreateProjectModal / setupProjectStoragePicker', () => {
    function seedCreateDom() {
        document.body.innerHTML = `
            <button id="btn-nuevo" type="button">Nuevo proyecto</button>
            <div class="modal" id="create-project-modal">
                <div class="modal-content">
                    <input id="project-name" type="text">
                    <input id="project-storage" type="text" value="C:\\viejo">
                    <span id="project-storage-mark">stale</span>
                    <datalist id="project-storage-list"></datalist>
                </div>
            </div>`;
        return {
            modal: document.getElementById('create-project-modal') as HTMLElement,
            storage: document.getElementById('project-storage') as HTMLInputElement,
            mark: document.getElementById('project-storage-mark') as HTMLElement,
        };
    }

    it('opens the create flow: active + trigger remembered + focus trapped, storage cleared and picker wired', () => {
        const { modal, storage, mark } = seedCreateDom();
        const deps = makeProjectDeps();
        (document.getElementById('btn-nuevo') as HTMLElement).focus();

        modals.showCreateProjectModal(deps);

        expect(modal.classList.contains('active')).toBe(true);
        expect(modal.querySelector('.modal-content')!.getAttribute('data-trigger-id')).toBe('btn-nuevo');
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
        // Storage cleared, picker wired once, initial mark painted empty.
        expect(storage.value).toBe('');
        expect(storage.dataset.pickerWired).toBe('1');
        expect(mark.textContent).toBe('');
        expect(document.activeElement).toBe(document.getElementById('project-name'));
    });

    it('WR-03: a partial bag fails fast before opening or clearing anything', () => {
        const { modal, storage, mark } = seedCreateDom();
        const trapFocus = vi.fn();

        expect(() => modals.showCreateProjectModal({ trapFocus: undefined })).toThrow(TypeError);

        expect(modal.classList.contains('active')).toBe(false);
        expect(storage.value).toBe('C:\\viejo');
        expect(mark.textContent).toBe('stale');
        expect(trapFocus).not.toHaveBeenCalled();
    });

    it('setup wires the 180ms debounce to the bag refresh exactly once', () => {
        vi.useFakeTimers();
        try {
            const { storage, mark } = seedCreateDom();
            const deps = makeProjectDeps();

            modals.setupProjectStoragePicker(deps);
            // Second wiring is a no-op (dataset guard), like production.
            modals.setupProjectStoragePicker(deps);
            expect(mark.textContent).toBe('');

            storage.dispatchEvent(new Event('input'));
            expect(deps.refreshProjectStorageSuggestions).not.toHaveBeenCalled();
            vi.advanceTimersByTime(179);
            expect(deps.refreshProjectStorageSuggestions).not.toHaveBeenCalled();
            vi.advanceTimersByTime(1);
            expect(deps.refreshProjectStorageSuggestions).toHaveBeenCalledTimes(1);
        } finally {
            vi.useRealTimers();
        }
    });

    it('WR-03: setup with a partial bag throws before wiring the input', () => {
        const { storage } = seedCreateDom();
        expect(() => modals.setupProjectStoragePicker({ refreshProjectStorageSuggestions: undefined })).toThrow(TypeError);
        expect(storage.dataset.pickerWired).toBeUndefined();
    });
});

describe('markProjectStorageExists', () => {
    it('paints empty / existe / no-existe with the verbatim Spanish copy and colors', () => {
        document.body.innerHTML = '<span id="project-storage-mark">stale</span>';
        const mark = document.getElementById('project-storage-mark') as HTMLElement;

        modals.markProjectStorageExists(null);
        expect(mark.textContent).toBe('');

        modals.markProjectStorageExists(true);
        expect(mark.textContent).toBe('✓ existe');
        expect(mark.style.color).toBe('var(--success,#059669)');

        modals.markProjectStorageExists(false);
        expect(mark.textContent).toBe('Esa ruta no existe en este equipo. Elige una sugerencia de la lista.');
        expect(mark.style.color).toBe('var(--error,#ef4444)');
    });

    it('is a no-op when the mark element is absent', () => {
        document.body.innerHTML = '';
        expect(() => modals.markProjectStorageExists(true)).not.toThrow();
        expect(() => modals.markProjectStorageExists(null)).not.toThrow();
    });
});

describe('showServerShareModal', () => {
    function seedShareDom() {
        document.body.innerHTML = `
            <button id="btn-servidor" type="button">Servidor</button>
            <div class="modal" id="server-share-modal">
                <div class="modal-content">
                    <input id="server-share-optin" type="checkbox" checked>
                    <button id="server-share-generate" type="button">Generar</button>
                    <div id="server-share-output" style="display:block"></div>
                    <button id="server-share-copy" type="button" style="display:block">Copiar</button>
                    <input id="server-share-link" type="text" value="stale-link">
                </div>
            </div>`;
        return document.getElementById('server-share-modal') as HTMLElement;
    }

    it('resets to the pristine share state, opens and traps focus', () => {
        const modal = seedShareDom();
        const deps = makeProjectDeps();
        (document.getElementById('btn-servidor') as HTMLElement).focus();

        modals.showServerShareModal(deps);

        expect(modal.classList.contains('active')).toBe(true);
        expect(modal.querySelector('.modal-content')!.getAttribute('data-trigger-id')).toBe('btn-servidor');
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
        expect((document.getElementById('server-share-optin') as HTMLInputElement).checked).toBe(false);
        expect((document.getElementById('server-share-generate') as HTMLButtonElement).disabled).toBe(true);
        expect((document.getElementById('server-share-output') as HTMLElement).style.display).toBe('none');
        expect((document.getElementById('server-share-copy') as HTMLElement).style.display).toBe('none');
        expect((document.getElementById('server-share-link') as HTMLInputElement).value).toBe('');
    });

    it('returns silently without a modal element; WR-03 partial bag throws before activating', () => {
        document.body.innerHTML = '';
        const deps = makeProjectDeps();
        expect(() => modals.showServerShareModal(deps)).not.toThrow();

        const modal = seedShareDom();
        expect(() => modals.showServerShareModal({ trapFocus: undefined })).toThrow(TypeError);
        expect(modal.classList.contains('active')).toBe(false);
        // Dirty state untouched by the failed call.
        expect((document.getElementById('server-share-link') as HTMLInputElement).value).toBe('stale-link');
        expect(deps.trapFocus).not.toHaveBeenCalled();
    });
});

describe('showInviteToProjectModal', () => {
    function seedInviteDom() {
        document.body.innerHTML = `
            <button id="btn-invitar" type="button">Invitar miembro</button>
            <div class="modal" id="invite-project-modal">
                <div class="modal-content">
                    <input id="invite-folder" type="text" value="vieja">
                </div>
            </div>`;
        return {
            modal: document.getElementById('invite-project-modal') as HTMLElement,
            folder: document.getElementById('invite-folder') as HTMLInputElement,
        };
    }

    it('with a current project: resets known member, starts folder at /, opens and traps focus', async () => {
        const { modal, folder } = seedInviteDom();
        const deps = makeProjectDeps();
        (document.getElementById('btn-invitar') as HTMLElement).focus();

        await modals.showInviteToProjectModal(deps);

        expect(deps.resetInviteKnownMember).toHaveBeenCalledTimes(1);
        expect(folder.value).toBe('/');
        expect(modal.classList.contains('active')).toBe(true);
        expect(modal.querySelector('.modal-content')!.getAttribute('data-trigger-id')).toBe('btn-invitar');
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
    });

    it('without a current project it returns without resetting or opening', async () => {
        const { modal, folder } = seedInviteDom();
        const deps = makeProjectDeps({ getCurrentProject: () => null });

        await modals.showInviteToProjectModal(deps);

        expect(deps.resetInviteKnownMember).not.toHaveBeenCalled();
        expect(folder.value).toBe('vieja');
        expect(modal.classList.contains('active')).toBe(false);
        expect(deps.trapFocus).not.toHaveBeenCalled();
    });

    it('consults getCurrentProject at show time (live getter behind one bag)', async () => {
        const { modal, folder } = seedInviteDom();
        let proj: { id: number } | null = null;
        const deps = makeProjectDeps({ getCurrentProject: () => proj });

        await modals.showInviteToProjectModal(deps);
        expect(modal.classList.contains('active')).toBe(false);
        expect(deps.resetInviteKnownMember).not.toHaveBeenCalled();

        // Same bag, flipped backing state — the getter is read at show
        // time, mirroring modalsDeps()' live getter in app.js.
        proj = { id: 7 };
        await modals.showInviteToProjectModal(deps);

        expect(deps.resetInviteKnownMember).toHaveBeenCalledTimes(1);
        expect(folder.value).toBe('/');
        expect(modal.classList.contains('active')).toBe(true);
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
    });

    it('WR-03: a partial bag rejects with TypeError before any reset or DOM change', async () => {
        const { modal, folder } = seedInviteDom();
        const deps = makeProjectDeps({ trapFocus: undefined });

        await expect(modals.showInviteToProjectModal(deps)).rejects.toThrow(TypeError);

        expect(deps.resetInviteKnownMember).not.toHaveBeenCalled();
        expect(folder.value).toBe('vieja');
        expect(modal.classList.contains('active')).toBe(false);
    });
});

describe('renderInviteLinkModal', () => {
    function seedLinkDom() {
        document.body.innerHTML = `
            <span id="invite-link-title">old-title</span>
            <span id="invite-link-msg">old-msg</span>
            <input id="invite-link-url" type="text" value="old-url">
            <div id="invite-qr-wrap" hidden><div id="invite-qr"></div></div>
            <div class="modal" id="invite-link-modal"><div class="modal-content"></div></div>`;
        return {
            modal: document.getElementById('invite-link-modal') as HTMLElement,
            url: document.getElementById('invite-link-url') as HTMLInputElement,
        };
    }

    it('prefers the custodian URL, paints the deferred-delivery copy and opens the modal', () => {
        const { modal, url } = seedLinkDom();
        const deps = makeProjectDeps();

        modals.renderInviteLinkModal(
            { token: 'abc', server_url: 'http://propietario:9091', custodian_url: 'http://custodio:9091' },
            deps,
        );

        expect(url.value).toBe('http://custodio:9091/join?join_token=abc');
        expect(document.getElementById('invite-link-title')!.textContent).toBe('Invitación Creada');
        expect(document.getElementById('invite-link-msg')!.textContent)
            .toBe('Tu contacto no está despierto, pero podrá acceder a tu proyecto cuando se despierte con este enlace.');
        expect(modal.classList.contains('active')).toBe(true);
        expect(deps.trapFocus).toHaveBeenCalledWith(modal);
    });

    it('falls back to the server URL, then to the bare (unencoded) token without any URL', () => {
        const { url } = seedLinkDom();
        const deps = makeProjectDeps();

        modals.renderInviteLinkModal({ token: 'abc', server_url: 'http://propietario:9091' }, deps);
        expect(url.value).toBe('http://propietario:9091/join?join_token=abc');

        // D-03: with a URL the token is encodeURIComponent-encoded in
        // the query (base64 tokens may contain +/=&) — contrast with
        // the bare fallback below, where the same token stays raw.
        modals.renderInviteLinkModal({ token: 'a+b=&', custodian_url: 'http://c:9091' }, deps);
        expect(url.value).toBe('http://c:9091/join?join_token=a%2Bb%3D%26');

        modals.renderInviteLinkModal({ token: 'a+b=&' }, deps);
        expect(url.value).toBe('a+b=&');
    });

    it('QR: encodes the exact invite link value into the existing modal and hides for empty value', async () => {
        const { url } = seedLinkDom();
        const deps = makeProjectDeps();
        qrToDataURL.mockClear();

        modals.renderInviteLinkModal({ token: 'abc', custodian_url: 'http://c:9091' }, deps);
        await vi.waitFor(() => expect(qrToDataURL).toHaveBeenCalledWith(url.value, { width: 288, margin: 1 }));
        await vi.waitFor(() => {
            expect((document.getElementById('invite-qr-wrap') as HTMLElement).hidden).toBe(false);
        });
        const img = document.querySelector('#invite-qr img') as HTMLImageElement;
        expect(img).not.toBeNull();
        expect(img.src).toContain('data:image/png;base64,FAKEQR');

        modals.renderInviteLinkModal({ token: '' }, deps);
        expect((document.getElementById('invite-qr-wrap') as HTMLElement).hidden).toBe(true);
    });

    it('WR-03: a partial bag throws before painting title or link', () => {
        const { modal, url } = seedLinkDom();

        expect(() => modals.renderInviteLinkModal({ token: 'abc', server_url: 'http://x:9091' }, { trapFocus: undefined })).toThrow(TypeError);

        expect(document.getElementById('invite-link-title')!.textContent).toBe('old-title');
        expect(url.value).toBe('old-url');
        expect(modal.classList.contains('active')).toBe(false);
    });
});

describe('RemotePurgeModal', () => {
    // jsdom may not provide requestAnimationFrame; the dialog only uses
    // it to add the open class, so running the callback inline is enough.
    function ensureRaf() {
        const g = globalThis as { requestAnimationFrame?: (cb: () => void) => number };
        if (typeof g.requestAnimationFrame !== 'function') {
            g.requestAnimationFrame = (cb) => { cb(); return 0; };
        }
    }

    function purgeOverlay(): HTMLElement {
        const btn = document.querySelector('[data-scope="workspace"]') as HTMLElement | null;
        return btn!.closest('.modal') as HTMLElement;
    }

    it('stays pending until an explicit choice; "workspace" resolves without deleting anything', async () => {
        ensureRaf();
        const deps = makeProjectDeps();
        let settled = false;

        const promise = modals.RemotePurgeModal.show(
            'Mi remoto', 'C:\\Proyectos\\MiRemoto',
            { incoming_changes: 2, local_backups: 1, trash_items: 3, pending_changes: 4 },
            deps,
        );
        void promise.then(() => { settled = true; });

        const overlay = purgeOverlay();
        expect(overlay).toBeTruthy();
        expect(document.getElementById('purge-title')!.textContent).toBe('Quitar "Mi remoto"');
        expect(overlay.textContent).toContain('2 cambio(s) entrante(s)');
        expect(overlay.textContent).toContain('1 copia(s) de seguridad');
        expect(overlay.textContent).toContain('3 elemento(s) en la papelera');
        expect(overlay.textContent).toContain('4 cambio(s) pendiente(s) de enviar');
        expect(overlay.querySelector('code')!.textContent).toBe('C:\\Proyectos\\MiRemoto');
        expect(overlay.querySelector('[data-scope="everything"]')).toBeTruthy();
        expect(deps.trapFocus).toHaveBeenCalledWith(overlay);

        await flush();
        expect(settled).toBe(false);

        (overlay.querySelector('[data-scope="workspace"]') as HTMLElement).click();
        await expect(promise).resolves.toBe('workspace');
        expect(deps.releaseFocusTrap).toHaveBeenCalledWith(overlay);

        // The overlay removes itself after the dismiss fade (150ms).
        await new Promise((resolve) => setTimeout(resolve, 200));
        expect(document.body.contains(overlay)).toBe(false);
    });

    it('resolves "everything" only on the destructive button, with HTML-special input escaped', async () => {
        ensureRaf();
        const deps = makeProjectDeps();
        const projectName = '<img src=x onerror="alert(1)">&"\'';
        const localPath = 'C:\\<b>x</b>&"\'';

        const promise = modals.RemotePurgeModal.show(projectName, localPath, { incoming_changes: 1 }, deps);
        const overlay = purgeOverlay();

        // Escaping is asserted, not just exercised: no element is
        // injected and the title/path render the literals as text.
        expect(overlay.querySelector('img')).toBeNull();
        expect(overlay.querySelector('b')).toBeNull();
        expect(document.getElementById('purge-title')!.textContent).toBe(`Quitar "${projectName}"`);
        expect(overlay.querySelector('code')!.textContent).toBe(localPath);
        expect(overlay.textContent).toContain('1 cambio(s) entrante(s)');

        (overlay.querySelector('[data-scope="everything"]') as HTMLElement).click();
        await expect(promise).resolves.toBe('everything');
        expect(deps.releaseFocusTrap).toHaveBeenCalledWith(overlay);
    });

    it('cancel (empty scope) resolves null — no scope, no deletion', async () => {
        ensureRaf();
        const deps = makeProjectDeps();

        const promise = modals.RemotePurgeModal.show('Mi remoto', 'C:\\Proyectos\\MiRemoto', null, deps);
        const overlay = purgeOverlay();
        (overlay.querySelector('[data-scope=""]') as HTMLElement).click();

        await expect(promise).resolves.toBeNull();
        expect(deps.releaseFocusTrap).toHaveBeenCalledWith(overlay);
    });

    it('backdrop click and Escape both resolve null; without localPath there is no destructive option', async () => {
        ensureRaf();
        const deps = makeProjectDeps();

        const byBackdrop = modals.RemotePurgeModal.show('Sin carpeta', null, null, deps);
        let overlay = purgeOverlay();
        expect(overlay.querySelector('[data-scope="everything"]')).toBeNull();
        overlay.dispatchEvent(new MouseEvent('click', { bubbles: true }));
        await expect(byBackdrop).resolves.toBeNull();

        const byEscape = modals.RemotePurgeModal.show('Sin carpeta', null, null, deps);
        overlay = purgeOverlay();
        overlay.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
        await expect(byEscape).resolves.toBeNull();
    });

    it('WR-01: overlapping shows release each overlay with its own bag; dismiss is idempotent', async () => {
        ensureRaf();
        const depsA = makeProjectDeps();
        const depsB = makeProjectDeps();

        const promiseA = modals.RemotePurgeModal.show('Proyecto A', 'C:\\A', null, depsA);
        const overlayA = purgeOverlay();
        expect(depsA.trapFocus).toHaveBeenCalledWith(overlayA);

        // Show B while A is still open: A must be dismissed (resolving
        // null) and released with A's own releaseFocusTrap — never B's.
        const promiseB = modals.RemotePurgeModal.show('Proyecto B', 'C:\\B', null, depsB);
        await expect(promiseA).resolves.toBeNull();
        expect(depsA.releaseFocusTrap).toHaveBeenCalledTimes(1);
        expect(depsA.releaseFocusTrap).toHaveBeenCalledWith(overlayA);
        expect(depsB.releaseFocusTrap).not.toHaveBeenCalled();

        // B is the other purge overlay still in the DOM (A fades out).
        const overlayB = Array.from(document.querySelectorAll<HTMLElement>('[data-scope="workspace"]'))
            .map((btn) => btn.closest('.modal') as HTMLElement)
            .find((el) => el !== overlayA)!;
        expect(depsB.trapFocus).toHaveBeenCalledWith(overlayB);

        (overlayB.querySelector('[data-scope="workspace"]') as HTMLElement).click();
        await expect(promiseB).resolves.toBe('workspace');
        expect(depsB.releaseFocusTrap).toHaveBeenCalledTimes(1);
        expect(depsB.releaseFocusTrap).toHaveBeenCalledWith(overlayB);

        // Dismissing again with nothing open is a harmless no-op: no
        // throw and no second release for either bag.
        expect(() => modals.RemotePurgeModal._dismiss(null)).not.toThrow();
        expect(() => modals.RemotePurgeModal._dismiss(null)).not.toThrow();
        expect(depsA.releaseFocusTrap).toHaveBeenCalledTimes(1);
        expect(depsB.releaseFocusTrap).toHaveBeenCalledTimes(1);
    });

    it('WR-03: a partial bag throws synchronously before any overlay/render', () => {
        ensureRaf();
        const trapFocus = vi.fn();

        expect(() => modals.RemotePurgeModal.show('X', 'C:\\x', null, { trapFocus: undefined })).toThrow(TypeError);

        expect(document.querySelector('[data-scope="workspace"]')).toBeNull();
        expect(document.getElementById('purge-title')).toBeNull();
        expect(trapFocus).not.toHaveBeenCalled();
    });
});
