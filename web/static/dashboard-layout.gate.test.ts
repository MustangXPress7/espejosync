import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, 'style.css'), 'utf8');
const dashboardHtml = readFileSync(resolve(here, 'views/dashboard.html'), 'utf8');

// Only rule bodies belonging to the dashboard selectors are inspected. A
// token in an unrelated block must never invalidate this gate.
function ruleBodies(source: string, selector: string): string[] {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const re = new RegExp('(^|\\n)[ \\t]*' + escaped + '[ \\t]*\\{([^}]*)\\}', 'g');
  const bodies: string[] = [];
  let match: RegExpExecArray | null;
  while ((match = re.exec(source)) !== null) bodies.push(match[2]);
  return bodies;
}

function flat(body: string): string {
  return body.replace(/\s+/g, ' ').trim();
}

describe('dashboard layout gate (E16, owner-reopened 2026-11-26)', () => {
  const content = ruleBodies(css, '.content:has(#panel-dashboard.active)');
  const spacer = ruleBodies(css, '.content:has(#panel-dashboard.active)::before');
  const panel = ruleBodies(css, '#panel-dashboard');
  const columns = ruleBodies(css, '#panel-dashboard > .dash-columns');
  const management = ruleBodies(css, '#panel-dashboard > #dashboard-server-mgmt');
  const greeting = ruleBodies(css, '#panel-dashboard > #dash-greeting');
  const contentScope = content.map(flat).join('\n');
  const spacerScope = spacer.map(flat).join('\n');
  const panelScope = panel.map(flat).join('\n');
  const greetingScope = greeting.map(flat).join('\n');
  const scope = [contentScope, spacerScope, panelScope, ...columns, ...management, ...greeting]
    .map(flat)
    .join('\n');

  it('reserva una banda igual al 25% del area visible, no del viewport', () => {
    expect(content.length, 'falta la regla .content:has(#panel-dashboard.active)').toBeGreaterThan(0);
    expect(
      spacer.length,
      'falta la regla .content:has(#panel-dashboard.active)::before',
    ).toBeGreaterThan(0);
    expect(
      contentScope,
      'el area visible no descuenta topbar (48px) y padding vertical (16px+16px)',
    ).toContain('--dash-visible-area: calc(100vh - 80px)');
    expect(
      contentScope,
      'la banda superior no es el 25% del area visible',
    ).toContain('--dash-top-band: calc(var(--dash-visible-area) * 0.25)');
    expect(
      spacerScope,
      'el separador superior no usa la banda calculada',
    ).toContain('flex: 0 0 var(--dash-top-band)');
    expect(spacerScope, 'el separador dejo de ser un pseudo-elemento vacio').toContain("content: ''");
  });

  it('el panel es el unico contenedor de scroll (WR-01)', () => {
    expect(contentScope, '.content conserva su propio scroll y crea un segundo scrollbar').toContain(
      'overflow: hidden',
    );
    expect(contentScope, '.content sigue declarando overflow-y: auto').not.toContain(
      'overflow-y: auto',
    );
    expect(panelScope, '#panel-dashboard no declara overflow-y: auto').toContain('overflow-y: auto');
  });

  it('el area de contenido del panel se topa en el 75% visible y las columnas empiezan tras la banda', () => {
    expect(
      contentScope,
      'el tope del panel no es el 75% del area visible',
    ).toContain('--dash-panel-cap: calc(var(--dash-visible-area) * 0.75)');
    expect(
      panelScope,
      'el panel no reserva la banda como padding superior',
    ).toContain('padding-top: var(--dash-top-band)');
    expect(
      panelScope,
      'el panel no se retrae sobre el separador vacio',
    ).toContain('margin-top: calc(-1 * var(--dash-top-band))');
    expect(
      panelScope,
      'el tope del panel no incluye banda + area de contenido',
    ).toContain('max-height: calc(var(--dash-top-band) + var(--dash-panel-cap))');
    expect(panelScope, '#panel-dashboard conserva min-height: 75vh').not.toContain(
      'min-height: 75vh',
    );
    expect(panelScope, '#panel-dashboard conserva margin-top: auto').not.toContain(
      'margin-top: auto',
    );
  });

  it('centra visualmente el saludo existente dentro de la banda, sin tocar el DOM', () => {
    expect(greeting.length, 'perdio #panel-dashboard > #dash-greeting').toBeGreaterThan(0);
    expect(
      greetingScope,
      'el saludo no se centra visualmente en la banda con CSS',
    ).toContain('transform: translateY(calc(-50% - (var(--dash-top-band) / 2)))');
    expect(greetingScope, 'el saludo dejo de estar centrado horizontalmente').toContain(
      'text-align: center',
    );
    expect(
      greetingScope,
      'el margin-top por defecto de h1 desplaza el saludo dentro de la banda',
    ).toContain('margin-top: 0');
  });

  it('no reintroduce la reordenacion ni los anclajes superados', () => {
    expect(scope, 'reaparecio una declaracion order').not.toMatch(/\border\s*:/);
    expect(scope, 'reaparecio margin-block: auto').not.toMatch(/margin-block:\s*auto/);
    expect(scope, 'reaparecio justify-content: safe center').not.toMatch(
      /justify-content:\s*safe\s+center/,
    );
    expect(scope, 'reaparecio min-height: 75vh en el dashboard').not.toContain('min-height: 75vh');
    expect(scope, 'reaparecio margin-top: auto en el dashboard').not.toContain('margin-top: auto');
  });

  it('conserva las tres superficies sin envoltorios nuevos', () => {
    expect(columns.length, 'perdio #panel-dashboard > .dash-columns').toBeGreaterThan(0);
    expect(
      management.length,
      'perdio #panel-dashboard > #dashboard-server-mgmt',
    ).toBeGreaterThan(0);
    expect(greeting.length, 'perdio #panel-dashboard > #dash-greeting').toBeGreaterThan(0);
    expect(flat(columns[0]), 'las columnas dejaron de ser flex: 0 0 auto').toContain(
      'flex: 0 0 auto',
    );
    expect(
      flat(management[0]),
      'el bloque de servidor dejo de ser flex: 0 0 auto',
    ).toContain('flex: 0 0 auto');
    expect(flat(greeting[0]), 'el saludo dejo de ser flex: 0 0 auto').toContain('flex: 0 0 auto');
  });

  it('mantiene el orden natural del DOM en el fragmento del dashboard', () => {
    const g = dashboardHtml.indexOf('id="dash-greeting"');
    const c = dashboardHtml.indexOf('class="dash-columns"');
    const s = dashboardHtml.indexOf('id="dashboard-server-mode"');
    const m = dashboardHtml.indexOf('id="dashboard-server-mgmt"');
    expect(g, 'falta id="dash-greeting" en dashboard.html').toBeGreaterThanOrEqual(0);
    expect(c, 'falta class="dash-columns" en dashboard.html').toBeGreaterThanOrEqual(0);
    expect(s, 'falta id="dashboard-server-mode" en dashboard.html').toBeGreaterThanOrEqual(0);
    expect(m, 'falta id="dashboard-server-mgmt" en dashboard.html').toBeGreaterThanOrEqual(0);
    expect(g, 'el saludo debe preceder a las columnas').toBeLessThan(c);
    expect(c, 'las columnas deben preceder al modo servidor').toBeLessThan(s);
    expect(c, 'las columnas deben preceder a la gestion del servidor').toBeLessThan(m);
  });

  it('la banda y el tope miden 25%/75% del area visible a 1280x800 y 1024x768', () => {
    const chromePx = Number(
      /--dash-visible-area:\s*calc\(100vh\s*-\s*(\d+)px\)/.exec(contentScope)?.[1],
    );
    const bandFactor = Number(
      /--dash-top-band:\s*calc\(var\(--dash-visible-area\)\s*\*\s*([\d.]+)\)/.exec(
        contentScope,
      )?.[1],
    );
    const capFactor = Number(
      /--dash-panel-cap:\s*calc\(var\(--dash-visible-area\)\s*\*\s*([\d.]+)\)/.exec(
        contentScope,
      )?.[1],
    );
    expect(chromePx, 'no se pudo leer el pixel de chrome en CSS').toBe(80);
    expect(bandFactor, 'factor de banda inesperado').toBeCloseTo(0.25, 5);
    expect(capFactor, 'factor de tope inesperado').toBeCloseTo(0.75, 5);

    const cases = [
      { viewport: 800, band: 180, cap: 540 },
      { viewport: 768, band: 172, cap: 516 },
    ];
    for (const { viewport, band, cap } of cases) {
      const visible = viewport - chromePx;
      expect(visible * bandFactor, `banda a ${viewport}px`).toBeCloseTo(band, 5);
      expect(visible * capFactor, `tope a ${viewport}px`).toBeCloseTo(cap, 5);
      expect(chromePx + band + cap, `banda + area + chrome a ${viewport}px`).toBe(viewport);
      // El centro del saludo cae dentro de la banda: chrome + banda/2.
      const greetingCentre = chromePx + band / 2;
      expect(greetingCentre, `el saludo queda fuera de la banda a ${viewport}px`).toBeGreaterThan(
        chromePx,
      );
      expect(greetingCentre, `el saludo queda fuera de la banda a ${viewport}px`).toBeLessThan(
        chromePx + band,
      );
    }
  });
});
