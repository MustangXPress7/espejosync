import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { DICTS } from './lib/i18n.js';

const here = dirname(fileURLToPath(import.meta.url));
const read = (name: string) => readFileSync(resolve(here, name), 'utf8');

const css = read('style.css');
const renderHelpers = read('ui/render-helpers.js');
const alertsView = read('features/sync/alerts-view.js');
const projectsDashboard = read('features/projects/projects-dashboard.js');
const uiMiscActions = read('features/ui/ui-misc-actions.js');
const transferPanel = read('features/sync/transfer-panel.js');
const transferPanelActions = read('features/sync/transfer-panel-actions.js');
const i18nSource = read('lib/i18n.js');

function ruleBodies(source: string, selector: string): string[] {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const re = new RegExp('(^|\\n)[ \\t]*' + escaped + '[ \\t]*\\{([^}]*)\\}', 'g');
  const bodies: string[] = [];
  let match: RegExpExecArray | null;
  while ((match = re.exec(source)) !== null) bodies.push(match[2]);
  return bodies;
}

function flat(body: string): string {
  return body.replace(/\s+/g, ' ').trim();
}

describe('feedback 25.4 gate (D-05..D-12 transfer/empty contract tracer)', () => {
  it('D-05: alerts-view delegates empty states to renderEmptyState and keeps its signature', () => {
    expect(alertsView).toContain('export function alertsEmptyHtml(scoped, firstPage)');
    expect(alertsView).toContain('renderEmptyState(');
    expect(alertsView).not.toContain('<div class="empty-state"><span>${escapeText(');
    expect(alertsView).not.toContain('sync.contact_activity_hint))}</span></div>');
    // Canonical helper escapes message, hint and action via escapeHtml (T-25.4-01).
    expect(renderHelpers).toContain('escapeHtml(message)');
    expect(renderHelpers).toContain('escapeHtml(hint)');
  });

  it('D-07 / INV-13: alerts load-error retry is a real delegated data-action', () => {
    expect(uiMiscActions).toContain("['alerts-retry',()=>loadAlertsPanelPage(0)]");
    expect(uiMiscActions).toContain("dataAction: 'alerts-retry'");
  });

  it('D-06: canonical empty and skeleton helpers stay exported', () => {
    expect(renderHelpers).toContain('export function renderEmptyState');
    expect(renderHelpers).toContain('export function renderSkeletonTable');
    expect(renderHelpers).toContain('export function renderSkeletonCards');
    expect(renderHelpers).toContain('export function renderSkeletonList');
    // D-05 micro-fusion: hint styling lives in CSS, not in an inline style string.
    expect(renderHelpers).toContain('class="empty-state-hint"');
    expect(renderHelpers).not.toContain('class="empty-state-hint" style=');
    expect(css).toContain('.empty-state-hint');
  });

  it('D-12/D-14: canonical ES/EN status vocabulary exists in i18n', () => {
    const statusKeys = [
      'transfer.status.neutral',
      'transfer.status.iniciando',
      'transfer.status.parked',
      'transfer.status.applied',
      'transfer.status.rejected',
      'transfer.status.expired',
      'transfer.status.dismissed',
      'transfer.status.idle',
    ];
    for (const key of statusKeys) {
      expect(i18nSource, `i18n must declare ${key} in ES/EN`).toContain(`'${key}'`);
      expect(DICTS.es[key], `ES value for ${key}`).toBeTruthy();
      expect(DICTS.en[key], `EN value for ${key}`).toBeTruthy();
    }
    expect(DICTS.es['transfer.status.neutral']).toBe('Sin estado');
    expect(DICTS.en['transfer.status.neutral']).toBe('No status');
    expect(DICTS.es['transfer.status.parked']).toBe('En espera');
    expect(DICTS.en['transfer.status.parked']).toBe('Waiting');
    expect(DICTS.es['transfer.status.rejected']).toBe('Rechazado');
    expect(DICTS.en['transfer.status.rejected']).toBe('Rejected');

    const syncKeys: Record<string, [string, string]> = {
      'projects.sync.checking': ['Comprobando…', 'Checking...'],
      'projects.sync.up_to_date': ['Al día', 'Up to date'],
      'projects.sync.syncing': ['Sincronizando', 'Syncing'],
      'projects.sync.pending': ['Pendiente', 'Pending'],
      'projects.sync.error': ['Error', 'Error'],
      'projects.sync.offline': ['Sin conexión', 'Offline'],
      'projects.sync.state_aria': ['Estado de sincronización: {{state}}', 'Sync status: {{state}}'],
    };
    for (const [key, [es, en]] of Object.entries(syncKeys)) {
      expect(i18nSource, `i18n must declare ${key}`).toContain(`'${key}'`);
      expect(DICTS.es[key], `ES value for ${key}`).toBe(es);
      expect(DICTS.en[key], `EN value for ${key}`).toBe(en);
    }
  });

  it('D-10: transfer-panel keeps its approved backdrop-filter blur overlay', () => {
    const body = ruleBodies(css, '.transfer-panel').map(flat).join('\n');
    expect(body).toMatch(/backdrop-filter:\s*blur\(10px\)/);
    expect(css, 'D-10 blur exception must be documented next to .transfer-panel').toMatch(
      /D-10[\s\S]{0,260}\.transfer-panel\s*\{/,
    );
  });

  it('D-12: transfer-panel exports one i18n-backed status label resolver (no raw ES leaks)', () => {
    expect(transferPanel).toContain('export function transferStatusLabel(');
    expect(transferPanel).toContain("import { t, translateError, getLocale } from '../../lib/i18n.js'");
    expect(transferPanel).toContain('return t(STATUS_LABELS[status] || STATUS_LABELS.neutral)');
    expect(transferPanel).not.toContain("neutral: 'sin estado'");
    expect(transferPanel).toContain('neutral: \'transfer.status.neutral\'');
    for (const code of ['parked', 'applied', 'rejected', 'expired', 'dismissed', 'idle', 'iniciando']) {
      expect(transferPanel, `STATUS_LABELS must map ${code} to an i18n key`).toContain(`${code}: 'transfer.status.${code}'`);
    }
    // Honest evidence-based resolution contract stays intact (INV-12).
    expect(transferPanel).toContain('export function resolveRowStatus(status, activity, actionResult)');
  });

  it('D-09/D-11/D-12: pill, panel rows and aria share the resolver; no hardcoded ES direction literals', () => {
    expect(transferPanelActions).toContain('transferStatusLabel(');
    expect(transferPanelActions).not.toContain('↑ Subiendo');
    expect(transferPanelActions).not.toContain('↓ Bajando');
    expect(transferPanelActions).not.toContain('STATUS_LABELS[status]');
    // The pill direction reuses the exact same localized direction text as panel rows.
    expect(transferPanelActions).toContain('panelDirectionText(relevant.direction)');
    expect(transferPanelActions).toContain("transferStatusLabel('subiendo')");
    expect(transferPanelActions).toContain("transferStatusLabel('bajando')");
  });

  it('D-05/D-09/D-12: transfer empty row keeps its panel-specific list item with canonical i18n copy', () => {
    // INV-18 named decision: the empty row is an <li> inside #transfer-panel-list,
    // so it stays panel-specific (not forced into renderEmptyState's <div>/<tr>
    // shape) and reuses the canonical copy keys — no parallel empty system.
    expect(transferPanelActions).toContain("className = 'transfer-panel-empty'");
    expect(transferPanelActions).toContain("t('transfer.empty')");
    expect(transferPanelActions).toContain("t('transfer.empty_hint')");
    expect(transferPanelActions).toContain("summary.textContent = t('transfer.transfers')");
    const emptyBlock = transferPanelActions.slice(
      transferPanelActions.indexOf("empty.className = 'transfer-panel-empty'"),
      transferPanelActions.indexOf("summary.textContent = t('transfer.transfers')"),
    );
    expect(emptyBlock).not.toMatch(/textContent\s*=\s*'[^']*[ÁÉÍÓÚÑáéíóúñ]/);
  });

  it('D-11: transfer row status classes map to the 25.4 semantic token palette', () => {
    const selector = (name: string) =>
      ruleBodies(css, `.transfer-panel-row--${name} .transfer-panel-row-status`).map(flat).join('\n');
    expect(selector('completado')).toContain('var(--success)');
    expect(selector('fallido')).toContain('var(--error)');
    expect(selector('reintentando')).toContain('var(--warning)');
    expect(selector('applied')).toContain('var(--success)');
    expect(selector('rejected')).toContain('var(--error)');
    expect(selector('expired')).toContain('var(--text-secondary)');
    expect(selector('parked')).toContain('var(--warning)');
    expect(selector('iniciando')).toContain('var(--warning)');
    for (const name of ['neutral', 'idle', 'dismissed']) {
      expect(selector(name), `muted rule for ${name}`).toContain('var(--text-secondary)');
    }
  });
});

