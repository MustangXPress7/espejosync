import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(resolve(here, 'views/conexion.html'), 'utf8');
const indexHtml = readFileSync(resolve(here, '../index.html'), 'utf8');
const css = readFileSync(resolve(here, 'style.css'), 'utf8');

// D-33 (owner decision 2026-11-26, fifth revision). The eight known sections
// stay; Almacenamiento/Ruta and Acerca de swap columns. Acerca de is now a
// direct member of column 4, adjacent to Seguridad. No control is added.
const SECTION_IDS = [
  'settings-general',
  'settings-conexion',
  'settings-rol',
  'settings-red',
  'settings-alertas',
  'settings-almacenamiento',
  'settings-seguridad',
  'settings-acerca',
];

const DIRECT_MEMBERS: string[][] = [
  ['settings-general', 'settings-almacenamiento', 'settings-alertas'],
  ['settings-red'],
  ['settings-conexion', 'settings-rol'],
  ['settings-seguridad', 'settings-acerca'],
];

const EXPECTED_COLUMN = new Map<string, number>([
  ['settings-general', 1],
  ['settings-almacenamiento', 1],
  ['settings-alertas', 1],
  ['settings-red', 2],
  ['settings-conexion', 3],
  ['settings-rol', 3],
  ['settings-seguridad', 4],
  ['settings-acerca', 4],
]);

// Pre-existing control ids that share the `settings-` prefix but are neither
// a section nor a section title. Any other id in that family is new surface.
const KNOWN_CONTROL_IDS = ['settings-alerts-filter'];

// Only rule bodies of the connection grid are inspected. An `order` token in
// an unrelated stylesheet block must never invalidate this gate.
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

