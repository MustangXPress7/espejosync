// @vitest-environment jsdom
/**
 * REGRESI�"N WR-03/WR-04 �?" el acento lila de "Enviar a servidor" debe existir en
 * el primer render (no solo tras un ciclo lock/unlock) y el control custodio de la
 * pesta�a de proyecto debe poder pintarlo: sin background en l��nea que gane a la
 * regla CSS y con la clase can��nica. El acento de aviso del candado sigue siendo
 * mutuamente exclusivo (EXTRA3, INV-13).
 *
 * 25.6-17/20: el custodio ya no vive en la tarjeta dashboard (se movi� a la pesta�a,
 * fila secundaria) y el control de pesta�a es icon-only (no switch). El contrato se
 * actualiza a la estructura real.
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

describe('EXTRA3 / WR-03 / WR-04 — acento del envio en el primer render', () => {
    it('el control custodio disponible en pestaña emite dash-send-accent y el bloqueado no', () => {
        // 25.6-17: custodian moved to project tab secondary row (not dashboard card).
        expect(app).not.toContain('projects-send-server'); // dashboard has no custodian button
        const tabAt = tabs.indexOf('id="pd-btn-send-server-${tabId}"');
        expect(tabAt, 'falta el control custodio de la pestaña').toBeGreaterThan(-1);
        const chunk = tabs.slice(tabAt - 200, tabAt + 700);
        expect(chunk, 'el control custodio no emite el acento lila').toContain('dash-send-accent');
        expect(chunk, 'el control custodio no debe fijar background en línea').not.toContain('background:#9e9e9e');
        expect(chunk, 'el control custodio debe ser icon-only (data-custodian-icon)').toContain('data-custodian-icon="1"');
    });

    it('loadDashboard hidrata el estado de bloqueo tras cada repintado', () => {
        const repaintAt = app.indexOf('projContainer.innerHTML = ownProjectsHtml + remoteProjectsHtml;');
        expect(repaintAt, 'falta el repintado del dashboard').toBeGreaterThan(-1);
        const after = app.slice(repaintAt, repaintAt + 700);
        expect(after, 'el repintado no hidrata el acento con el hidratador unico')
            .toContain('dashboardProjectsCache.forEach');
        expect(after).toContain('syncLockedUi(');
        expect(after).toContain('isProjectLockedState(');
    });

    it('server-share mantiene estados custodio (available con acento, blocked sin acento) y sin background inline forzado', () => {
        const updAt = share.indexOf('async function updateProjectServerToggle(');
        const updEnd = share.indexOf('function sendToServerFromProjectTab', updAt);
        const upd = share.slice(updAt, updEnd);
        // Available icon-mode state carries accent; blocked state removes it.
        expect(upd, 'estado disponible debe incluir dash-send-accent').toContain("dash-send-accent dash-upload-custodian");
        expect(upd, 'estado bloqueado no debe heredar dash-send-accent').toContain("cls: 'btn btn-secondary btn-icon dash-icon-btn pd-row2-icon dash-host-toggle is-lock-blocked'");
        expect(upd, 'blocked path must not keep send-accent class').not.toMatch(/is-lock-blocked[^;\n]*dash-send-accent/);
        // No inline grey background forced on the custodian icon path
        expect(upd).toContain("btn.style.background = '';");
    });

    it('las clases emitidas coinciden con el selector canónico del acento', () => {
        document.body.innerHTML = `
            <button class="btn btn-outline btn-sm dash-host-toggle dash-host-available dash-host-local dash-icon-btn dash-send-accent" data-send-server-project="7">upload</button>
            <button class="dash-host-toggle dash-send-accent" id="pd-btn-send-server-project-7" data-send-server-project="7" style="width:44px;height:24px;"></button>
        `;
        const canonical = '.dash-host-toggle.dash-send-accent:not(.dash-host-server)';
        expect(css, 'la regla canónica del acento cambió').toContain(canonical);
        expect(document.querySelectorAll(canonical).length, 'ambos controles deben pintar el acento').toBe(2);

        // Estado bloqueado: el hidratador retira el acento del envio y el
        // candado toma el amarillo; nunca ambos a la vez.
        (document.getElementById('pd-btn-send-server-project-7') as HTMLElement).classList.remove('dash-send-accent');
        expect(document.querySelectorAll(canonical).length).toBe(1);
        expect(css).toContain('.dash-host-toggle.is-locked:not(.dash-host-server)');
    });
});
