// @vitest-environment jsdom
/**
 * 23.18-15 (G-23.18-1 / G-23.18-2): the join modal reached by `Nuevo > Proyecto
 * Remoto` must not ask the user to pick a transport, and every persisted remote
 * row must carry the custodian's signed triple rather than the owner's identity.
 *
 * app.js is a classic script with side effects, so it is not importable as a
 * module. The DOM surface is pinned from source and parsed with jsdom; the one
 * self-contained renderer is extracted and exercised against a real jsdom DOM.
 */
import { describe, it, expect, vi } from 'vitest';
// 24.14-06 (etapa 1b): app-modals.js now imports its owners directly; its
// vitest graph reaches TS-flavoured .js seams, stubbed like other suites.
vi.mock('./ui/modal.js', () => ({ openModal: vi.fn(), closeModal: vi.fn() }));
vi.mock('./core/join-utils.js', () => ({ decodeJoinToken: vi.fn(() => null), extractJoinToken: vi.fn(() => null) }));
vi.mock('./features/projects/detail.js', () => ({ initProjectDetailRules: vi.fn() }));
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const indexHtml = () => readFileSync(resolve(root, 'web/index.html'), 'utf8');
// 24.14-06 (etapa 1b): the join bodies moved from app.js to server-actions.js.
const appSource = () => readFileSync(resolve(root, 'web/static/features/server/server-actions.js'), 'utf8');

function slice(src: string, startMarker: string, endMarker: string): string {
    const s = src.indexOf(startMarker);
    expect(s, `no aparece el inicio ${startMarker}`).toBeGreaterThan(-1);
    const e = src.indexOf(endMarker, s);
    expect(e, `no aparece el fin ${endMarker}`).toBeGreaterThan(s);
    // 24.14-06 (etapa 1b): bodies moved into ES modules — strip export prefixes
    // (and a trailing partial 'export ') so extracted slices stay eval-able.
    return src.slice(s, e).replace(/export\s+(async\s+function|function|const)/g, '$1').replace(/\bexport\s*$/, '');
}

describe('G-23.18-2: el modal de unión no pide transporte', () => {
    it('act_8 abre showJoinProjectModal y su modal no contiene control de Tailcat (source + jsdom)', () => {
        const html = indexHtml();
        const app = appSource();

        const dispatcher = slice(app, "['act_8'", "['act_9'");
        expect(dispatcher).toContain('showJoinProjectModal()');

        const modalStart = html.includes('<dialog class="modal" id="join-project-modal">') ? '<dialog class="modal" id="join-project-modal">' : '<div class="modal" id="join-project-modal">';
const modalEnd = html.includes('<dialog class="modal" id="add-contact-did-modal">') ? '<dialog class="modal" id="add-contact-did-modal">' : '<div class="modal" id="add-contact-did-modal">';
const modal = slice(html, modalStart, modalEnd);
        expect(modal).not.toContain('join-tailcat');
        expect(modal).not.toContain('Conectar vía Tailcat');
        expect(modal).not.toContain('Tailcat');

        document.body.innerHTML = modal;
        const dialog = document.getElementById('join-project-modal') as HTMLElement;
        expect(dialog).not.toBeNull();
        expect(dialog.querySelector('input[type="checkbox"]')).toBeNull();
        // solo token, nombre visible y carpeta local
        expect(dialog.querySelectorAll('input')).toHaveLength(3);
        // solo Cancelar y Unirse
        expect(dialog.querySelectorAll('[data-action]')).toHaveLength(2);
    });

    it('el botón Unirse muestra Uniéndose mientras conecta y se restaura siempre', async () => {
        const ih = indexHtml();
const ms = ih.includes('<dialog class="modal" id="join-project-modal">') ? '<dialog class="modal" id="join-project-modal">' : '<div class="modal" id="join-project-modal">';
const me = ih.includes('<dialog class="modal" id="add-contact-did-modal">') ? '<dialog class="modal" id="add-contact-did-modal">' : '<div class="modal" id="add-contact-did-modal">';
const modal = slice(ih, ms, me);
        expect(modal).toContain('id="join-submit"');
        // 24.17: label is localized; the join button id is the stable contract.
        expect(modal).toMatch(/id="join-submit"/);

        const { t } = await import('./lib/i18n.js');
        const serverActions = readFileSync(resolve(root, 'web/static/features/server/server-actions.js'), 'utf8');
        const setter = slice(serverActions, 'function setJoinSubmitting(', 'export async function joinProjectWithToken()');
        const wrapper = slice(serverActions, 'export async function joinProjectWithToken()', 'async function performJoinProjectWithToken()').replace(/^export\s+/m, '');

        function makeJoin(perform: (button: any) => Promise<void>) {
            const button: any = {
                textContent: t('server.join_action'),
                disabled: false,
                attrs: {} as Record<string, string>,
                setAttribute(key: string, value: string) { this.attrs[key] = value; },
            };
            const doc: any = { getElementById: (id: string) => id === 'join-submit' ? button : null };
            // eslint-disable-next-line no-new-func
            const factory = new Function('document', 'performJoinProjectWithToken', 't', `${setter}\n${wrapper}\nreturn joinProjectWithToken;`);
            const join = factory(doc, () => perform(button), t) as () => Promise<void>;
            return { button, join };
        }

        let during = '';
        const pending = makeJoin(async (button) => {
            during = `${button.textContent}|${button.disabled}|${button.attrs['aria-busy']}`;
        });
        await pending.join();
        expect(during).toBe(`${t('server.joining')}|true|true`);
        expect(pending.button.textContent).toBe(t('server.join_action'));
        expect(pending.button.disabled).toBe(false);
        expect(pending.button.attrs['aria-busy']).toBe('false');

        const failed = makeJoin(() => Promise.reject(new Error('offline')));
        await expect(failed.join()).rejects.toThrow('offline');
        expect(failed.button.textContent).toBe(t('server.join_action'));
        expect(failed.button.disabled).toBe(false);
    });

    it('la apertura y la unión ya no manipulan el control de transporte', () => {
        const app = appSource();
        const show = slice(app, 'function showJoinProjectModal()', 'function setJoinSubmitting(');
        expect(show).not.toContain('join-tailcat');

        const join = slice(app, 'async function joinProjectWithToken()', 'function sleep(');
        expect(join).not.toContain('join-tailcat');
        expect(join).not.toContain('tcWrap');
        expect(join).not.toContain('u-js-hidden');
    });

        it('el texto de Tailcat activo describe una ruta automática y no pide marcar nada', () => {
        // 24.14-04 Task 1: the Tailcat status hint moved to network-polling.js;
        // pins read shell + owning module together (same strings).
        const app = appSource() + '\n' + readFileSync(resolve(root, 'web/static/features/network/network-polling.js'), 'utf8');
        expect(app).toContain("t('network.tailcat_active_hint')");
        expect(app).not.toContain('deben marcar');
        expect(app).not.toContain('Conectar vía Tailcat');
        // las ramas de error y de túnel inactivo se conservan
        expect(app).toContain("t('network.error_prefix'");
        expect(app).toContain("t('network.tailcat_create_hint')");
    });
});

