import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const dashboard = readFileSync(resolve(here, './projects-dashboard.js'), 'utf8');
const actions = readFileSync(resolve(here, './projects-actions.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');
const indexHtml = readFileSync(resolve(here, '../../../index.html'), 'utf8');

describe('25.6 projects status detail (P-04/P-05/P-06)', () => {
  it('uses an explicit sync-detail control wired to action handler (D-25.6-07)', () => {
    expect(dashboard).toContain('data-action="projects-sync-detail"');
    expect(actions).toContain("'projects-sync-detail'");
    expect(actions).toContain('openProjectSyncDetail');
    expect(dashboard).toContain('openProjectSyncDetail');
    expect(dashboard).toContain('openModal');
  });

  it('keeps sync-state resolver (no new sync state names) and exposes detail labels', () => {
    expect(dashboard).toContain('resolveProjectSyncState');
    expect(dashboard).toContain('projects.sync.checking');
    expect(i18n).toContain("'projects.status_detail_title'");
    expect(i18n).toContain("'projects.status_last_sync'");
    expect(i18n).toContain("'projects.status_pending'");
    expect(i18n).toContain("'projects.status_connection_custodian'");
    expect(i18n).toContain("'projects.status_not_available'");
  });
});
