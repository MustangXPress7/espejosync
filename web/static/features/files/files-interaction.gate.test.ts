import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const files = readFileSync(resolve(here, './files.js'), 'utf8');
const filesActions = readFileSync(resolve(here, './files-actions.js'), 'utf8');
const core = readFileSync(resolve(here, './files-core.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');
const style = readFileSync(resolve(here, '../../style.css'), 'utf8');

const countOccurrences = (src: string, needle: string) => src.split(needle).length - 1;

describe('25.8-2 file interaction: rename + local drag & drop reordering', () => {
  it('exposes rename via the existing move endpoint, never an absolute path', () => {
    expect(files).toContain('export async function filesRename(path, currentName)');
    expect(files).toContain('/api/files?action=move&project_id=${currentProject.id}');
    expect(files).toContain('body: JSON.stringify({ source: path, target })');
    expect(files).toContain('filesIsValidEntryName(trimmed)');
    expect(core).toContain("n.includes('/')");
    expect(files).toContain('filesHasSiblingCollision(');
    expect(files).toContain('files.rename_exists');
    expect(files).toContain('closeTopModal()');
    expect(files).toContain('state.selectedFiles.add(target)');
    expect(files).toMatch(/order\.map\(p => \(p === path \? target : p\)\)/);
    expect(files).toContain('export function filesParentPath(path)');
    // rename offered in folder actions and every preview modal
    expect(countOccurrences(files, "t('files.rename')")).toBeGreaterThanOrEqual(5);
  });

  it('persists a per-folder local custom order in localStorage', () => {
    expect(files).toContain('espejosync.files.order.');
    expect(files).toContain('export function getFilesCustomOrder(');
    expect(files).toContain('export function filesSaveCustomOrder(');
    expect(files).toContain('export function filesClearCustomOrder(');
    expect(files).toContain('export function applyCustomOrder(');
    expect(files).toContain('export function filesPersistDomOrder()');
    // custom order applied on render; explicit sort clears it
    expect(files).toMatch(/getFilesCustomOrder\(currentProject\.id, filesCurrentPath\)/);
    expect(files).toMatch(/filesSetSort[\s\S]*?filesClearCustomOrder/);
  });

  it('marks rows and grid cards draggable', () => {
    expect(files).toContain('draggable="true"');
    expect(files).toMatch(/<tr draggable="true"/);
    expect(files).toMatch(/file-grid-card[\s\S]*?draggable="true"/);
  });

  it('wires drag & drop listeners and saves the resulting DOM order', () => {
    expect(filesActions).toContain("addEventListener('dragstart'");
    expect(filesActions).toContain("addEventListener('dragover'");
    expect(filesActions).toContain("addEventListener('drop'");
    expect(filesActions).toContain('filesPersistDomOrder()');
    expect(filesActions).toContain("item.closest('tbody[id^=\"pd-file-list-\"]')");
  });

  it('keeps directories first after drag reorder and offers a keyboard alternative', () => {
    expect(filesActions).toContain('normalizeDirsFirst(list)');
    expect(filesActions).toContain("el.hasAttribute('data-file-dir')");
    expect(filesActions).toContain("ev.key !== 'ArrowUp'");
    expect(core).toContain('if (!!a.is_dir !== !!b.is_dir) return a.is_dir ? -1 : 1;');
  });

  it('defines rename i18n keys in both Spanish and English', () => {
    for (const key of [
      'files.rename',
      'files.rename_prompt',
      'files.rename_error',
      'files.rename_invalid',
      'files.rename_exists',
      'files.rename_success',
      'files.select_row',
    ]) {
      expect(countOccurrences(i18n, `'${key}'`), `${key} must exist in ES and EN`).toBeGreaterThanOrEqual(2);
    }
  });

  it('styles drag source and drop target states', () => {
    expect(style).toContain('[data-file-path].dragging');
    expect(style).toContain('[data-file-path].drag-over');
  });
});
