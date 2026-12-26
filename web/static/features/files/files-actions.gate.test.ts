import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const files = readFileSync(resolve(here, './files.js'), 'utf8');
const appTabs = readFileSync(resolve(here, '../ui/app-tabs.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');

describe('25.6 files type column and preview actions (P-12)', () => {
  it('replaces Acciones header with Tipo (app)', () => {
    expect(appTabs).toContain("files.type_app");
    expect(appTabs).not.toContain("common.actions");
  });

  it('keeps row click/preview entry point and removes trailing actions column', () => {
    expect(files).toContain('data-action="files-open"');
    expect(files).not.toContain('data-action="files-download"');
    expect(files).not.toContain('data-action="files-delete"');
  });

  it('exposes Download/Delete from preview modal action wiring', () => {
    expect(files).toContain('filesDownload(');
    expect(files).toContain('filesDelete(');
    // preview modal action wiring should include delete as well
    expect(files).toMatch(/filesDelete\(path,\s*safeName\)/);
    expect(files).toMatch(/filesDownload\(path,\s*safeName\)/);
  });

  it('defines files.type_app i18n key (ES + EN)', () => {
    const first = i18n.indexOf("'files.type_app'");
    const last = i18n.lastIndexOf("'files.type_app'");
    expect(first).toBeGreaterThan(-1);
    expect(last).toBeGreaterThan(first);
  });
});
