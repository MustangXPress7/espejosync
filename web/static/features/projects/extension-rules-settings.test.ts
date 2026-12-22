// @vitest-environment jsdom
/**
 * 23.19-10 (Task 1): the new application-wide per-extension rules menu in the
 * Nodo settings surface. Pins normalization, the real round-trip and the
 * honesty of the feedback: nothing is shown as saved before the 2xx (INV-12),
 * and a failed write restores the last durable set.
 */
import { describe, it, expect } from 'vitest';
import {
    EXTENSION_RULES_ENDPOINT,
    normalizeExt,
    normalizeAppRule,
    parseRulesResponse,
    buildRulesBody,
    extensionRulesControlHtml,
    createExtensionRulesController,
} from './extension-rules-settings.js';

function response(rules: Record<string, string>, ok = true) {
    return { ok, status: ok ? 200 : 400, json: async () => ({ rules }) };
}

function mount(rules: Record<string, string> = {}) {
    document.body.innerHTML = `<section id="settings-general">${extensionRulesControlHtml(rules)}</section>`;
    return document.getElementById('app-extension-rules-block') as HTMLElement;
}

describe('normalización de reglas por extensión', () => {
    it('sólo extensiones canónicas y reglas conocidas', () => {
        expect(normalizeExt('.PRPROJ')).toBe('.prproj');
        expect(normalizeExt('prproj')).toBeNull();
        expect(normalizeExt('.toolongeextension')).toBeNull();
        expect(normalizeAppRule('persistent')).toBe('persistent');
        expect(normalizeAppRule('project')).toBe('project');
        expect(normalizeAppRule('include')).toBe('include');
        expect(normalizeAppRule('exclude')).toBe('exclude');
        expect(normalizeAppRule('bogus')).toBeNull();
    });

    it('parsea rules y descarta valores no válidos', () => {
        expect(parseRulesResponse({ rules: { '.prproj': 'persistent', '.mov': 'project', '.tmp': 'bogus' } }))
            .toEqual({ '.prproj': 'persistent', '.mov': 'project' });
        expect(parseRulesResponse(null)).toEqual({});
    });

    it('el POST lleva sólo pares canónicos', () => {
        expect(buildRulesBody({ '.MOV': 'project' })).toEqual({ rules: { '.mov': 'project' } });
    });
});

describe('menú de reglas por extensión en la configuración', () => {
    it('existe en la sección General con las cuatro reglas en español', () => {
        const root = mount();
        const select = root.querySelector('#app-rule-value') as HTMLSelectElement;
        expect(select).not.toBeNull();
        expect(Array.from(select.options).map(o => [o.value, o.textContent])).toEqual([
            ['persistent', 'Persistente'],
            ['project', 'Proyecto'],
            ['include', 'Incluir'],
            ['exclude', 'Excluir'],
        ]);
        expect(root.querySelector('#app-rule-add')).not.toBeNull();
        expect(root.textContent).toContain('Reglas por extensión (aplicación)');
    });

    it('carga las reglas del backend y las pinta', async () => {
        const root = mount();
        const calls: string[] = [];
        const controller = createExtensionRulesController({
            root,
            api: async (path: string) => {
                calls.push(path);
                return response({ '.prproj': 'persistent' });
            },
        });
        expect(await controller.load()).toEqual({ '.prproj': 'persistent' });
        expect(calls).toEqual([EXTENSION_RULES_ENDPOINT]);
        expect(root.querySelector('#app-rules-list')?.textContent).toContain('.prproj');
        expect(root.querySelector('#app-rules-list')?.textContent).toContain('Persistente');
    });

    it('añadir hace POST y no afirma guardado antes del 2xx (INV-12)', async () => {
        const root = mount();
        let ack!: (v: unknown) => void;
        const posted: string[] = [];
        const saved: string[] = [];
        const controller = createExtensionRulesController({
            root,
            api: async (_path: string, options?: any) => {
                posted.push(options.body);
                return await new Promise(resolve => { ack = resolve; });
            },
            onSaved: () => saved.push('ok'),
        });
        const pending = controller.add('.prproj', 'persistent');
        expect(posted).toEqual(['{"rules":{".prproj":"persistent"}}']);
        expect(saved).toEqual([]);
        expect(controller.confirmed).toEqual({});

        ack(response({ '.prproj': 'persistent' }));
        expect(await pending).toEqual({ '.prproj': 'persistent' });
        expect(saved).toEqual(['ok']);
        expect(root.querySelector('#app-rules-list')?.textContent).toContain('.prproj');
    });

    it('un fallo revierte a las reglas durables y no muestra éxito', async () => {
        const root = mount({ '.mov': 'project' });
        const errors: string[] = [];
        const saved: string[] = [];
        const controller = createExtensionRulesController({
            root,
            api: async () => response({}, false),
            initial: { '.mov': 'project' },
            onSaved: () => saved.push('ok'),
            onError: (phase) => errors.push(phase),
        });
        expect(await controller.load()).toEqual({ '.mov': 'project' });
        expect(await controller.add('.prproj', 'persistent')).toBeNull();
        expect(saved).toEqual([]);
        expect(errors).toEqual(['save']);
        expect(controller.confirmed).toEqual({ '.mov': 'project' });
        expect(root.querySelector('#app-rules-list')?.textContent).toContain('.mov');
        expect(root.querySelector('#app-rules-list')?.textContent).not.toContain('.prproj');
    });

    it('quitar regla usa el mismo endpoint y persiste tras el ack', async () => {
        const root = mount({ '.mov': 'project' });
        const posted: string[] = [];
        const controller = createExtensionRulesController({
            root,
            api: async (_path: string, options?: any) => {
                posted.push(options.body);
                return response({});
            },
        });
        await controller.load();
        expect(await controller.remove('.mov')).toEqual({});
        expect(posted).toEqual(['{"rules":{}}']);
        expect(root.querySelector('#app-rules-list')?.textContent).toContain('Sin reglas globales');
    });
});
