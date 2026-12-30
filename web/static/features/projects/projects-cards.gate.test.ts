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
const serverShare = readFileSync(resolve(here, '../server/server-share.js'), 'utf8');
const cardInvite = readFileSync(resolve(here, '../users/card-invite.js'), 'utf8');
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
    // Dashboard owner card keeps these actions; custodian send/revoke lives in
    // project tab row 2 (secondary) + server-share.js (25.6-17 owner correction),
    // not in dashboard.
    for (const action of [
      'projects-force-sync',
      'projects-open-folder',
      'projects-lock',
      'projects-open-changes',
      'projects-remote-push',
      'projects-remote-pull',
      'projects-remote-remove',
    ]) {
      expect(dashboard).toContain(`data-action="${action}"`);
    }
    expect(dashboard).not.toContain('data-action="projects-send-server"');
    expect(dashboard).not.toContain('data-action="projects-revoke-server"');
    expect(appTabs).toContain('data-action="projects-send-server"');
    expect(serverShare).toContain('projects-send-server');
    expect(serverShare).toContain('projects-revoke-server');
  });

  it('defines dense card CSS hooks', () => {
    expect(css).toContain('.dash-role-icon');
    expect(css).toContain('.dash-card-overflow');
    expect(css).toContain('.dash-card-meta-line');
  });

  it('25.6-29: remote card uses canonical horizontal owner-row classes and original remote changes button at far right', () => {
    const remoteBlock = sliceBetween(dashboard, 'const remoteProjectsHtml = remoteJoinedProjects.map(rp => {', "}).join('');\n\n            projContainer.innerHTML = ownProjectsHtml + remoteProjectsHtml;");
    // canonical horizontal structure (same as owner)
    expect(remoteBlock).toContain('dash-card-head dash-owner-row');
    expect(remoteBlock).toContain('dash-card-identity dash-owner-left');
    expect(remoteBlock).toContain('dash-card-actions dash-owner-right');
    expect(remoteBlock).not.toContain('dash-card-bar');
    // original remote changes button contract
    expect(remoteBlock).toContain('data-cambios-btn="${rp.id}"');
    expect(remoteBlock).toContain('data-cambios-role="remote"');
    expect(remoteBlock).toContain('data-action="projects-remote-review"');
    expect(remoteBlock).toContain('projects.review_incoming_change_one');
    expect(remoteBlock).toContain('projects.no_incoming_changes');
    expect(remoteBlock).toContain('class="dash-changes-core"');
    expect(remoteBlock).not.toContain('dash-cambios-count');
    expect(remoteBlock).not.toContain('data-cambios-btn-remote');
    // changes button is the far-right (last) action
    const changesPos = remoteBlock.lastIndexOf('data-action="projects-remote-review"');
    const overflowPos = remoteBlock.lastIndexOf('dash-card-overflow');
    expect(changesPos).toBeGreaterThan(-1);
    expect(overflowPos).toBeGreaterThan(-1);
    expect(changesPos).toBeGreaterThan(overflowPos);
  });
});

