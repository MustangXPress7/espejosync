import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const read = (path: string) => readFileSync(resolve(root, path), 'utf8');

describe('23.19-fix: una sola ventana «Reglas» con estilo de la app', () => {
    it('las reglas por extensión viven dentro del modal de persistentes, renombrado a Reglas', () => {
        const html = read('web/index.html');
        const modalStart = html.indexOf('<div class="modal" id="persistent-modal">');
        const modalEnd = html.indexOf('</div>\n\n    <!-- 22.11-05', modalStart);
        const modal = html.slice(modalStart, modalEnd > modalStart ? modalEnd : modalStart + 2500);
        expect(modal).toMatch(/id="persistent-title"[^>]*>\s*(Reglas|<span[^>]*data-i18n)/);
        expect(modal).toContain('id="rules-extension-content"');
        expect(modal).toContain('id="persistent-list"');
    });

    it('el custodio muestra las reglas efectivas como dato de troubleshooting', () => {
        const dashboard = read('web/static/views/dashboard.html');
        expect(dashboard).toContain('id="server-rules-diagnostics"');
        expect(dashboard).toContain('id="server-rules-list"');
        // D-24.11-01: loadServerDashboard moved to server-dashboard.js; the
        // same assertion now reads that module.
        const dashboardMod = read('web/static/features/server/server-dashboard.js');
        expect(dashboardMod).toContain("'/api/projects/exclusions?project_id=' + projectID + '&view=rules'");
    });

    it('el botón del toolbar se llama Reglas y no hay chips sin estilo', () => {
        // D-24.10-01: the project-tab template + rules loader moved to
        // features/ui/app-tabs.js; the same assertions now read that module.
        const tabs = read('web/static/features/ui/app-tabs.js');
        // 24.14-03: the inline onclick became data-action + data-show-mark
        // (projects-actions routes it to the same showPersistentPanel body).
        expect(tabs).toContain('id="pd-btn-persistent-${tabId}" data-action="projects-persistent" data-show-mark="1"');
        expect(tabs).toContain("t('projects.rules')");
        expect(tabs).not.toContain('id="pd-extension-rules-${tabId}"');
        expect(tabs).toContain("document.getElementById('rules-extension-content')");

        const css = read('web/static/style.css');
        expect(css).toContain('.ext-rule-chip.selected');
        expect(css).toContain('.rules-section + .rules-section');
        expect(css).toContain('.u-min-w-120');
    });
});
