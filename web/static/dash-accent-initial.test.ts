// @vitest-environment jsdom
/**
 * REGRESIÓN WR-03/WR-04 — el acento lila de «Enviar a servidor» debe existir en
 * el PRIMER render (no solo tras un ciclo lock/unlock) y el switch de la pestaña
 * de proyecto debe poder pintarlo: sin background en línea que gane a la regla
 * CSS y con la clase canónica. El acento de aviso del candado sigue siendo
 * mutuamente exclusivo (EXTRA3, INV-13).
 */
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

// 24.14-03: the dashboard card templates + repaint hydrator moved to
// projects-dashboard.js; the slices below read the owning module.
const app = readFileSync(resolve(process.cwd(), 'web/static/features/projects/projects-dashboard.js'), 'utf8');
// D-24.10-01: the project-tab template moved to features/ui/app-tabs.js.
const tabs = readFileSync(resolve(process.cwd(), 'web/static/features/ui/app-tabs.js'), 'utf8');
// 24.11-03: updateProjectServerToggle body moved to server-share.js.
const share = readFileSync(resolve(process.cwd(), 'web/static/features/server/server-share.js'), 'utf8');
const css = readFileSync(resolve(process.cwd(), 'web/static/style.css'), 'utf8');

describe('EXTRA3 / WR-03 / WR-04 — acento del envío en el primer render', () => {
    it('la tarjeta propia desbloqueada emite dash-send-accent y la bloqueada no', () => {
        expect(app, 'la tarjeta desbloqueada no emite el acento lila')
            .toContain('dash-host-local dash-icon-btn dash-send-accent');

        const lockedTemplate = app.match(/<button class="btn btn-secondary btn-icon dash-host-toggle dash-icon-btn is-lock-blocked"[^`]*`/)?.[0] || '';
        expect(lockedTemplate, 'falta la plantilla bloqueada del envío').not.toBe('');
        expect(lockedTemplate, 'la plantilla bloqueada no debe llevar el acento lila')
            .not.toContain('dash-send-accent');
        expect(lockedTemplate, 'la plantilla bloqueada no debe heredar clases lila')
            .not.toMatch(/dash-host-(?:available|local)/);
    });

    it('loadDashboard hidrata el estado de bloqueo tras cada repintado', () => {
        const repaintAt = app.indexOf('projContainer.innerHTML = ownProjectsHtml + remoteProjectsHtml;');
        expect(repaintAt, 'falta el repintado del dashboard').toBeGreaterThan(-1);
        const after = app.slice(repaintAt, repaintAt + 700);
        expect(after, 'el repintado no hidrata el acento con el hidratador único')
            .toContain('dashboardProjectsCache.forEach');
        expect(after).toContain('syncLockedUi(');
        expect(after).toContain('isProjectLockedState(');
    });

    it('el switch de la pestaña usa la clase canónica y no pinta el fondo en línea', () => {
        const tabAt = tabs.indexOf('id="pd-btn-send-server-${tabId}"');
        expect(tabAt, 'falta el switch de envío de la pestaña').toBeGreaterThan(-1);
        const chunk = tabs.slice(tabAt - 120, tabAt + 600);
        expect(chunk, 'el switch no tiene dash-host-toggle dash-send-accent')
            .toContain('class="dash-host-toggle dash-send-accent"');
        expect(chunk, 'el switch sigue fijando background:#9e9e9e en línea')
            .not.toContain('background:#9e9e9e');

        const updAt = share.indexOf('async function updateProjectServerToggle(');
        const updEnd = share.indexOf('function sendToServerFromProjectTab', updAt);
        const upd = share.slice(updAt, updEnd);
        // E19-UI: el estado de alojamiento se calcula ANTES de la compuerta de
        // bloqueo; "En servidor" nunca toma el lila ni el amarillo del envío.
        const sentAt = upd.indexOf("api('/api/remote-projects')");
        // 24.11-03 seam: the lock helper crosses via the deps bag.
        const lockedAt = upd.indexOf('const lockedNow = deps.isProjectLockedState(pid3)');
        expect(sentAt, 'falta la consulta del estado de alojamiento').toBeGreaterThan(-1);
        expect(lockedAt, 'falta la compuerta de bloqueo').toBeGreaterThan(sentAt);
        expect(upd, 'el switch no sigue el estado de bloqueo del único hidratador')
            .toContain("btn.classList.toggle('dash-send-accent', !blockedSend && !sent)");
        expect(upd, '"En servidor" conserva su revocación aunque esté bloqueado')
            .toContain('if (sent) {');
        expect(upd, 'el estado disponible sigue fijando el gris en línea')
            .toContain("btn.style.background = '';");
    });

    it('las clases emitidas coinciden con el selector canónico del acento', () => {
        document.body.innerHTML = `
            <button class="btn btn-outline btn-sm dash-host-toggle dash-host-available dash-host-local dash-icon-btn dash-send-accent" data-send-server-project="7">☁</button>
            <button role="switch" class="dash-host-toggle dash-send-accent" id="pd-btn-send-server-project-7" data-send-server-project="7" style="width:44px;height:24px;"></button>
        `;
        const canonical = '.dash-host-toggle.dash-send-accent:not(.dash-host-server)';
        expect(css, 'la regla canónica del acento cambió').toContain(canonical);
        expect(document.querySelectorAll(canonical).length, 'ambos controles deben pintar el acento').toBe(2);

        // Estado bloqueado: el hidratador retira el acento del envío y el
        // candado toma el amarillo; nunca ambos a la vez.
        (document.getElementById('pd-btn-send-server-project-7') as HTMLElement).classList.remove('dash-send-accent');
        expect(document.querySelectorAll(canonical).length).toBe(1);
        expect(css).toContain('.dash-host-toggle.is-locked:not(.dash-host-server)');
    });
});
