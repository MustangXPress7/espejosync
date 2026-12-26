import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const dashboard = readFileSync(resolve(here, './projects-dashboard.js'), 'utf8');
const actions = readFileSync(resolve(here, './projects-actions.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');

function sliceBetween(source, startMarker, endMarker) {
  const start = source.indexOf(startMarker);
  const end = source.indexOf(endMarker, start + 1);
  if (start === -1 || end === -1) return '';
  return source.slice(start, end);
}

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

describe('25.6 dense project cards and role icons (P-04/P-05/P-06, D-25.6-08/09/11)', () => {
  it('uses crown/globe role icons with accessible labels (no textual Propio/Remoto badges in card templates)', () => {
    const ownerBlock = sliceBetween(dashboard, 'const ownProjectsHtml = projects.map(p => {', "const remoteProjectsHtml = remoteJoinedProjects.map(rp => {");
    const remoteBlock = sliceBetween(dashboard, 'const remoteProjectsHtml = remoteJoinedProjects.map(rp => {', 'projContainer.innerHTML = ownProjectsHtml + remoteProjectsHtml;');
    expect(ownerBlock).toContain("projects.role_own_badge");
    expect(ownerBlock).toContain('dash-role-icon');
    expect(ownerBlock).not.toContain('dash-role-badge');
    expect(remoteBlock).toContain("projects.role_remote_badge");
    expect(remoteBlock).toContain('dash-role-icon');
    expect(remoteBlock).not.toContain('dash-role-badge');
  });

  it('removes Sin actividad placeholders and keeps key data-actions reachable', () => {
    expect(dashboard).not.toContain('conn-progress-owner-${p.id}');
    expect(dashboard).not.toContain('conn-progress-remote-${rp.id}');
    expect(dashboard).toContain('common.more_actions');
    for (const action of [
      'projects-force-sync',
      'projects-open-folder',
      'projects-lock',
      'projects-open-changes',
      'projects-remote-push',
      'projects-remote-pull',
      'projects-remote-remove',
      'projects-send-server',
      'projects-revoke-server',
    ]) {
      expect(dashboard).toContain(`data-action="${action}"`);
    }
  });

  it('defines dense card CSS hooks', () => {
    expect(css).toContain('.dash-role-icon');
    expect(css).toContain('.dash-card-overflow');
    expect(css).toContain('.dash-card-meta-line');
  });
});

describe('25.6 sentenciador softening (P-11, D-25.6-10)', () => {
  it('uses tokenized radii for sentenciador/modal surfaces', () => {
    expect(css).toMatch(/\.changes-modal-content\s*\{[\s\S]*border-radius:\s*var\(--radius-lg\)/);
    expect(css).toMatch(/\.changes-panel\s*\{[\s\S]*border-radius:\s*var\(--radius-md\)/);
  });
});
