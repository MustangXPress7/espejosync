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

describe('25.6-07 owner card single horizontal row (owner spec 2026-12-26)', () => {
  const ownerStart = 'const ownProjectsHtml = projects.map(p => {';
  const ownerEnd = 'const remoteProjectsHtml = remoteJoinedProjects.map(rp => {';
  const ownerBlock = sliceBetween(dashboard, ownerStart, ownerEnd);

  it('renders the 8 elements left-to-right in one row before the vertical-only second row', () => {
    const ownerRow = sliceBetween(
      ownerBlock,
      'return `<div class="dash-card project-card" data-role="owner"',
      '${secondRowHtml}',
    );
    const sequence = [
      'class="dash-card-name"',
      '${ownerRoleIcon}',
      '${ownerSyncChip}',
      '${serverToggleBtn}',
      'data-action="projects-force-sync"',
      'data-action="projects-open-folder"',
      'data-action="projects-lock"',
      'data-action="projects-open-changes"',
    ];
    const positions = sequence.map(marker => ownerRow.indexOf(marker));
    for (let i = 0; i < sequence.length; i += 1) {
      expect(positions[i], `missing owner row element: ${sequence[i]}`).toBeGreaterThan(-1);
      if (i > 0) {
        expect(positions[i], `owner row element out of order: ${sequence[i]}`).toBeGreaterThan(positions[i - 1]);
      }
    }
    expect(ownerBlock).toContain('dash-role-icon dash-role-circle');
    expect(ownerBlock).toContain('class="dash-card-head dash-owner-row"');
    expect(ownerBlock).not.toContain('class="dash-card-head-main"');
    expect(dashboard).not.toContain('>Acciones<');
  });

  it('shows the custodian upload control only with an active server and uses existing handlers', () => {
    expect(ownerBlock).toContain('const serverToggleBtn = hasServerContactsDash');
    expect(ownerBlock).toContain('!c.revoked_at');
    expect(ownerBlock).toContain('data-action="projects-send-server"');
    expect(ownerBlock).toContain('data-action="projects-revoke-server"');
    expect(ownerBlock).toContain("t('projects.upload_to_custodian')");
    expect(i18n).toContain("'projects.upload_to_custodian': 'Subir a custodio'");
    expect(i18n).toContain("'projects.upload_to_custodian': 'Upload to custodian'");
    expect(ownerBlock).toContain('data-action="projects-sync-detail"');
  });

  it('hides the meta line and overflow details on owner cards at >=769px and shows them as a second row at <=768px', () => {
    const ownerCss = sliceBetween(css, '/* 25.6-07: purple circle role symbol', '.dash-card-meta-line {');
    const min769 = sliceBetween(ownerCss, '@media (min-width: 769px) {', '@media (max-width: 768px) {');
    const max768At = ownerCss.indexOf('@media (max-width: 768px) {');
    expect(max768At).toBeGreaterThan(-1);
    const max768 = ownerCss.slice(max768At);
    expect(min769).toContain('.dash-card[data-role="owner"] .dash-card-meta-line');
    expect(min769).toContain('.dash-card[data-role="owner"] .dash-card-overflow');
    expect(min769).toMatch(/display:\s*none/);
    expect(max768).toContain('.dash-card[data-role="owner"] .dash-card-second-row');
    expect(max768).toContain('.dash-card[data-role="owner"] .dash-card-meta-line');
    expect(max768).toContain('.dash-card[data-role="owner"] .dash-card-overflow');
    expect(css).toMatch(/\.dash-role-icon\.dash-role-circle\s*\{[\s\S]*background:\s*var\(--accent\)/);
    expect(css).toMatch(/\.dash-card\[data-role="owner"\]\s*\.dash-card-head\.dash-owner-row\s*\{[\s\S]*flex-wrap:\s*nowrap/);
  });
});

describe('25.6 sentenciador softening (P-11, D-25.6-10)', () => {
  it('uses tokenized radii for sentenciador/modal surfaces', () => {
    expect(css).toMatch(/\.changes-modal-content\s*\{[\s\S]*border-radius:\s*var\(--radius-lg\)/);
    expect(css).toMatch(/\.changes-panel\s*\{[\s\S]*border-radius:\s*var\(--radius-md\)/);
  });
});
