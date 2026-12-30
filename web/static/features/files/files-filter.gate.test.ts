import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const files = readFileSync(resolve(here, './files.js'), 'utf8');
const filesActions = readFileSync(resolve(here, './files-actions.js'), 'utf8');
const core = readFileSync(resolve(here, './files-core.js'), 'utf8');
const appTabs = readFileSync(resolve(here, '../ui/app-tabs.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');
const style = readFileSync(resolve(here, '../../style.css'), 'utf8');

const countOccurrences = (src: string, needle: string) => src.split(needle).length - 1;

describe('25.8-3 file explorer name filter (view only)', () => {
  it('renders a filter input in the explorer toolbar', () => {
    expect(appTabs).toContain('data-files-filter="1"');
    expect(appTabs).toContain('id="pd-files-filter-${tabId}"');
    expect(appTabs).toContain("t('files.filter_placeholder')");
  });

  it('filters rows and grid cards by name without touching selection/state', () => {
    expect(files).toContain('export function filesApplyFilter(tabId, value)');
    expect(files).toContain('export function filesResetFilter(tabId)');
    expect(files).toContain('export function filesApplyVisibility(tabId)');
    expect(files).toContain("querySelectorAll('[data-file-path]')");
    expect(files).toContain('filesEntryVisible({ name, path, filterQuery, bulkQuery, selected })');
    expect(core).toMatch(/lowerName\.includes\(fq\)/);
    // single visibility writer combines filter + bulk search (MJ-01)
    expect(files).toContain('row.style.display = visible ?');
    // filter is reset when navigating to another folder
    expect(files).toMatch(/filesResetFilter\(activeTabId\)/);
  });

  it('keeps select-all scoped to visible entries and keeps filters composed', () => {
    expect(files).toContain("if (row && row.style.display === 'none') return;");
    expect(files).toContain('filesApplyVisibility(tabId)');
    expect(files).toContain('filesEntryVisible');
    expect(appTabs).toContain('pd-check-all-grid-wrap-${tabId}');
    expect(appTabs).toContain('id="pd-check-all-grid-${tabId}"');
    expect(filesActions).toContain('filesToggleSelectAll(el.dataset.tabId || activeTabId, el)');
  });

  it('wires the live input listener in files-actions', () => {
    expect(filesActions).toContain("addEventListener('input'");
    expect(filesActions).toContain("matches('[data-files-filter]')");
    expect(filesActions).toContain('filesApplyFilter(tabId, target.value');
  });

  it('defines filter i18n keys in both Spanish and English', () => {
    for (const key of ['files.filter_placeholder', 'files.filter_aria']) {
      expect(countOccurrences(i18n, `'${key}'`), `${key} must exist in ES and EN`).toBeGreaterThanOrEqual(2);
    }
  });

  it('styles the filter input with existing tokens', () => {
    expect(style).toContain('.files-filter-input');
    expect(style).toContain('.files-filter-input:focus');
  });
});
