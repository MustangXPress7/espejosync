import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(resolve(here, '../../../index.html'), 'utf8');
const css = readFileSync(resolve(here, '../../style.css'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');
const appModals = readFileSync(resolve(here, './app-modals.js'), 'utf8');
const transferActions = readFileSync(resolve(here, '../sync/transfer-panel-actions.js'), 'utf8');
const uiMisc = readFileSync(resolve(here, './ui-misc-actions.js'), 'utf8');

function extractTagById(source, id) {
  const re = new RegExp('<button[^>]*id="' + id + '"[\\s\\S]*?<\\/button>', 'i');
  return source.match(re)?.[0] ?? '';
}

describe('25.6 topbar icon+badge actions (P-03: btn-alertas, btn-transferencias, btn-pendientes)', () => {
  it('keeps the 3 action buttons with stable ids/data-actions and accessible names', () => {
    const alertas = extractTagById(html, 'btn-alertas');
    const transfer = extractTagById(html, 'btn-transferencias');
    const pending = extractTagById(html, 'btn-pendientes');

    expect(alertas).toContain('data-action="act_11"');
    expect(transfer).toContain('data-action="act_137"');
    expect(pending).toContain('data-action="act_12"');

    for (const tag of [alertas, transfer, pending]) {
      expect(tag).toMatch(/aria-label=|data-i18n-aria-label=|data-i18n-title=|title=/);
      expect(tag).toMatch(/<svg[\s\S]*class="tab-action-icon"[\s\S]*>|<span[^>]*class="tab-action-icon"/);
      expect(tag).toContain('tab-badge');
    }
  });

  it('keeps transfer detail panel and compat label node (D-25.6-05)', () => {
    expect(html).toContain('id="transfer-topbar-label"');
    expect(html).toContain('id="transfer-panel-detail"');
    expect(extractTagById(html, 'btn-transferencias')).toContain('aria-controls="transfer-panel-detail"');
  });

  it('hides action labels globally for the 3 topbar buttons (icon+badge only)', () => {
    expect(css).toMatch(/#btn-alertas\s+\.tab-action-label[\s\S]*#btn-transferencias\s+\.tab-action-label[\s\S]*#btn-pendientes\s+\.tab-action-label/);
    expect(css).toMatch(/#btn-alertas\s+\.tab-action-label[\s\S]*position:\s*absolute\s*!important/);
    // The >=769px .tab-action-label restore must never override the 3 ID-scoped hides.
    expect(css).not.toMatch(/@media \(min-width:\s*769px\)[\s\S]*?#btn-alertas\s+\.tab-action-label[\s\S]*position:\s*static/);
    for (const id of ['btn-alertas', 'btn-transferencias', 'btn-pendientes']) {
      const tag = extractTagById(html, id);
      expect(tag, `${id} keeps aria-label`).toMatch(/aria-label="[^"]+"|data-i18n-aria-label="[^"]+"/);
      expect(tag, `${id} keeps title`).toMatch(/title="[^"]+"|data-i18n-title="[^"]+"/);
      expect(tag, `${id} keeps visually-hidden label node`).toContain('tab-action-label');
    }
  });

  it('compacts the 3 topbar actions while keeping a 44px touch target at all widths (25.6-09)', () => {
    const scoped = css.match(/#btn-alertas,\s*\n#btn-transferencias,\s*\n#btn-pendientes\s*\{[^}]+\}/)?.[0] ?? '';
    expect(scoped).toMatch(/width:\s*var\(--touch-min\)/);
    expect(scoped).toMatch(/height:\s*var\(--touch-min\)/);
    expect(scoped).toMatch(/min-width:\s*var\(--touch-min\)/);
    expect(scoped).toMatch(/min-height:\s*var\(--touch-min\)/);
    expect(scoped).toMatch(/padding:\s*0/);

    expect(css).toMatch(/#btn-alertas::before,[\s\S]*inset:\s*var\(--space-2\)/);
    expect(css).toMatch(/#btn-alertas \.tab-action-icon,[\s\S]*width:\s*var\(--space-4\)/);
    expect(css).toMatch(/#btn-alertas \.tab-badge,[\s\S]*position:\s*absolute/);
    expect(css).toContain('#btn-transferencias.has-active-transfer::before');
  });

  it('uses discreet tokenized headers with a single close X in alerts/pending and a compact transfer header', () => {
    function dialogBlock(id) {
      const start = html.indexOf(`id="${id}"`);
      expect(start, `${id} present`).toBeGreaterThan(-1);
      const open = html.lastIndexOf('<dialog', start);
      const end = html.indexOf('</dialog>', start);
      return html.slice(open, end + '</dialog>'.length);
    }
    for (const [id, action] of [['alerts-panel-modal', 'act_124'], ['pending-panel-modal', 'act_127']]) {
      const block = dialogBlock(id);
      expect(block, `${id} header`).toContain('alerts-panel-header modal-header');
      expect(block, `${id} single close action`).toContain(`data-action="${action}"`);
      expect((block.match(new RegExp(`data-action="${action}"`, 'g')) || []).length, `${id} close controls`).toBeGreaterThanOrEqual(1);
      const header = block.slice(block.indexOf('alerts-panel-header'), block.indexOf('</div>', block.indexOf('alerts-panel-header')));
      expect((header.match(/<button/g) || []).length, `${id} one close button in header`).toBe(1);
      expect(header).toContain('class="btn btn-secondary btn-icon"');
      expect(header).toMatch(/<svg[^>]*width="24"[^>]*stroke-width="1\.5"[^>]*stroke-linecap="round"/);
    }
    expect(css).toMatch(/\.alerts-panel-header\.modal-header\s*\{[\s\S]*background:\s*color-mix\(in srgb,\s*var\(--surface\)/);
    expect(css).toMatch(/\.alerts-panel-header h3\s*\{[\s\S]*font-size:\s*var\(--fs-base\)[\s\S]*color:\s*var\(--text-secondary\)/);
    expect(css).toMatch(/\.alerts-panel-header \.btn-icon\s*\{[\s\S]*background:\s*transparent/);

    const transferDetail = html.slice(html.indexOf('id="transfer-panel-detail"'));
    expect(transferDetail.slice(0, 320)).toContain('class="transfer-panel-header"');
    expect(transferDetail.slice(0, 320)).toContain('data-i18n="transfer.transfers"');
    expect(css).toMatch(/\.transfer-panel-title\s*\{[\s\S]*font-size:\s*var\(--fs-base\)[\s\S]*color:\s*var\(--text-secondary\)/);
  });

  it('keeps transfer topbar accessible status updates in JS', () => {
    expect(transferActions).toContain("setAttribute('aria-label'");
    expect(transferActions).toContain('btn-transferencias');
  });
});

describe('25.6 unified account menu (P-08: act_0, act_1, act_2)', () => {
  it('uses a unified account trigger with act_0 and generic SVG icon (no initials)', () => {
    const trigger = extractTagById(html, 'mobile-user-trigger');
    expect(trigger).toContain('data-action="act_0"');
    expect(trigger).toMatch(/data-i18n-aria-label="nav.account_menu"|aria-label="[^"]+"/);
    expect(trigger).toMatch(/<svg[\s\S]*stroke="currentColor"[\s\S]*>/);

    // no avatar-initial "?" text nodes on account trigger/menu avatars
    expect(html).not.toMatch(/id="user-avatar"[^>]*>\s*\?\s*</);
    expect(html).not.toMatch(/id="mobile-user-avatar"[^>]*>\s*\?\s*</);
    expect(html).not.toMatch(/id="mobile-user-menu-avatar"[^>]*>\s*\?\s*</);
  });

  it('exposes Perfil (act_1) and Cerrar sesi?n (act_2) in the same menu', () => {
    expect(html).toContain('data-action="act_1"');
    expect(html).toContain('data-action="act_2"');
    expect(html).toContain('data-i18n="nav.profile"');
    expect(html).toContain('data-i18n="nav.logout"');
    expect(html).toContain('id="mobile-user-menu"');
  });

  it('does not keep a separate desktop topbar-user act_14 primary trigger', () => {
    expect(html).not.toMatch(/class="topbar-user"[^>]*data-action="act_14"|data-action="act_14"[^>]*class="topbar-user"/);
  });

  it('maps act_14 as compatibility alias to toggleMobileUserMenu (no direct profile-only path)', () => {
    expect(uiMisc).toMatch(/\['act_14'\s*,\s*\(\)\s*=>\s*toggleMobileUserMenu\(\)\s*\]/);
  });

  it('does not copy initials into avatar in toggleMobileUserMenu', () => {
    expect(appModals).not.toMatch(/mobile-user-menu-avatar'\)\.textContent\s*=\s*avatar\.textContent/);
    expect(appModals).toContain('toggleMobileUserMenu');
  });
});

describe('25.6 i18n/accessibility parity', () => {
  it('defines nav.account_menu for ES and EN', () => {
    const esIdx = i18n.indexOf("'nav.account_menu': 'Menú de cuenta'");
    const enIdx = i18n.indexOf("'nav.account_menu': 'Account menu'");
    expect(esIdx).toBeGreaterThan(-1);
    expect(enIdx).toBeGreaterThan(-1);
    expect(esIdx).toBeLessThan(enIdx);
  });

  it('keeps required nav/transfer labels', () => {
    expect(i18n).toContain('"nav.profile"');
    expect(i18n).toContain('"nav.logout"');
    expect(i18n).toContain("'nav.alerts'");
    expect(i18n).toContain("'nav.pending'");
    expect(i18n).toContain('transfer.transfers');
    expect(i18n).toContain('transfer.show_transfer_details');
    expect(i18n).toContain('transfer.hide_transfer_details');
  });
});
