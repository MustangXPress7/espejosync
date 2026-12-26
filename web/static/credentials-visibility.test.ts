// @vitest-environment jsdom
/**
 * REGRESIÓN D-31 — credenciales ocultas por defecto, revelado por «ojo» y copia
 * por el único copiador canónico. El toast de éxito solo es honesto si
 * writeText resolvió (INV-12). Se ejercita el bundle real y el delegado real.
 */
import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const DID = 'did:ed25519:PRUEBA_CREDENCIAL_ABCDEF1234567890';
const FIELD_IDS = [
    'server-share-link',
    'contact-share-link',
    'invite-link-url',
    'profile-identity-token',
    'identity-token',
];
// `act_133` is the credential reveal action; `act_131` belongs to the
// conflict modal's Sobrescribir button and must not be reused.
const REVEAL_ACTION = 'act_133';

function credentialRow(id: string): string {
    return `<div class="credential-row">
        <input type="password" id="${id}" readonly class="font-mono text-xs">
        <button type="button" class="credential-reveal" data-action="${REVEAL_ACTION}" data-reveal-target="${id}" aria-label="Ver" title="Ver" aria-pressed="false">👁</button>
        <button type="button" class="credential-copy" data-action="act_23">Copiar</button>
    </div>`;
}

function mountCredentials(): void {
    document.body.innerHTML = `
        <div id="toast-container"></div>
        ${FIELD_IDS.map(credentialRow).join('\n')}
    `;
    // The DID lives only in the input value property — never in markup,
    // title, aria-label or textContent.
    for (const id of FIELD_IDS) {
        (document.getElementById(id) as HTMLInputElement).value = DID;
    }
}

let writeText: ReturnType<typeof vi.fn>;

