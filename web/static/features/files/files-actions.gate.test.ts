import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const files = readFileSync(resolve(here, './files.js'), 'utf8');
const filesActions = readFileSync(resolve(here, './files-actions.js'), 'utf8');
const appTabs = readFileSync(resolve(here, '../ui/app-tabs.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');
const style = readFileSync(resolve(here, '../../style.css'), 'utf8');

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

  it('exposes a direct directory row action (P-12/WR-03) without Acciones column', () => {
    expect(files).toContain('data-action="files-dir-actions"');
    expect(files).toContain('data-action="files-nav"');
    expect(files).toContain('data-name=');
    expect(files).toContain("t('common.more_actions')");
    // inline SVG icon, no text glyph control label
    expect(files).toContain('<svg');
    expect(files).toContain('aria-hidden="true"');
    expect(files).not.toContain('>…<');
    expect(files).not.toContain('>?<');
  });

  it('wires filesDirActions modal with direct delete and content API', () => {
    expect(files).toContain('export function filesDirActions(path, name)');
    expect(files).toMatch(/export function filesDirActions[\s\S]*?openModal\(\{[\s\S]*?content:/);
    expect(files).not.toMatch(/export function filesDirActions[\s\S]*?openModal\(\{[\s\S]*?body:/);
    expect(files).toMatch(/export function filesDirActions[\s\S]*?t\('common\.delete'\)/);
    expect(files).toMatch(/export function filesDirActions[\s\S]*?filesDelete\(path,\s*safeName\)/);
  });

  it('registers files-dir-actions and ignores control dblclicks', () => {
    expect(filesActions).toContain('filesDirActions');
    expect(filesActions).toContain("'files-dir-actions'");
    expect(filesActions).toMatch(/files-dir-actions[\s\S]*?filesDirActions\(/);
    expect(filesActions).toContain('[data-action], button, input, a, label, summary, details');
  });

  it('defines a 44px touch target for file row action button', () => {
    expect(style).toContain('.file-row-action');
    expect(style).toContain('min-width: var(--touch-min)');
    expect(style).toContain('min-height: var(--touch-min)');
  });

  it('gives Tipo (app) preferred visual badge treatment using existing tokens', () => {
    expect(files).toContain('file-type-badge');
    expect(files).toContain('renderFileTypeBadge(');
    expect(files).toContain('getFileTypeCategory(');
    expect(style).toContain('.file-type-badge');
    expect(style).toContain('.file-type-badge--video');
    expect(style).toContain('.file-type-badge--pdf');
    // uses existing tokens, no new color token names
    expect(style).toContain('background: var(--accent-soft)');
    expect(style).toContain('background: var(--status-info-bg)');
  });

  it('does not render fake Sobreescrito without real evidence source (INV-12)', () => {
    // The list payload has no overwritten field (internal/server FileEntry); guard must be real.
    expect(files).toContain('f.overwritten === true || f.has_backup === true');
    expect(files).toContain('no honest mark can be rendered here');
    // Must not render an unconditional Sobreescrito badge.
    expect(files).not.toContain('Sobreescrito</span>');
  });
});
