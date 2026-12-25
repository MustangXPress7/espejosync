import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { DICTS } from './lib/i18n.js';

const here = dirname(fileURLToPath(import.meta.url));
const read = (name: string) => readFileSync(resolve(here, name), 'utf8');

const css = read('style.css');
const renderHelpers = read('ui/render-helpers.js');
const alertsView = read('features/sync/alerts-view.js');
const uiMiscActions = read('features/ui/ui-misc-actions.js');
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
  });
});