describe('25.6-13 owner card two groups (owner corrections 2026-12-26)', () => {
  const ownerStart = 'const ownProjectsHtml = projects.map(p => {';
  const ownerEnd = 'const remoteProjectsHtml = remoteJoinedProjects.map(rp => {';
  const ownerBlock = sliceBetween(dashboard, ownerStart, ownerEnd);

  it('renders left group (name, role circle, sync chip) then right group (force, folder, lock, changes); no custodian in dashboard (25.6-17)', () => {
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

  it('dashboard owner card has NO custodio button (25.6-17 owner: secondary in project tab only); no Local badge; sync detail reachable', () => {
    // 25.6-17 owner correction: "Subir a custodio" must NOT be in dashboard.
    // It is accepted only in the project tab (secondary row 2), shown only when
    // there is a REAL server (see 25.6-14/17 project-tab test + server-share gate).
    expect(ownerBlock).toContain("const serverToggleBtn = '';");
    expect(ownerBlock).not.toContain('hasServerContactsDash');
    expect(ownerBlock).not.toContain('data-action="projects-send-server"');
    expect(ownerBlock).not.toContain('data-action="projects-revoke-server"');
    expect(ownerBlock).not.toContain("t('projects.upload_to_custodian')");
    // No "Local" indicator.
    expect(ownerBlock).not.toContain("t('server.local_label')");
    expect(ownerBlock).not.toMatch(/>Local</);
    // Sync detail still reachable via chip (existing action, D-25.6-07).
    expect(ownerBlock).toContain('data-action="projects-sync-detail"');
  });

  it('custodio action is real-server gated (accepted custodian, not plain collaborator) and handlers preserved (INV-13)', () => {
    // Real server = kind==='server' + verified_at + server_url + not revoked (same gate as sendToServer).
    expect(serverShare).toContain("kind !== 'server'");
    expect(serverShare).toContain('verified_at');
    expect(serverShare).toContain('isRealServerContact');
    expect(serverShare).toContain('projects-send-server');
    expect(serverShare).toContain('projects-revoke-server');
    // Must not show based on "any contact with server_url".
    expect(serverShare).not.toContain("some(c => {\n                const su = String(c && c.server_url ? c.server_url : '').trim();\n                return su !== '' && /:\/\\//.test(su) && !c.revoked_at;\n            })");
    // i18n labels exist (icon-only uses them as aria-label/title).
    expect(i18n).toContain("'projects.upload_to_custodian': 'Subir a custodio'");
    expect(i18n).toContain("'projects.upload_to_custodian': 'Upload to custodian'");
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

describe('25.6-14/17 project tab row 1 replica + row 2 secondary icon-only actions (owner spec 2026-12-26)', () => {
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

  it('row 1 is exact replica of owner card: left (name+purple role+sync chip) right (force,folder,lock,cambios); NO custodio in row 1', () => {
    expect(row1Block).toContain('dash-card-identity dash-owner-left');
    expect(row1Block).toContain('dash-card-actions dash-owner-right');
    const sequence = [
      'class="dash-card-name"',
      '${ownerRoleIcon}',
      '${ownerSyncChip}',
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
    // 25.6-17 owner: custodio accepted in tab but SECONDARY (row 2), not row 1.
    expect(row1Block).not.toContain('pd-btn-send-server-');
    expect(row1Block).not.toContain('data-action="projects-send-server"');
    expect(row1Block).not.toContain('pd-server-switch-label');
    expect(row1Block).not.toContain('pd-server-switch-knob');
    // no extra text buttons mixed into row 1
    expect(row1Block).not.toContain('>Corona<');
    expect(row1Block).not.toContain('>Eliminar<');
    expect(row1Block).not.toContain('>Cambios<');
    expect(row1Block).not.toContain('pd-bar-btn');
  });

  it('project tab Cambios is a labeled button with icon and count badge (owner 2026-12-30)', () => {
    const changesBtn = sliceBetween(row1Block, 'id="pd-btn-cambios-${tabId}"', '</button>');
    expect(row1Block).toContain('pd-changes-btn');
    expect(row1Block).toContain('pd-action-btn');
    expect(row1Block).toContain("t('projects.force_send')");
    expect(row1Block).toContain("t('projects.open_folder')");
    expect(changesBtn).toContain("t('projects.changes')");
    expect(changesBtn).toContain('<svg');
    expect(changesBtn).toContain('dash-changes-core');
    expect(changesBtn).not.toContain('progress-ring');
    expect(changesBtn).toContain('data-action="projects-open-changes"');
    expect(css).toContain('.pd-changes-btn');
  });

  it('fuses the action bar and explorer without the redundant files heading (owner 2026-12-30)', () => {
    expect(tabBlock).not.toContain("<h3>${escapeHtml(t('files.title'))}</h3>");
    expect(css).toMatch(/\.pd-project-top\s*\{[\s\S]*row-gap:\s*var\(--space-2\)/);
  });

  it('row 2 is ONLY discrete icon buttons (no visible text) for secondary owner actions with aria-label/title and real handlers (INV-13)', () => {
    const expected = [
      ['projects-send-server', "t('projects.upload_to_custodian')"], // 25.6-17: custodio in secondary row 2 (not dashboard, not row 1)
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
    // custodio: icon-only, hidden by default, real-server gated by server-share.js (not shown for plain collaborator)
    expect(row2Block).toContain('id="pd-btn-send-server-');
    expect(row2Block).toContain('data-custodian-icon="1"');
    expect(row2Block).toContain('style="display:none;"');
    // icon-only: no visible text nodes inside row2 buttons (only <svg>...</svg>)
    expect(row2Block).not.toContain('>Subir a custodio<');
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
    expect(row2Block.match(/<svg[^>]*aria-hidden="true"/g)?.length).toBe(expected.length);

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

describe('25.6-21 project tab sync chip shares the dashboard resolver (owner gap 2026-12-27)', () => {
  const tabBlock = sliceBetween(
    appTabs,
    'export function createProjectTabContent(tabId)',
    'export function createRemoteProjectTabContent(tabId)',
  );
  const refreshBlock = sliceBetween(
    dashboard,
    'export function refreshProjectTabSyncChips(',
    'export function getDashboardProjectById(',
  );
  const tabDataBlock = sliceBetween(
    dashboard,
    'export async function loadProjectTabData(',
    'export async function loadRemoteProjectTabData(',
  );
  const ownerCardBlock = sliceBetween(
    dashboard,
    'const ownProjectsHtml = projects.map(p => {',
    'const remoteProjectsHtml = remoteJoinedProjects.map(rp => {',
  );

  it('tab chip is built by ownerProjectSyncChipHtml — never a hardcoded checking state', () => {
    // The tab chip must come from the SAME builder/resolver/cache as the
    // dashboard owner card (INV-12: state is evidence, never invented).
    expect(tabBlock).toContain('ownerProjectSyncChipHtml(');
    expect(tabBlock).not.toContain('resolveProjectSyncState');
    expect(tabBlock).not.toContain("key: 'checking'");
    // No chip markup/tone/label inlined in the tab template: a literal
    // `Comprobando…` baked into the tab is exactly the frozen state the
    // owner reported. The label only exists inside the shared builder.
    expect(tabBlock).not.toContain('ball-chip--sync-');
    expect(tabBlock).not.toContain('projects.sync.checking');
    // Both surfaces resolve through the same function with the same inputs.
    expect(dashboard).toContain(
      'resolveOwnerSyncState(record, Number(record.pending_count) || 0, dashboardDataLoadedCache)',
    );
    expect(ownerCardBlock).toContain('resolveOwnerSyncState(p, pendingCount, dashboardDataLoaded)');
    expect(dashboard).toContain('const state = record\n        ? resolveOwnerSyncState(');
  });

  it('refreshProjectTabSyncChips re-renders open tab chips from that same builder (no frozen Comprobando)', () => {
    expect(refreshBlock, 'refreshProjectTabSyncChips must exist').not.toBe('');
    expect(refreshBlock).toContain('ownerProjectSyncChipHtml(');
    expect(refreshBlock).toContain('replaceWith');
    // Targets the existing chip inside the open tab panel (remote tabs have
    // no owner chip and are skipped by the .pd-project-card-bar scope).
    expect(refreshBlock).toContain('.pd-project-card-bar[data-role="owner"][data-project-id]');
    expect(refreshBlock).toContain('.ball-chip[data-action="projects-sync-detail"][data-role="owner"]');
    // Rebuilt attrs keep the delegated sync-detail handler working (INV-13).
    expect(refreshBlock).toContain('data-role="owner" data-project-id="${projectId}"');
    // The refresh never renders chip markup itself: the D-01 single chip
    // source stays the shared builder (feedback-25-4 gate counts it at 4).
    expect(refreshBlock).not.toContain('projectSyncChipHtml(');
  });

  it('is wired into loadDashboard (evidence arrival) and loadProjectTabData (tab entry + one-shot bootstrap)', () => {
    const dashBody = sliceBetween(dashboard, 'export async function loadDashboard()', 'export function toggleContactExtra(');
    expect(dashBody).toContain('refreshProjectTabSyncChips();');
    // Refreshed as soon as the cache that feeds the resolver is written.
    const cacheAt = dashboard.indexOf('setDashboardProjectsCache(Array.isArray(projects) ? projects : []);');
    expect(cacheAt).toBeGreaterThan(-1);
    expect(dashboard.slice(cacheAt, cacheAt + 400)).toContain('refreshProjectTabSyncChips();');
    // Tab entry repaints the chip, and fetches dashboard evidence once when
    // the session booted straight into a project tab (the 10s poll only
    // runs on dashboard/conexión), so the chip can leave `Comprobando…`.
    expect(tabDataBlock).toContain('refreshProjectTabSyncChips();');
    expect(tabDataBlock).toContain('if (!dashboardDataLoadedCache) loadDashboard()');
  });
});

describe('25.6-23 connection-card invite action uses an envelope SVG (owner gap 2026-12-27)', () => {
  it('buildLanCardAction renders a non-emoji envelope outline in the app icon style', () => {
    const action = sliceBetween(cardInvite, 'export function buildLanCardAction(', '\n}');
    expect(action).not.toBe('');
    // Envelope semantics restored (25.6-20 had swapped it for a person-plus).
    expect(action).toContain('<rect x="3" y="5" width="18" height="14" rx="2"/>');
    expect(action).toContain('<path d="m3 7 9 6 9-6"/>');
    expect(action).not.toContain('M16 21v-2a4 4 0 0 0-4-4H6');
    expect(action).not.toMatch(/[\u2709\u{1F4E9}\u{1F4E7}]/u);
    // App icon style: 24x24 outline, stroke 1.5, round caps/joins, aria-hidden.
    expect(action).toContain('viewBox="0 0 24 24"');
    expect(action).toContain('stroke-width="1.5"');
    expect(action).toContain('stroke-linecap="round"');
    expect(action).toContain('stroke-linejoin="round"');
    expect(action).toMatch(/<svg[^>]*aria-hidden="true"/);
  });

  it('keeps the connection-card contract untouched (INV-13): action, ids, labels, one button', () => {
    expect(cardInvite).toContain('data-action="invite-general"');
    expect(cardInvite).toContain('data-contact-id="${contact.id}"');
    expect(cardInvite).toContain('title="${title}" aria-label="${title}"');
    expect(cardInvite).toContain('class="btn btn-primary btn-icon dash-icon-btn"');
    expect(cardInvite).toContain("t('users.invite_general_lan_title')");
    expect(cardInvite).toContain("t('users.invite_general_title')");
    // Dashboard connection cards consume this builder as their primary action.
    expect(dashboard).toContain('buildLanCardAction(c, lanPeer)');
  });
});

describe('25.6-24 dashboard owner card lock icon is a standard SVG, never an emoji (owner gap 2026-12-27)', () => {
  const ownerBlock = sliceBetween(
    dashboard,
    'const ownProjectsHtml = projects.map(p => {',
    'const remoteProjectsHtml = remoteJoinedProjects.map(rp => {',
  );
  const syncBlock = sliceBetween(dashboard, 'export function syncLockedUi(', 'export async function lockProject(');

  it('owner card template renders the standard outline padlock (24x24, stroke 1.5, aria-hidden) with the lock contract intact (INV-13)', () => {
    const lockBtn = sliceBetween(ownerBlock, 'data-lock-project="${p.id}"', '<button class="dash-cambios-btn');
    expect(lockBtn).toContain('data-action="projects-lock"');
    expect(lockBtn).toContain('role="switch"');
    expect(lockBtn).toContain('aria-checked="${lockAria}"');
    expect(lockBtn).toContain('title="${lockTitle}" aria-label="${lockTitle}"');
    // Standard app icon contract (D-25.6-16).
    expect(lockBtn).toContain('<svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">');
    expect(lockBtn).toContain('<rect x="5" y="11" width="14" height="10" rx="2"/>');
    expect(lockBtn).toContain('<path d="M8 11V7a4 4 0 1 1 8 0v4"/>');
    // No emoji-style lock anywhere on the owner card.
    expect(ownerBlock).not.toContain('\u{1F512}');
  });

  it('syncLockedUi repaints the dashboard card lock with the same SVG (the old raw 🔒 overwrote the template on every poll)', () => {
    expect(syncBlock, 'syncLockedUi must exist').not.toBe('');
    expect(syncBlock).not.toContain('\u{1F512}');
    expect(syncBlock).toContain('<rect x="5" y="11" width="14" height="10" rx="2"/>');
    expect(syncBlock).toContain('<path d="M8 11V7a4 4 0 1 1 8 0v4"/>');
    expect(syncBlock).toContain('stroke-width="1.5"');
    expect(syncBlock).toMatch(/<svg[^>]*aria-hidden="true"/);
    // Contract preserved while repainting (INV-13): classes, state, labels.
    expect(syncBlock).toContain("btn.classList.toggle('is-locked', locked)");
    expect(syncBlock).toContain("btn.setAttribute('aria-checked', locked ? 'true' : 'false')");
    expect(syncBlock).toContain("const title = locked ? t('projects.unlock_title') : t('projects.lock_title');");
    // Tab lock button keeps its text label branch (tab = text, card = icon).
    expect(syncBlock).toContain("locked ? t('projects.locked_badge') : t('projects.lock_badge')");
  });

  it('lock badge i18n strings are clean text (no emoji glyph) in ES and EN', () => {
    expect(i18n).toContain("'projects.locked_badge': 'Bloqueado'");
    expect(i18n).toContain("'projects.lock_badge': 'Bloquear'");
    expect(i18n).toContain("'projects.locked_badge': 'Locked'");
    expect(i18n).toContain("'projects.lock_badge': 'Lock'");
    expect(i18n).not.toContain('\u{1F512}');
    // Dashboard lock badge still renders from the clean badge-text key.
    expect(dashboard).toContain('projects.locked_badge_text');
  });
});