// Every rule whose selector mentions the settings panel, whether through its
// id or through its data-tab-content attribute. Media-query rules count too.
function conexionScopedRules(source: string): string {
  return [...source.matchAll(/([^{}]*(?:#panel-conexion|data-tab-content="conexion")[^{}]*)\{([^}]*)\}/g)]
    .map((m) => m[2])
    .join('\n');
}

function mediaBlock(source: string, width: number): string {
  const marker = `@media (max-width: ${width}px)`;
  const markerAt = source.indexOf(marker);
  if (markerAt < 0) return '';
  const open = source.indexOf('{', markerAt);
  let depth = 0;
  for (let i = open; i < source.length; i += 1) {
    if (source[i] === '{') depth += 1;
    if (source[i] === '}') {
      depth -= 1;
      if (depth === 0) return source.slice(open + 1, i);
    }
  }
  return '';
}

// Index of the closing tag that matches an opening tag of the given name,
// counting nested tags so a sibling placed after a section cannot look like a
// child and a nested <div> cannot close a column wrapper early.
function matchingClose(source: string, start: number, tag: 'section' | 'div'): number {
  const opening = `<${tag}\\b`;
  const closing = `</${tag}>`;
  const re = new RegExp(`${opening}|${closing}`, 'g');
  re.lastIndex = start;
  let depth = 0;
  let match: RegExpExecArray | null;
  while ((match = re.exec(source)) !== null) {
    if (match[0] === closing) {
      depth -= 1;
      if (depth === 0) return match.index;
    } else {
      depth += 1;
    }
  }
  return -1;
}

function sectionStart(id: string): number {
  return html.indexOf(`<section class="settings-section" id="${id}"`);
}

function columnSlices(): Array<{ start: number; end: number }> {
  const slices: Array<{ start: number; end: number }> = [];
  const re = /<div class="settings-column">/g;
  let match: RegExpExecArray | null;
  while ((match = re.exec(html)) !== null) {
    const end = matchingClose(html, match.index, 'div');
    slices.push({ start: match.index, end });
  }
  return slices;
}

describe('settings mosaic gate (D-33, owner decision 2026-11-26, fifth revision)', () => {
  const grid = ruleBodies(css, '.tab-content.active[data-tab-content="conexion"]');
  const column = ruleBodies(css, '.tab-content.active[data-tab-content="conexion"] > .settings-column');
  const sections = ruleBodies(css, '.tab-content.active[data-tab-content="conexion"] > .settings-column > .settings-section');
  const innerBlock = ruleBodies(css, '.tab-content.active[data-tab-content="conexion"] > .settings-column > .settings-section > .net-status-block:last-child');
  const scoped = conexionScopedRules(css);
  const gridScope = grid.map(flat).join('\n');
  const columnScope = column.map(flat).join('\n');
  const sectionScope = sections.map(flat).join('\n');
  const innerScope = innerBlock.map(flat).join('\n');
  const slices = columnSlices();

  it('conserva las ocho secciones conocidas sin anadir superficie', () => {
    const allIds = [...html.matchAll(/\bid="(settings-[^"]+)"/g)].map((m) => m[1]);
    const found = allIds.filter((id) => SECTION_IDS.includes(id));
    expect(new Set(found).size, 'se duplico una seccion').toBe(SECTION_IDS.length);
    expect([...found].sort(), 'falta una seccion o aparece una nueva').toEqual(
      [...SECTION_IDS].sort(),
    );
    const extras = allIds.filter(
      (id) =>
        !SECTION_IDS.includes(id) &&
        !SECTION_IDS.some((section) => id === `${section}-title`) &&
        !KNOWN_CONTROL_IDS.includes(id),
    );
    expect(extras, 'aparecio un id de ajustes fuera de las ocho secciones conocidas').toEqual([]);
    expect(
      [...html.matchAll(/<section class="settings-section"/g)].length,
      'el mosaico dejo de tener ocho secciones',
    ).toBe(8);

    // Control counts are frozen: no control may be removed or added to make
    // the mosaic fit. Only presentational column wrappers are allowed.
    // 24-02 (Q24-03): the owner-authorized autostart checkbox is merged into
    // the existing #settings-red section — one input and one data-action, no
    // new section, tab, modal or column. The 20th data-action is the also
    // owner-authorized autosync interval range input (commit 6a8dce5), so the
    // frozen input count is 6, not 5. No other count changes; no control removed.
    // 24.17-01 (phase i18n): owner-authorized language <select> adds +1 data-action
    // and +1 select (act_language_change) inside existing #settings-general; no
    // new section/tab/modal/column.
    // 25.5-02 (D-25.5-09..11): deleted #identity-card from conexion.html:
    // -4 buttons (act_14, act_133, act_23, act_24), -4 data-actions, -1 input
    // (#identity-token moved to account dialog in index.html).
    // 25.5-03 (D-25.5-16): moved #ui-language-select/act_language_change out of
    // conexion.html into index.html account dialog: -1 select, -1 data-action.
    // 25.5-04 (D-25.5-06, final arithmetic owned here): moved data-folder controls
    // from dashboard into #settings-almacenamiento: +2 buttons (act_18, act_19),
    // +2 data-actions, +1 input (#data-folder-path). <details>/<summary> add no
    // controls. Final: 14 buttons, 18 data-actions, 6 inputs, 1 select, 2 textareas.
    // 25.5-07 (gap closure): autosync interval control swapped from linear range
    // input to preset <select> (same data-action slot, no new surface/section):
    // -1 input, +1 select. Final: 14 buttons, 18 data-actions, 5 inputs, 2 selects, 2 textareas.
    // 25.5-08 (gap closure): "Buscar actualizaciones" check-only action in
    // existing #settings-general (no new section/modal): +1 button, +1 data-action.
    // Final: 15 buttons, 19 data-actions, 5 inputs, 2 selects, 2 textareas.
    expect([...html.matchAll(/<button\b/g)].length, 'aparecio un boton nuevo').toBe(15);
    expect([...html.matchAll(/data-action=/g)].length, 'aparecio una accion nueva').toBe(19);
    expect([...html.matchAll(/<input\b/g)].length, 'aparecio un input nuevo').toBe(5);
    expect([...html.matchAll(/<select\b/g)].length, 'aparecio un select nuevo').toBe(2);
    expect([...html.matchAll(/<textarea\b/g)].length, 'aparecio un textarea nuevo').toBe(2);

    expect(html, 'aparecio un dialogo nuevo').not.toMatch(/<dialog\b/i);
    expect(html, 'aparecio un rol de dialogo nuevo').not.toMatch(/role="dialog"/i);
    expect(
      [...html.matchAll(/class="settings-column"/g)].length,
      'el mosaico dejo de tener cuatro columnas',
    ).toBe(4);
  });

  it('cada seccion pertenece a la columna que decidio el owner', () => {
    expect(slices.length, 'faltan contenedores .settings-column').toBe(4);
    const spans = new Map(SECTION_IDS.map((id) => {
      const start = sectionStart(id);
      return [id, { start, end: matchingClose(html, start, 'section') }];
    }));

    for (const id of SECTION_IDS) {
      const span = spans.get(id)!;
      expect(span.start, `falta #${id}`).toBeGreaterThanOrEqual(0);
      expect(span.end, `falta el cierre de #${id}`).toBeGreaterThan(span.start);
      const index = slices.findIndex((s) => span.start >= s.start && span.start < s.end);
      expect(index + 1, `#${id} no esta en su columna`).toBe(EXPECTED_COLUMN.get(id));
    }

    // "Direct" means its opening tag is not inside another settings section.
    // All eight sections are now direct members; none is nested any longer.
    for (const [columnIndex, expected] of DIRECT_MEMBERS.entries()) {
      const slice = slices[columnIndex];
      expect(slice.end, 'un contenedor de columna no cierra').toBeGreaterThan(slice.start);
      const direct = SECTION_IDS.filter((id) => {
        const span = spans.get(id)!;
        if (span.start < slice.start || span.start >= slice.end) return false;
        return !SECTION_IDS.some((other) => {
          if (other === id) return false;
          const outer = spans.get(other)!;
          return span.start > outer.start && span.start < outer.end;
        });
      });
      expect(direct.sort(), `la columna ${columnIndex + 1} tiene otra pertenencia`).toEqual(
        [...expected].sort(),
      );
    }
  });

  it('«Acerca de» y «Almacenamiento / Ruta» intercambian columna sin separadores vacios', () => {
    const almacenamientoStart = sectionStart('settings-almacenamiento');
    const acercaStart = sectionStart('settings-acerca');
    const generalClose = matchingClose(html, sectionStart('settings-general'), 'section');
    expect(almacenamientoStart, 'falta #settings-almacenamiento').toBeGreaterThan(generalClose);
    expect(acercaStart, 'falta #settings-acerca').toBeGreaterThan(generalClose);
    expect(acercaStart, 'Almacenamiento y Acerca no intercambiaron su sitio').toBeGreaterThan(almacenamientoStart);

    const slices = columnSlices();
    const inColumn = (start: number, index: number) =>
      start >= slices[index].start && start < slices[index].end;
    expect(inColumn(almacenamientoStart, 0), 'Almacenamiento no esta en la columna 1').toBe(true);
    expect(inColumn(acercaStart, 3), 'Acerca no esta en la columna 4').toBe(true);
    expect(html, 'aparecio un separador vacio en el mosaico').not.toMatch(
      /<(?:div|section|span|p)\b[^>]*(?:class|id)="[^"]*spacer[^"]*"/i,
    );
    expect(html, 'aparecio un separador <hr> en el mosaico').not.toMatch(/<hr\b/i);
  });

  it('deja respirar las secciones de cada columna con un token de espaciado existente', () => {
    expect(column.length, 'faltan las columnas .settings-column').toBeGreaterThan(0);
    expect(columnScope, 'las columnas no apilan en secuencia').toContain('flex-direction: column');
    expect(columnScope, 'las columnas no usan el token de respiracion').toContain('gap: var(--space-4)');
    expect(columnScope, 'las columnas recuperaron el gap compacto de la tercera revision').not.toContain('gap: 10px');
    expect(columnScope, 'las columnas pueden desbordar horizontalmente').toContain('min-width: 0');
    const token = /--space-4:\s*(\d+)px\s*;/.exec(css);
    expect(token, 'no existe el token --space-4 en :root').not.toBeNull();
    expect(Number(token![1]), 'la respiracion no supera los 10px anteriores').toBeGreaterThan(10);
  });

  it('rellena el hueco inferior estirando las cajas existentes, sin contenido nuevo', () => {
    expect(columnScope, 'las columnas cortas no se estiran a la altura de la rejilla').toContain('align-self: stretch');
    expect(sectionScope, 'las secciones no comparten la altura disponible').toContain('flex: 1 1 auto');
    expect(sectionScope, 'las secciones no apilan en columna').toContain('flex-direction: column');
    expect(innerScope, 'el ultimo bloque de cada seccion no rellena su caja').toContain('flex: 1 1 auto');
    // No empty decorative surface: stretched boxes are the pre-existing ones.
    expect(html, 'aparecio una caja nueva para rellenar').not.toMatch(/class="[^"]*(?:fill|filler|spacer|placeholder)[^"]*"/i);
    expect(scoped, 'se introdujo un anclaje automatico prohibido').not.toMatch(/margin-block:\s*auto/);
    expect(scoped, 'se introdujo order').not.toMatch(/\border\s*:/);
  });

  it('cuatro columnas en escritorio, dos y una por debajo de los breakpoints', () => {
    expect(grid.length, 'falta el grid .tab-content.active[data-tab-content="conexion"]').toBeGreaterThan(0);
    expect(gridScope, 'el grid volvio a repeat(auto-fit, ...)').not.toContain('repeat(auto-fit');
    expect(gridScope, 'el grid no usa cuatro columnas envolventes').toContain(
      'grid-template-columns: repeat(4, minmax(0, 1fr))',
    );
    expect(gridScope, 'el grid recupero width: max-content').not.toContain('width: max-content');
    expect(gridScope, 'el grid recupero grid-auto-flow: column').not.toContain('grid-auto-flow: column');
    expect(gridScope, 'el grid recupero grid-auto-columns').not.toContain('grid-auto-columns');
    expect(gridScope, 'el grid no ocupa todo el ancho visible').toContain('width: 100%');
    expect(gridScope, 'el grid perdio gap: 10px entre columnas').toContain('gap: 10px');
    expect(gridScope, 'el grid perdio align-items: start').toContain('align-items: start');
    expect(gridScope, 'reaparecio order').not.toMatch(/\border\s*:/);
    expect(gridScope, 'reaparecio margin-block: auto').not.toMatch(/margin-block:\s*auto/);

    const two = mediaBlock(css, 900);
    const one = mediaBlock(css, 560);
    expect(two, 'falta el breakpoint de dos columnas').not.toBe('');
    expect(one, 'falta el breakpoint de una columna').not.toBe('');
    expect(two, 'el breakpoint de 900px no reflowa a dos columnas').toContain(
      'grid-template-columns: repeat(2, minmax(0, 1fr))',
    );
    expect(one, 'el breakpoint de 560px no reflowa a una columna').toContain(
      'grid-template-columns: minmax(0, 1fr)',
    );
  });

  it('ningun contenedor de ajustes posee scroll horizontal propio', () => {
    expect(scoped, 'el panel recupero el scroll horizontal').not.toMatch(
      /overflow-x\s*:\s*(auto|scroll)/,
    );
    expect(scoped, 'el panel recupero el scroll vertical propio').not.toMatch(
      /overflow-y\s*:\s*(auto|scroll)/,
    );
    expect(scoped, 'el panel recupero width: max-content').not.toContain('width: max-content');
    expect(scoped, 'el panel recupero grid-auto-flow: column').not.toContain('grid-auto-flow: column');
  });

  it('#identity-token deleted from conexion and present in account window (D-25.5-09)', () => {
    // 25.5-02: token moved from conexion identity-card to the single account dialog.
    expect(html).not.toContain('id="identity-token"');
    const token = /<input\b[^>]*\bid="identity-token"[^>]*>/.exec(indexHtml)?.[0] ?? '';
    expect(token, 'falta #identity-token in account window').not.toBe('');
    expect(token, '#identity-token no empieza oculto').toContain('type="password"');
    expect(token).toContain('readonly');
    const eye = /<button\b[^>]*data-reveal-target="identity-token"[^>]*>/.exec(indexHtml)?.[0] ?? '';
    expect(eye, 'falta el control de ojo de #identity-token').not.toBe('');
    expect(eye).toContain('data-action="act_133"');
    expect(eye).toContain('aria-pressed="false"');
  });
});
