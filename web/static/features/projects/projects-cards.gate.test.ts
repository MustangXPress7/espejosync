import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const dashboard = readFileSync(resolve(here, './projects-dashboard.js'), 'utf8');
const actions = readFileSync(resolve(here, './projects-actions.js'), 'utf8');
const appTabs = readFileSync(resolve(here, '../ui/app-tabs.js'), 'utf8');
const syncActions = readFileSync(resolve(here, '../sync/sync-actions.js'), 'utf8');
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

describe('25.6-13 owner card two groups (owner corrections 2026-12-26)', () => {
  const ownerStart = 'const ownProjectsHtml = projects.map(p => {';
  const ownerEnd = 'const remoteProjectsHtml = remoteJoinedProjects.map(rp => {';
  const ownerBlock = sliceBetween(dashboard, ownerStart, ownerEnd);

  it('renders left group (name, role circle, sync chip, custodian icon-only) then right group (force, folder, lock, changes)', () => {
    const ownerCard = sliceBetween(
      ownerBlock,
      'return `<div class="dash-card project-card" data-role="owner"',
      "}).join('');",
    );
    const sequence = [
      'class="dash-card-identity dash-owner-left"',
      'class="dash-card-name"',
      '${ownerRoleIcon}',
      '${ownerSyncChip}',
      '${serverToggleBtn}',
      'class="dash-card-actions dash-owner-right"',
      'data-action="projects-force-sync"',
      'data-action="projects-open-folder"',
      'data-action="projects-lock"',
      'data-action="projects-open-changes"',
    ];
    const positions = sequence.map(marker => ownerCard.indexOf(marker));
    for (let i = 0; i < sequence.length; i += 1) {
      expect(positions[i], `missing owner row element: ${sequence[i]}`).toBeGreaterThan(-1);
      if (i > 0) {
        expect(positions[i], `owner row element out of order: ${sequence[i]}`).toBeGreaterThan(positions[i - 1]);
      }
    }
    expect(ownerBlock).toContain('dash-role-icon dash-role-circle');
    expect(ownerBlock).toContain('class="dash-card-head dash-owner-row"');
    expect(ownerBlock).not.toContain('class="dash-card-head-main"');
    // INV-18: no owner second row / meta line (ruta/ubicacion) / overflow.
    expect(ownerBlock).not.toContain('dash-card-second-row');
    expect(ownerBlock).not.toContain('dash-card-meta-line');
    expect(ownerBlock).not.toContain('dash-card-overflow');
    expect(ownerBlock).not.toContain('projects-overflow');
    // No "Local" badge/text rendered on owner card.
    expect(ownerBlock).not.toMatch(/>Local</);
    expect(dashboard).not.toContain('>Acciones<');
  });

  it('shows custodio icon-only only with active server; preserves real handlers (no visible letters)', () => {
    expect(ownerBlock).toContain('const serverToggleBtn = hasServerContactsDash');
    expect(ownerBlock).toContain('!c.revoked_at');
    // Real actions preserved (INV-13).
    expect(ownerBlock).toContain('data-action="projects-send-server"');
    expect(ownerBlock).toContain('data-action="projects-revoke-server"');
    // Icon-only: aria-label/title remain, but no visible text nodes.
    expect(ownerBlock).toContain("t('projects.upload_to_custodian')");
    expect(ownerBlock).toContain("t('projects.on_server')");
    expect(ownerBlock).not.toContain("><span>${escapeHtml(t('projects.upload_to_custodian'))}</span>");
    expect(ownerBlock).not.toContain(")}>${t('projects.on_server')}</button>");
    // No "Local" indicator.
    expect(ownerBlock).not.toContain("t('server.local_label')");
    expect(i18n).toContain("'projects.upload_to_custodian': 'Subir a custodio'");
    expect(i18n).toContain("'projects.upload_to_custodian': 'Upload to custodian'");
    // Sync detail still reachable via chip (existing action, D-25.6-07).
    expect(ownerBlock).toContain('data-action="projects-sync-detail"');
  });

  it('horizontal: one row with left/right groups separated; vertical (<=768px): exactly 2 rows (top left group, bottom right group), no ruta/meta/overflow', () => {
    const ownerCss = sliceBetween(css, '/* 25.6-13 (owner spec 2026-12-26): owner card is ONE horizontal row', '/* 25.6-08 (owner 2026-12-26): expanded replica');
    // Horizontal row: separated groups.
    expect(ownerCss).toMatch(/\.dash-card\[data-role="owner"\]\s*\.dash-card-head\.dash-owner-row\s*\{[\s\S]*flex-wrap:\s*nowrap/);
    expect(ownerCss).toMatch(/\.dash-card\[data-role="owner"\]\s*\.dash-card-head\.dash-owner-row\s*\{[\s\S]*justify-content:\s*space-between/);
    expect(ownerCss).toContain('.dash-card-identity.dash-owner-left');
    expect(ownerCss).toContain('.dash-card-actions.dash-owner-right');
    // Vertical: exactly 2 rows by stacking the two groups.
    const max768At = ownerCss.indexOf('@media (max-width: 768px) {');
    expect(max768At).toBeGreaterThan(-1);
    const max768 = ownerCss.slice(max768At);
    expect(max768).toMatch(/\.dash-card-head\.dash-owner-row\s*\{[\s\S]*flex-direction:\s*column/);
    expect(max768).toContain('.dash-card-identity.dash-owner-left');
    expect(max768).toContain('.dash-card-actions.dash-owner-right');
    // No 3rd row / no ruta/ubicacion / no overflow in vertical owner card.
    expect(max768).not.toContain('dash-card-second-row');
    expect(max768).not.toContain('dash-card-meta-line');
    expect(max768).not.toContain('dash-card-overflow');
    expect(ownerCss).not.toContain('dash-card-second-row');
    expect(css).toMatch(/\.dash-role-icon\.dash-role-circle\s*\{[\s\S]*background:\s*var\(--accent\)/);
  });
});

describe('25.6 sentenciador softening (P-11, D-25.6-10)', () => {
  it('uses tokenized radii for sentenciador/modal surfaces', () => {
    expect(css).toMatch(/\.changes-modal-content\s*\{[\s\S]*border-radius:\s*var\(--radius-lg\)/);
    expect(css).toMatch(/\.changes-panel\s*\{[\s\S]*border-radius:\s*var\(--radius-md\)/);
  });
});

describe('25.6-14 project tab row 1 exact card replica + row 2 icon-only actions (owner spec 2026-12-26)', () => {
  const tabBlock = sliceBetween(
    appTabs,
    'export function createProjectTabContent(tabId)',
    'export function createRemoteProjectTabContent(tabId)',
  );
  const barBlock = sliceBetween(
    tabBlock,
    '<div class="dash-card project-card pd-project-card-bar"',
    '<div class="project-detail-layout">',
  );
  const row1Block = sliceBetween(barBlock, '<div class="dash-card-head dash-owner-row">', '<div class="pd-row2-icons"');
  const row2Block = sliceBetween(barBlock, '<div class="pd-row2-icons"', '<div class="pd-bar-meta"');

  it('row 1 is exact replica of owner card: left (name+purple role+sync chip+custodian icon-only conditional) right (force,folder,lock,cambios)', () => {
    expect(row1Block).toContain('dash-card-identity dash-owner-left');
    expect(row1Block).toContain('dash-card-actions dash-owner-right');
    const sequence = [
      'class="dash-card-name"',
      '${ownerRoleIcon}',
      '${ownerSyncChip}',
      'id="pd-btn-send-server-${tabId}"',
      'data-custodian-icon="1"',
      'class="dash-card-actions dash-owner-right"',
      'data-action="projects-force-sync"',
      'data-action="projects-open-folder"',
      'data-action="projects-lock"',
      'data-action="projects-open-changes"',
    ];
    const positions = sequence.map(m => row1Block.indexOf(m));
    for (let i = 0; i < sequence.length; i += 1) {
      expect(positions[i], `missing/out row1: ${sequence[i]}`).toBeGreaterThan(-1);
      if (i > 0) expect(positions[i], `order row1: ${sequence[i]}`).toBeGreaterThan(positions[i - 1]);
    }
    // custodio icon-only conditional (no text, hidden by default, real action)
    expect(row1Block).toContain('data-action="projects-send-server"');
    expect(row1Block).toContain("t('projects.upload_to_custodian')");
    expect(row1Block).not.toContain('pd-server-switch-label');
    expect(row1Block).not.toContain('pd-server-switch-knob');
    // no extra text buttons mixed into row 1
    expect(row1Block).not.toContain('>Corona<');
    expect(row1Block).not.toContain('>Eliminar<');
    expect(row1Block).not.toContain('>Cambios<');
    expect(row1Block).not.toContain('pd-bar-btn');
  });

  it('row 2 is ONLY discrete icon buttons (no visible text) for the 8 owner actions with aria-label/title and real handlers (INV-13)', () => {
    const expected = [
      ['projects-invite', "t('projects.invite_member')"],
      ['act_134', "t('projects.change_location')"],
      ['projects-exclusions', "t('projects.exclusions')"],
      ['projects-trash', "t('projects.trash')"],
      ['projects-rules-global', "t('projects.rules_extension_general')"],
      ['projects-rules-selective', "t('projects.rules_extension_selective')"],
      ['projects-rules-collaborator', "t('projects.collaborator_rules_title')"],
      ['projects-crown', "t('projects.crown')"],
      ['projects-delete', "t('common.delete')"], // real existing action kept (no text, icon-only)
    ];
    // actions present in order (row2Icon helper renders data-action from arg)
    let cursor = -1;
    for (const [action, label] of expected) {
      const pos = row2Block.indexOf(`data-action="${action}"`);
      expect(pos, `missing row2 action ${action}`).toBeGreaterThan(cursor);
      expect(row2Block).toContain(label);
      cursor = pos;
    }
    // icon-only: no visible text nodes inside row2 buttons (only <svg>...</svg>)
    expect(row2Block).not.toContain('>Invitar miembro<');
    expect(row2Block).not.toContain('>Cambiar ubicaci?n<');
    expect(row2Block).not.toContain('>Exclusiones<');
    expect(row2Block).not.toContain('>Papelera<');
    expect(row2Block).not.toContain('>Reglas de extensi?n general<');
    expect(row2Block).not.toContain('>Reglas de extensi?n selectiva<');
    expect(row2Block).not.toContain('>Restricciones por colaborador<');
    expect(row2Block).not.toContain('>Corona<');
    expect(row2Block).not.toContain('>Eliminar<');
    // each icon button has aria-label+title and 24x24 1.5-stroke svgs
    expect(row2Block.match(/width="24" height="24" viewBox="0 0 24 24"/g)?.length).toBe(expected.length);
    expect(row2Block.match(/stroke-width="1.5"/g)?.length).toBe(expected.length);
    expect(row2Block.match(/aria-hidden="true"/g)?.length).toBe(expected.length);

    // real backing handlers still exist
    expect(syncActions).toContain("['act_134', () => changeProjectLocation()]");
    for (const [action] of expected.filter(([a]) => a !== 'act_134')) {
      expect(actions, `no delegated handler for ${action}`).toContain(`['${action}'`);
    }
    expect(actions).toContain('openExtensionRulesScanModal');
    expect(actions).toContain("openProjectRulesSection('rules-per-file-title')");
    expect(actions).toContain("openProjectRulesSection('rules-collab-title')");
    expect(actions).toContain('loadProjectExtensionRules');
    expect(actions).toContain('openProjectRulesModal');
    // no fabricated actions
    expect(row2Block).not.toContain("'projects-relocate'");
    expect(row2Block).not.toContain("'projects-change-location'");
    expect(row2Block).not.toContain("'projects-collaborator-restrictions'");
  });

  it('INV-18: removes bloated 25.6-08 text action bars and keeps single ids / no duplicates', () => {
    expect(tabBlock).not.toContain('pd-bar-expanded');
    expect(tabBlock).not.toContain('pd-bar-btn');
    expect(tabBlock).not.toContain('pd-sidebar-cambios');
    expect(tabBlock).not.toContain('id="pd-btn-rules-${tabId}"');
    expect(tabBlock).not.toContain('margin-left:auto;display:flex;gap:6px');
    expect(tabBlock.match(/id="pd-btn-invite-\$\{tabId\}"/g)?.length).toBe(1);
    expect(dashboard).not.toContain('const changeBtn =');
    expect(dashboard).toContain('syncProjectTabBarAffordances');
    const renderedActions = [...barBlock.matchAll(/data-action="([^"]+)"/g)].map(m => m[1]);
    expect(new Set(renderedActions).size, 'duplicate data-action in project tab bar').toBe(renderedActions.length);
  });

  it('uses existing i18n keys and compact icon-only CSS (row2)', () => {
    for (const key of [
      'projects.invite_member',
      'projects.change_location',
      'projects.exclusions',
      'projects.trash',
      'projects.rules_extension_general',
      'projects.rules_extension_selective',
      'projects.collaborator_rules_title',
      'projects.crown',
      'projects.force_send',
      'projects.open_folder',
      'projects.lock_until_sync',
    ]) {
      expect(tabBlock).toContain(`t('${key}')`);
    }
    for (const key of [
      'projects.invite_member',
      'projects.change_location',
      'projects.exclusions',
      'projects.trash',
      'projects.rules_extension_general',
      'projects.rules_extension_selective',
      'projects.collaborator_rules_title',
      'projects.crown',
    ]) {
      expect(i18n.match(new RegExp(`["']${key}["']\\s*:`, 'g'))?.length ?? 0,
        `ES/EN i18n entries for ${key}`).toBeGreaterThanOrEqual(2);
    }
    expect(css).toContain('.pd-project-card-bar');
    expect(css).toContain('.pd-row2-icons');
    expect(css).toContain('.pd-row2-icon');
    expect(css).not.toContain('.pd-bar-expanded');
    // Explorer table keeps Tipo (app) column and sidebar keeps the member list.
    expect(tabBlock).toContain("t('files.type_app')");
    expect(tabBlock).toContain('id="pd-members-${tabId}"');
    expect(dashboard).toContain('data-action="projects-sync-detail"');
  });
});
