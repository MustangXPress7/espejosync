import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const read = (rel: string) => readFileSync(resolve(root, rel), 'utf8');

describe('24.19-04 extension scan UI', () => {
  it('lista renderiza extensiones detectadas con contadores y selector', async () => {
    const src = read('web/static/features/projects/detail.js');
    expect(src).toContain('loadExtensionScan');
    expect(src).toContain('view=scan');
    expect(src).toContain('ext-rule-count');
    expect(src).toContain('data-rule-action="apply-all"');
    expect(src).toContain('id="ext-rule-bulk-value"');

    // lógica pura: el escaneo incorpora extensiones y contadores
    const dist = await import('../../dist/features/projects/detail.js');
    const chips = dist.buildExtensionRuleChips([], [], [
      { ext: '.mp4', count: 3 },
      { ext: '.prproj', count: 1 },
      { ext: '', count: 2 },
    ]);
    const byExt = Object.fromEntries(chips.map((c: any) => [c.ext, c]));
    expect(byExt['.mp4'].count).toBe(3);
    expect(byExt['.prproj'].count).toBe(1);
    expect(byExt[''].count).toBe(2);
    // selector: cada extensión expone las 3 opciones
    expect(byExt['.mp4'].chips.map((c: any) => c.value)).toEqual(['persistent', 'project', 'exclude']);
  });

  it('TestApplyAdobeTemplate: plantilla Adobe aplica exclusiones correctas', async () => {
    const dist = await import('../../dist/features/projects/detail.js');
    const tpl = dist.getExtensionTemplate('adobe');
    expect(tpl['.pek']).toBe('exclude');
    expect(tpl['.cfa']).toBe('exclude');
    expect(tpl['.ims']).toBe('exclude');
    expect(Object.keys(tpl).length).toBeGreaterThanOrEqual(2);
    // la UI expone el botón de plantilla Adobe
    const src = read('web/static/features/projects/detail.js');
    expect(src).toContain('data-template="adobe"');
    expect(src).toContain('extension_template_adobe');
  });
});
