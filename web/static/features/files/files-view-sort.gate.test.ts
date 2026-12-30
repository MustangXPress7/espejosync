import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const files = readFileSync(resolve(here, './files.js'), 'utf8');
const filesActions = readFileSync(resolve(here, './files-actions.js'), 'utf8');
const appTabs = readFileSync(resolve(here, '../ui/app-tabs.js'), 'utf8');
const renderHelpers = readFileSync(resolve(here, '../../ui/render-helpers.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');
const style = readFileSync(resolve(here, '../../style.css'), 'utf8');

const countOccurrences = (src: string, needle: string) => src.split(needle).length - 1;

describe('25.8-1 file explorer views, sorting and navigation foundation', () => {
  it('renders view-mode toggle and sort selector in the explorer toolbar', () => {
    expect(appTabs).toContain('data-action="files-view-mode"');
    expect(appTabs).toContain('data-view-mode="grid"');
    expect(appTabs).toContain('data-view-mode="list"');
    expect(appTabs).toContain('data-action="files-sort-change"');
    expect(appTabs).toContain('value="name-asc"');
    expect(appTabs).toContain('value="date-desc"');
    // the toolbar controls live inside the tab-scoped explorer toolbar
    expect(appTabs).toMatch(/pd-explorer-toolbar-[\s\S]*?files-view-mode/);
  });

  it('persists view mode and sort preferences and exposes sort helpers', () => {
    expect(files).toContain("espejosync.files.viewMode");
    expect(files).toContain("espejosync.files.sort");
    expect(files).toContain('export function getFilesViewMode()');
    expect(files).toContain('export function getFilesSort()');
    expect(files).toContain('export function filesSetViewMode(mode)');
    expect(files).toContain('export function filesSetSort(value)');
    expect(files).toContain('export function sortFileEntries(');
    // directories keep priority on every sort field
    expect(files).toMatch(/sortFileEntries[\s\S]*?a\.is_dir !== b\.is_dir/);
    // no window.* leakage (gate from files.test.ts)
    expect(files).not.toContain('window.');
  });

  it('renders list rows and grid cards from the same sorted data', () => {
    expect(files).toContain('export function filesRenderEntries(');
    expect(files).toContain('function filesListRowHtml(');
    expect(files).toContain('function filesGridCardHtml(');
    expect(files).toContain('class="file-grid-card');
    expect(files).toContain('class="file-grid"');
    expect(files).toContain("classList.toggle('files-grid-mode'");
    expect(files).toContain('sortFileEntries(files)');
  });

  it('wires view-mode and sort actions through the delegated action map', () => {
    expect(filesActions).toContain("['files-view-mode'");
    expect(filesActions).toContain("['files-sort-change'");
    expect(filesActions).toContain('filesSetViewMode(el.dataset.viewMode');
    expect(filesActions).toContain('filesSetSort(el.value');
    // sort change only dispatches on change events, not on the select click
    expect(filesActions).toMatch(/files-sort-change[\s\S]*?ev\.type !== 'change'/);
  });

  it('makes list rendering grid-compatible (selection/search target data-file-path)', () => {
    expect(files).toContain("checkbox.closest('[data-file-path]')");
    expect(files).toContain("tbody.querySelectorAll('[data-file-path]')");
    expect(filesActions).toContain("closest('tr[data-file-dir]')");
    expect(filesActions).toContain("closest('.file-grid-card[data-file-dir]')");
  });

  it('provides loading, empty and error states for both views', () => {
    expect(renderHelpers).toContain('export function renderSkeletonGrid(');
    expect(files).toContain('renderSkeletonGrid(6)');
    expect(files).toContain('renderSkeletonTable(5, 6)');
    expect(files).toContain("hint: t('files.empty_folder_hint')");
    expect(files).toContain("dataAction: 'files-retry'");
    expect(files).toContain("dataAction: 'files-mkdir'");
    expect(files).toContain("t('files.new_folder')");
    expect(filesActions).toContain("['files-mkdir', () => filesMkdir()]");
  });

  it('improves breadcrumbs with truncation, tooltip and aria-current', () => {
    expect(files).toContain("aria-current=\"page\"");
    expect(files).toContain('title="${escapeHtml(p)}"');
    expect(files).toContain('breadcrumb-part');
    expect(files).toContain("part.length > 24");
  });

  it('defines i18n keys in both Spanish and English', () => {
    for (const key of [
      'files.empty_folder_hint',
      'files.view_mode_grid',
      'files.view_mode_list',
      'files.sort_by',
      'files.sort_name_asc',
      'files.sort_name_desc',
      'files.sort_size_asc',
      'files.sort_size_desc',
      'files.sort_date_asc',
      'files.sort_date_desc',
    ]) {
      expect(countOccurrences(i18n, `'${key}'`), `${key} must exist in ES and EN`).toBeGreaterThanOrEqual(2);
    }
  });

  it('ships grid layout styles with responsive columns and active toggle state', () => {
    expect(style).toContain('table.files-grid-mode thead');
    expect(style).toContain('.file-grid');
    expect(style).toContain('grid-template-columns: repeat(auto-fill, minmax(150px, 1fr))');
    expect(style).toContain('.file-grid-card');
    expect(style).toContain('.file-view-toggle.active');
    expect(style).toContain('.skeleton-thumb');
    // 25.8 review fixes: no undefined token, skeleton wrapped as a grid,
    // initial aria-pressed and a grid-mode select-all control.
    expect(style).not.toContain('var(--text-primary)');
    expect(renderHelpers).toContain('return `<div class="file-grid">${html}</div>`;');
    expect(appTabs).toContain('aria-pressed="false"');
    expect(appTabs).toContain('files-grid-select-all');
  });
});