describe('D-31 — credenciales ocultas, ojo y copiador único (INV-12)', () => {
    beforeAll(async () => {
        Object.defineProperty(globalThis, 'localStorage', {
            configurable: true,
            value: { getItem: () => null, setItem: () => {}, removeItem: () => {}, clear: () => {} },
        });
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async () => { throw new Error('identity not available in this test'); }),
        });
        await import('./dist/app.js');
    });

    beforeEach(() => {
        mountCredentials();
        writeText = vi.fn().mockResolvedValue(undefined);
        Object.defineProperty(navigator, 'clipboard', {
            configurable: true,
            value: { writeText },
        });
    });

    it('en el primer render los cinco campos están ocultos y el DID no aparece en texto ni atributos', () => {
        for (const id of FIELD_IDS) {
            const input = document.getElementById(id) as HTMLInputElement;
            expect(input, `${id} debe existir`).not.toBeNull();
            expect(input.type, `${id} debe empezar oculto`).toBe('password');
        }
        expect(document.body.textContent).not.toContain(DID);
        expect(document.body.innerHTML).not.toContain(DID);
        for (const el of Array.from(document.querySelectorAll('[title], [aria-label]'))) {
            expect(el.getAttribute('title') || '').not.toContain(DID);
            expect(el.getAttribute('aria-label') || '').not.toContain(DID);
        }
    });

    it('el ojo de #identity-token alterna Ver/Ocultar sin tocar el valor', async () => {
        const input = document.getElementById('identity-token') as HTMLInputElement;
        const eye = document.querySelector('[data-reveal-target="identity-token"]') as HTMLButtonElement;

        eye.click();
        await new Promise(resolve => setTimeout(resolve, 40));
        expect(input.type).toBe('text');
        expect(eye.getAttribute('aria-label')).toBe('Ocultar');
        expect(eye.getAttribute('title')).toBe('Ocultar');
        expect(eye.getAttribute('aria-pressed')).toBe('true');
        expect(input.value).toBe(DID);

        eye.click();
        await new Promise(resolve => setTimeout(resolve, 40));
        expect(input.type).toBe('password');
        expect(eye.getAttribute('aria-label')).toBe('Ver');
        expect(eye.getAttribute('title')).toBe('Ver');
        expect(eye.getAttribute('aria-pressed')).toBe('false');
        expect(input.value).toBe(DID);
    });

    it('con writeText resuelto, copiar muestra el toast de éxito y copia el value exacto', async () => {
        const input = document.getElementById('identity-token') as HTMLInputElement;
        const copy = document.querySelector('[data-reveal-target="identity-token"]')
            ?.parentElement?.querySelector('.credential-copy') as HTMLButtonElement;

        copy.click();
        await new Promise(resolve => setTimeout(resolve, 60));

        expect(writeText).toHaveBeenCalledTimes(1);
        expect(writeText.mock.calls[0][0]).toBe(input.value);
        const toast = document.querySelector('#toast-container .toast-success');
        expect(toast, 'debe aparecer el toast de éxito').not.toBeNull();
        expect(toast?.textContent).toContain('Token de identidad copiado');
        expect(toast?.textContent).not.toContain(DID);
        expect(input.type).toBe('password');
    });

    it('con writeText rechazado no hay toast de éxito y sí de error', async () => {
        writeText.mockRejectedValueOnce(new Error('clipboard denied'));
        const copy = document.querySelector('[data-reveal-target="identity-token"]')
            ?.parentElement?.querySelector('.credential-copy') as HTMLButtonElement;

        copy.click();
        await new Promise(resolve => setTimeout(resolve, 60));

        expect(writeText).toHaveBeenCalledTimes(1);
        expect(document.querySelector('#toast-container .toast-success')).toBeNull();
        const error = document.querySelector('#toast-container .toast-error');
        expect(error, 'debe aparecer el toast de error').not.toBeNull();
        expect(error?.textContent).toContain('No se pudo copiar el token');
    });

    // CR-01 regression: on a fresh session the Conexión field (#identity-token)
    // is mounted but EMPTY, while the profile modal has its own populated field.
    // Clicking Copiar inside "Mi Perfil" must copy the sibling value, not show
    // the false "Token de identidad no disponible" toast (INV-12/INV-13).
    it('copiar desde Mi Perfil con #identity-token vacío usa el campo hermano', async () => {
        document.body.innerHTML = `
            <div id="toast-container"></div>
            <div class="net-status-detail u-flex-col">
                <input type="password" id="identity-token" readonly class="font-mono text-xs">
                <button type="button" class="credential-copy" data-action="act_23">Copiar</button>
            </div>
            <div class="form-group">
                <label>Token de identidad</label>
                <div class="u-flex u-gap-2 u-items-center">
                    <input type="password" id="profile-identity-token" readonly class="font-mono text-xs">
                    <button type="button" class="credential-copy" data-action="act_23">Copiar</button>
                </div>
            </div>
        `;
        // The Conexión field is deliberately left empty: the default tab is the
        // dashboard, so loadIdentityCard() has not run yet.
        (document.getElementById('profile-identity-token') as HTMLInputElement).value = DID;
        const copy = document.querySelector('.form-group .credential-copy') as HTMLButtonElement;

        copy.click();
        await new Promise(resolve => setTimeout(resolve, 60));

        expect(writeText).toHaveBeenCalledTimes(1);
        expect(writeText.mock.calls[0][0]).toBe(DID);
        expect(document.querySelector('#toast-container .toast-success')?.textContent)
            .toContain('Token de identidad copiado');
        expect(document.querySelector('#toast-container .toast-warning')).toBeNull();
    });

    // CR-01: when neither field carries a value, the canonical copier falls
    // back to GET /api/identity instead of reporting a false "unavailable".
    it('con ambos campos vacíos, copiar usa /api/identity como último recurso', async () => {
        document.body.innerHTML = `
            <div id="toast-container"></div>
            <div class="form-group">
                <input type="password" id="identity-token" readonly class="font-mono text-xs">
                <input type="password" id="profile-identity-token" readonly class="font-mono text-xs">
                <button type="button" class="credential-copy" data-action="act_23">Copiar</button>
            </div>
        `;
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async () => ({ ok: true, json: async () => ({ user_id: DID }) })),
        });
        const copy = document.querySelector('.form-group .credential-copy') as HTMLButtonElement;

        copy.click();
        await new Promise(resolve => setTimeout(resolve, 60));

        expect(writeText).toHaveBeenCalledTimes(1);
        expect(writeText.mock.calls[0][0]).toBe(DID);
        expect(document.querySelector('#toast-container .toast-warning')).toBeNull();
        // Restore the throwing fetch for any later test in the file.
        Object.defineProperty(globalThis, 'fetch', {
            configurable: true,
            writable: true,
            value: vi.fn(async () => { throw new Error('identity not available in this test'); }),
        });
    });

    it('copyIdentityToken usa copyToClipboard y app.js no llama a la API del portapapeles', () => {
        const app = readFileSync(resolve(process.cwd(), 'web/static/app.js'), 'utf8');
        // 24.14-06 (etapa 1b): copyIdentityToken moved to ui-misc-actions.js.
        const misc = readFileSync(resolve(process.cwd(), 'web/static/features/ui/ui-misc-actions.js'), 'utf8');
        const start = misc.indexOf('async function copyIdentityToken(');
        expect(start, 'copyIdentityToken debe existir en ui-misc-actions.js').toBeGreaterThan(-1);
        const end = misc.indexOf('function getCurrentUserDID', start);
        expect(end).toBeGreaterThan(start);
        const block = misc.slice(start, end);
        expect(block, 'copyIdentityToken debe pasar por copyToClipboard').toContain('copyToClipboard(');
        expect(block, 'copyIdentityToken no debe llamar a la API directa').not.toContain('navigator.clipboard');
        expect(app, 'un único copiador: sin writeText directo en app.js').not.toContain('navigator.clipboard.writeText');
        expect(app, 'el copiador canónico debe estar importado').toContain("import { copyToClipboard }");
    });

    // INV-12/23.18: an asleep contact gets one planned link, not a pair of
    // addresses to reconcile. The source-level pin keeps the modal markup
    // and its renderer from drifting apart again.
    it('el modal de invitación tiene un único enlace y ningún campo Tailcat', () => {
        const html = readFileSync(resolve(process.cwd(), 'web/index.html'), 'utf8');
        const start = html.indexOf('<div class="modal" id="invite-link-modal">');
        expect(start, 'el modal de invitación debe existir').toBeGreaterThan(-1);
        const end = html.indexOf('id="revoke-member-modal"', start);
        expect(end).toBeGreaterThan(start);
        const modal = html.slice(start, end);
        expect(modal).toContain('role="dialog"');
        expect(modal).toContain('aria-modal="true"');
        expect((modal.match(/<input\b/g) || []).length).toBe(1);
        expect(modal).toContain('id="invite-link-url"');
        expect(modal).not.toContain('invite-link-server');
        expect(modal).not.toContain('invite-link-tc');
        expect(modal).toMatch(/data-action="act_99"[^>]*>Copiar enlace<\/button>/);
        // D-25.6-17: close affordance is icon-only X with aria-label/title="Cerrar" (no visible text node).
        expect(modal).toMatch(/data-action="act_98"[^>]*aria-label="Cerrar"/);
        expect(modal).toMatch(/class="modal-close"[^>]*data-action="act_98"|data-action="act_98"[^>]*class="modal-close"/);

        // 24.10-05: renderInviteLinkModal lives in app-modals.js now
        // (exported); app.js only keeps its delegating wrapper.
        const app = readFileSync(resolve(process.cwd(), 'web/static/features/ui/app-modals.js'), 'utf8');
        const renderStart = app.indexOf('function renderInviteLinkModal(');
        expect(renderStart).toBeGreaterThan(-1);
        const renderEnd = app.indexOf('export const RemotePurgeModal', renderStart);
        expect(renderEnd).toBeGreaterThan(renderStart);
        const render = app.slice(renderStart, renderEnd);
        expect(render).not.toContain('invite-link-server');
        expect(render).not.toContain('invite-link-tc');
        expect(render).toContain("t('share.invite_created_msg')");
        expect(render).toContain('custodian_url');
    });
});