describe('G-23.18-1: la triple del custodio se propaga sin salto al propietario', () => {
    it('preview-join recibe el tc_addr/tc_port firmado del token', () => {
        const join = slice(appSource(), 'async function joinProjectWithToken()', 'function sleep(');
        expect(join).toContain('tc_addr: payload.tc_addr || \'\', tc_port: payload.tc_port || 0, server_url: payload.server_url || baseUrl');
    });

    it('la rama proxy guarda primero la triple devuelta por preview-join', () => {
        const join = slice(appSource(), 'async function joinProjectWithToken()', 'function sleep(');
        const save = slice(join, 'server_url: data.server_url || payload.custodian_url', "}).catch(() => null);");
        expect(save).toContain('data.server_url || payload.custodian_url || payload.server_url || baseUrl');
        expect(save).toContain('tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || \'\'');
        expect(save).toContain('tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0');
    });

    it('la rama directa aplica la misma resolución del custodio', () => {
        const join = slice(appSource(), 'async function joinProjectWithToken()', 'function sleep(');
        const save = slice(join, 'server_url: data.server_url || data.custodian_url', "}).catch(() => null);");
        expect(save).toContain('data.server_url || data.custodian_url || payload.custodian_url || payload.server_url || baseUrl');
        expect(save).toContain('tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || \'\'');
        expect(save).toContain('tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0');
    });

    it('renderInviteLinkModal prefiere la URL del custodio (jsdom)', async () => {
        // 24.10-05: the renderer lives in app-modals.js (deps bag); import
        // the real module instead of extracting its source from app.js.
        const { renderInviteLinkModal } = await import('./features/ui/app-modals.js');
        document.body.innerHTML = `
            <span id="invite-link-title"></span>
            <span id="invite-link-msg"></span>
            <input id="invite-link-url" />
            <dialog class="modal" id="invite-link-modal"><div class="modal-content"></div></dialog>
        `;
        const deps = { trapFocus: () => {} };
        renderInviteLinkModal({ token: 'abc', server_url: 'http://propietario:9091', custodian_url: 'http://custodio:9091' }, deps);
        const input = document.getElementById('invite-link-url') as HTMLInputElement;
        expect(input.value).toBe('http://custodio:9091/join?join_token=abc');
        // sin custodio conocido se mantiene el enlace del propietario
        renderInviteLinkModal({ token: 'abc', server_url: 'http://propietario:9091' }, deps);
        expect(input.value).toBe('http://propietario:9091/join?join_token=abc');
    });
});
