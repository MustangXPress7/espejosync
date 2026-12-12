// @vitest-environment jsdom
/**
 * D-24.10-02: profile modal, mobile user menu and dialog-close helpers moved
 * out of app.js into this module. These tests pin the extracted contracts
 * directly against the module: showProfileModal open/close (including the
 * trigger-focus return consumed by ui/modal-dropdown.js closeModal),
 * bindDialogClose cancel/close/backdrop routing, toggleMobileUserMenu
 * open/close with topbar sync, and getCurrentUserName/updateUserDisplay
 * fallbacks. State and services cross via the same deps bag app.js builds
 * in modalsDeps(), so a fresh module instance with an explicit bag is the
 * real surface.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';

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

beforeEach(async () => {
    vi.resetModules();
    document.body.innerHTML = `
        <button id="btn-perfil" type="button">Mi Perfil</button>
        <div class="user-avatar" id="user-avatar">?</div>
        <span id="user-name">---</span>
        <div class="user-avatar" id="mobile-user-avatar">?</div>
        <dialog class="mobile-user-menu hidden" id="mobile-user-menu">
            <div class="modal-content">
                <span class="user-avatar" id="mobile-user-menu-avatar"></span>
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
        (document.getElementById('user-avatar') as HTMLElement).textContent = 'A';
        (document.getElementById('user-name') as HTMLElement).textContent = 'Ada L.';
    }

    it('toggle opens the menu synced with the topbar avatar/name and focuses the first button', () => {
        seedTopbar();
        const menu = document.getElementById('mobile-user-menu') as unknown as HTMLElement & { open: boolean };

        modals.toggleMobileUserMenu();

        expect(menu.open).toBe(true);
        expect(menu.classList.contains('hidden')).toBe(false);
        expect((document.getElementById('mobile-user-menu-avatar') as HTMLElement).textContent).toBe('A');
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

describe('updateUserDisplay', () => {
    it('paints avatar initial, visible name and the mobile avatar from the current user', () => {
        modals.updateUserDisplay(makeDeps());

        expect((document.getElementById('user-avatar') as HTMLElement).textContent).toBe('A');
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('Ada L.');
        expect((document.getElementById('mobile-user-avatar') as HTMLElement).textContent).toBe('A');
    });

    it('falls back to username (uppercased initial) without a display name', () => {
        modals.updateUserDisplay(makeDeps({ username: 'beto' }));

        expect((document.getElementById('user-avatar') as HTMLElement).textContent).toBe('B');
        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('beto');
    });

    it('leaves the topbar text untouched without a current user, still syncing the mobile avatar', () => {
        (document.getElementById('user-avatar') as HTMLElement).textContent = 'Z';

        modals.updateUserDisplay(makeDeps(null));

        expect((document.getElementById('user-name') as HTMLElement).textContent).toBe('---');
        expect((document.getElementById('mobile-user-avatar') as HTMLElement).textContent).toBe('Z');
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