describe('feedback 25.4 plan 02 gate (D-01..D-04 project sync chip + INV-12/13/18)', () => {
  function resolverBody(): string {
    const start = projectsDashboard.indexOf('export function resolveProjectSyncState(');
    expect(start, 'D-01: projects-dashboard.js must export resolveProjectSyncState').toBeGreaterThan(-1);
    const end = projectsDashboard.indexOf('\n}', start);
    return projectsDashboard.slice(start, end + 2);
  }

  it('D-01/D-04: canonical checking default and dot+text ball-chip markup', () => {
    expect(projectsDashboard).toContain('projects.sync.checking');
    expect(projectsDashboard).toContain('projects.sync.state_aria');
    expect(projectsDashboard).toContain('ball-chip--sync-');
    expect(projectsDashboard).toContain('ball-chip-dot');
    expect(projectsDashboard).toContain('ball-chip-label');
    expect(projectsDashboard).toContain('escapeHtml(label)');
    expect(projectsDashboard).toContain('resolveOwnerSyncState(');
    expect(projectsDashboard).toContain('resolveRemoteSyncState(');
    expect(resolverBody()).toContain("if (!known) return { key: 'checking', tone: 'muted' }");
  });

  it('D-02/D-03: sync chip CSS variants map to existing tokens only', () => {
    const variants: Record<string, string> = {
      ok: 'var(--success)',
      active: 'var(--accent)',
      pending: 'var(--warning)',
      error: 'var(--error)',
      muted: 'var(--text-secondary)',
    };
    for (const [name, token] of Object.entries(variants)) {
      const body = ruleBodies(css, `.ball-chip--sync-${name}`).map(flat).join('\n');
      expect(body, `D-03: .ball-chip--sync-${name} must map to ${token}`).toContain(token);
      expect(body, 'D-03: no new literal colors').not.toMatch(/#[0-9a-fA-F]{3,8}\b/);
    }
    expect(ruleBodies(css, '.ball-chip-dot').map(flat).join('\n')).toContain('background: currentColor');
    expect(ruleBodies(css, '.ball-chip-label').length).toBeGreaterThan(0);
  });

  it('D-04/INV-12: unknown and revoked never resolve to up_to_date', () => {
    const body = resolverBody();
    const knownGuard = body.indexOf('if (!known)');
    const revokedGuard = body.indexOf('revoked');
    const upToDate = body.indexOf("'up_to_date'");
    expect(knownGuard, 'D-04: unknown guard must precede up_to_date').toBeGreaterThan(-1);
    expect(revokedGuard, 'D-04: revoked guard must precede up_to_date').toBeGreaterThan(-1);
    expect(knownGuard).toBeLessThan(upToDate);
    expect(revokedGuard).toBeLessThan(upToDate);
    expect(projectsDashboard).toContain('const revoked = !!rp.revoked_at');
  });

  it('D-04 evidence honesty: missing last_seen_at is unknown, stale concrete date is offline', () => {
    expect(projectsDashboard).toContain('const hasLastSeen =');
    expect(projectsDashboard).toContain('!Number.isNaN(Date.parse(rp.last_seen_at))');
    expect(projectsDashboard).toContain('const presenceAgeMs =');
    expect(projectsDashboard).toContain('PRESENCE_WINDOW_MS');
    expect(projectsDashboard).toContain('const offlineByPresence = hasLastSeen && presenceAgeMs > PRESENCE_WINDOW_MS');
    expect(projectsDashboard).toContain('const hasPresenceEvidence = hasLastSeen || revoked');
    expect(projectsDashboard).toContain('const known = knownLoaded && (hasPresenceEvidence || hasTransferEvidence || hasPending)');
    expect(projectsDashboard).toContain('resolveProjectTransferEvidence(');
    expect(projectsDashboard).toContain('hasUnmappedTransferActivity');
  });

  it('INV-18: conn-presence competing status vocabulary is fused/demoted to factual metadata', () => {
    const fnStart = uiMiscActions.indexOf('export function renderConnectionPresence(rp)');
    expect(fnStart).toBeGreaterThan(-1);
    const fnEnd = uiMiscActions.indexOf('\n}', fnStart);
    const body = uiMiscActions.slice(fnStart, fnEnd + 2);
    expect(body).toContain('conn-presence--meta');
    expect(body).toContain("t('server.last_check')");
    for (const competing of ["t('server.reachable')", "t('server.no_signal')", "t('server.never')"]) {
      expect(body, `INV-18: ${competing} must not render as a competing sync status`).not.toContain(competing);
    }
    expect(body).not.toContain('conn-presence--ok');
    expect(body).not.toContain('conn-presence--quiet');
    expect(body).not.toContain('conn-presence--none');
    expect(uiMiscActions).toContain('export { PRESENCE_WINDOW_MS }');
  });

  it('D-13/D-14/INV-12: scoped success toasts stay ack-gated; intermediate states use info', () => {
    const toastSink = read('ui/toast.js');
    // D-15: single sink with unchanged defaults (no queue/dedupe framework).
    expect(toastSink).toContain('duration = 4000');
    expect(toastSink).not.toMatch(/\b(dedupe|toastQueue|enqueueToast)\b/);
    // Scoped files never call a bare showSuccess helper.
    for (const src of [uiMiscActions, projectsDashboard, alertsView, transferPanelActions]) {
      expect(src, 'D-15: no showSuccess shortcut in scoped surfaces').not.toContain('showSuccess(');
    }
    // Copy feedback only claims success after the clipboard copier resolves.
    expect(uiMiscActions).toContain('copyToClipboard(token)');
    expect(uiMiscActions).toContain(".then(() => showToast(t('settings.profile_identity_token_copied'), 'success'))");
    // Settings success calls stay behind a real ack callback / resp.ok.
    expect(uiMiscActions).toContain("onSaved: () => showToast(t('settings.extension_rules_saved'), 'success')");
    expect(uiMiscActions).toContain("if (resp.ok) {\n            showToast(t('settings.reset_instance_done'), 'success')");
    // Force-sync is an intermediate "send started" state, never a success claim.
    expect(projectsDashboard).toContain("showToast(t('projects.force_sync_started'), 'info')");
    expect(projectsDashboard).not.toContain("showToast(t('projects.force_sync_started'), 'success')");
    // INV-13: alerts load-error keeps its real retry action and no inert new button.
    expect(uiMiscActions).toContain("['alerts-retry',()=>loadAlertsPanelPage(0)]");
    expect(uiMiscActions).toContain("dataAction: 'alerts-retry'");
  });

  it('D-01..D-15 contract sweep: one sync-status chip, no competing conn-presence status, no raw transfer codes', () => {
    // D-01/D-04: the D-01 ball-chip is the single user-facing sync-status
    // indicator (one per owner card and one per remote card); conn-presence
    // status vocabulary is retired module-wide, not just in one branch.
    const chipCalls = projectsDashboard.match(/projectSyncChipHtml\(/g) || [];
    // 25.6-08: the 4th call is ownerProjectSyncChipHtml — the expanded tab card
    // reuses the same canonical chip builder (D-01 single chip source).
    expect(chipCalls.length, 'D-01: chip markup must be wired to both owner and remote cards').toBe(4);
    expect(uiMiscActions).not.toContain("t('server.reachable')");
    expect(uiMiscActions).not.toContain("t('server.no_signal')");
    expect(uiMiscActions).not.toContain("t('server.never')");
    expect(uiMiscActions).not.toContain('conn-presence--ok');
    expect(uiMiscActions).not.toContain('conn-presence--quiet');
    expect(uiMiscActions).not.toContain('conn-presence--none');
    // D-04: revoked and stale concrete presence resolve to muted offline,
    // never up_to_date; missing last_seen_at cannot flip offline.
    expect(resolverBody()).toContain("if (revoked || offline) return { key: 'offline', tone: 'muted' }");
    expect(projectsDashboard).toContain('const offline = revoked || offlineByPresence');
    expect(projectsDashboard).not.toContain('offline = !hasLastSeen');
    // D-05/D-07/D-10/D-11/D-12 inherited from Plan 01 remain intact.
    expect(alertsView).toContain('renderEmptyState(');
    expect(transferPanel).toContain('export function transferStatusLabel(');
    expect(transferPanel).not.toContain("neutral: 'sin estado'");
    expect(transferPanelActions).toContain('transferStatusLabel(');
    expect(ruleBodies(css, '.transfer-panel').map(flat).join('\n')).toMatch(/backdrop-filter:\s*blur\(10px\)/);
  });

  it('25.4 review CR-01/02/03: native ESM imports unique, probes ignored, resolvedStatus read', () => {
    const i18nImports = transferPanelActions.match(/^import\s*\{[^}]*\}\s*from\s*'\.\.\/\.\.\/lib\/i18n\.js';/gm) || [];
    expect(i18nImports.length, 'CR-01: duplicate ESM import of i18n bindings breaks native module load').toBe(1);
    const fnStart = projectsDashboard.indexOf('function resolveProjectTransferEvidence(');
    expect(fnStart).toBeGreaterThan(-1);
    const fnEnd = projectsDashboard.indexOf('\n}', fnStart);
    const body = projectsDashboard.slice(fnStart, fnEnd + 2);
    expect(body, 'CR-02: boot/reseed status probes must not paint Sincronizando').toContain('const isProbe =');
    expect(body).toContain('if (isProbe) continue;');
    expect(body, 'CR-03: settled conclusions live in resolvedStatus').toContain('row.resolvedStatus || row.status');
    expect(body).toContain('const isFailed = TRANSFER_ERROR_STATUSES.has(status)');
  });
});
