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

function extractDialogById(source, id) {
  const re = new RegExp('<dialog[^>]*id="' + id + '"[\\s\\S]*?<\\/dialog>', 'i');
  return source.match(re)?.[0] ?? '';
}

/** Bodies of all width-based @media blocks (560/768/769/900), for width-gating checks. */
function widthMediaBlocks(source: string): string[] {
  const blocks: string[] = [];
  const re = /@media\s*\([^)]*(?:min|max)-width\s*:[^)]*\)\s*\{/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(source)) !== null) {
    let depth = 1;
    let i = re.lastIndex;
    while (i < source.length && depth > 0) {
      if (source[i] === '{') depth += 1;
      else if (source[i] === '}') depth -= 1;
      i += 1;
    }
    blocks.push(source.slice(re.lastIndex, i - 1));
    re.lastIndex = i;
  }
  return blocks;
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
    // eb2223f (25.5 polish): #btn-settings joined the same compact chip selector list.
    const scoped = css.match(/#btn-alertas,\s*\n#btn-transferencias,\s*\n#btn-pendientes(?:,\s*\n#btn-settings)?(?:,\s*\n#mobile-user-trigger)?\s*\{[^}]+\}/)?.[0] ?? '';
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
  it('uses a single unified act_0 trigger with a clean generic user icon (no photo/circle/avatar/initials)', () => {
    const trigger = extractTagById(html, 'mobile-user-trigger');
    expect(trigger).toContain('data-action="act_0"');
    expect(trigger).toMatch(/data-i18n-aria-label="nav.account_menu"|aria-label="[^"]+"/);

    const emblem = trigger.match(/<svg[\s\S]*?<\/svg>/)?.[0] ?? '';
    expect(emblem).not.toBe('');
    for (const attr of [
      'width="24"', 'height="24"', 'viewBox="0 0 24 24"', 'fill="none"',
      'stroke="currentColor"', 'stroke-width="1.5"', 'stroke-linecap="round"',
      'stroke-linejoin="round"', 'aria-hidden="true"', 'focusable="false"',
    ]) {
      expect(emblem, `icon ${attr}`).toContain(attr);
    }
    // D-25.6-06/16: clean generic user icon, no photo/circle/avatar slot.
    expect(emblem).not.toContain('<circle');
    expect(html).not.toMatch(/class="[^"]*\buser-avatar\b/);
    expect(html).not.toContain('account-user-icon');
    expect(html).not.toMatch(/id="(?:user-avatar|mobile-user-menu-avatar)"/);
    expect((html.match(/id="mobile-user-trigger"/g) || []).length).toBe(1);
    expect(html).not.toContain('class="topbar-user"');

    const triggerCss = [...css.matchAll(/\.mobile-user-trigger\s*\{([^}]*)\}/g)]
        .map((m) => m[1])
        .find((b) => b.includes('width: var(--touch-min)')) ?? '';
    expect(triggerCss, 'no circular border-radius').not.toMatch(/border-radius:\s*50%/);
    expect(triggerCss, 'no filled avatar background').not.toMatch(/background:\s*var\(--surface\)/);
    expect(triggerCss).toContain('border-radius: var(--radius-md)');
    expect(triggerCss).toContain('background: transparent');
  });

  it('exposes the single Persona account window (D-25.5-09..11): editable name, one token, contact link, logout', () => {
    const menu = extractDialogById(html, 'mobile-user-menu');
    expect(menu).not.toBe('');
    // D-25.5-11: legacy duplicate menu items removed; name is edited in-window.
    expect(menu).not.toContain('data-action="act_140"');
    expect(menu).not.toContain('data-action="act_1"');
    // Editable name + save/cancel (absorbed from deleted #profile-modal).
    expect(menu).toContain('id="account-name"');
    expect(menu).toContain('data-action="act_75"');
    expect(menu).toContain('data-action="act_74"');
    // Exactly one token input (kept id identity-token) + reveal/copy.
    expect(menu).toContain('id="identity-token"');
    expect(menu).toContain('type="password"');
    expect(menu).toContain('readonly');
    expect(menu).toContain('data-reveal-target="identity-token"');
    expect(menu).toContain('data-action="act_133"');
    expect(menu).toContain('aria-pressed="false"');
    expect(menu).toContain('data-action="act_23"');
    // Contact link copy (absorbed from deleted #identity-card).
    // 25.5-07 IN-01: the label asks to copy, so the button uses direct-copy act_93;
    // act_24 (share modal) stays registered in users-actions for share flows.
    expect(menu).toContain('data-action="act_93"');
    // Logout preserved.
    expect(menu).toContain('data-action="act_2"');
    expect(menu).toContain('data-i18n="nav.logout"');
    expect(menu).toContain('id="mobile-user-menu-name"');
    expect((html.match(/id="mobile-user-menu"/g) || []).length).toBe(1);
    expect((html.match(/id="identity-token"/g) || []).length).toBe(1);
    expect((html.match(/data-action="act_2"/g) || []).length).toBe(1);

    // No width-based rule may hide the menu, its options or the trigger.
    // (eb2223f two-column desktop window: the <=640px block only collapses the
    // grid to one column; hiding options at any width stays forbidden.)
    const widthCss = widthMediaBlocks(css).join('\n');
    expect(widthCss, 'no media query hides the account menu or its options').not.toMatch(/\.mobile-user-menu[^{]*\{[^}]*display:\s*none/s);
    expect(widthCss, 'no media query hides the account trigger').not.toMatch(/\.mobile-user-trigger\s*\{[^}]*display:\s*none/s);
  });

  it('keeps act_0/2/3 and converged account entry actions resolvable (INV-13, D-25.5-11)', () => {
    const domActions = readFileSync(resolve(here, '../shell/dom-actions.js'), 'utf8');
    const usersActions = readFileSync(resolve(here, '../users/users-actions.js'), 'utf8');
    const menu = extractDialogById(html, 'mobile-user-menu');

    expect(extractTagById(html, 'mobile-user-trigger')).toContain('data-action="act_0"');
    // 25.6-15: act_3 is the close (X) control inside the centered menu window (overlay div removed, INV-18).
    expect(menu).toContain('data-action="act_3"');
    expect(menu).toMatch(/class="mobile-user-menu-close"[\s\S]*data-action="act_3"|data-action="act_3"[\s\S]*class="mobile-user-menu-close"/);
    expect(domActions).toMatch(/\["act_0"[\s\S]*?toggleMobileUserMenu\(\)/);
    expect(domActions).toMatch(/\["act_3"[\s\S]*?closeMobileUserMenu\(\)/);
    // D-25.5-11: all legacy entry actions converge on openAccountWindow (single window).
    expect(uiMisc).toMatch(/\['act_1'[\s\S]*?openAccountWindow\(\)/);
    expect(uiMisc).toMatch(/\['act_14'[\s\S]*?openAccountWindow\(\)/);
    expect(uiMisc).toMatch(/\['act_140'[\s\S]*?openAccountWindow\(\)/);
    expect(usersActions).toMatch(/\['act_2'\s*,\s*\(\)\s*=>\s*\{\s*lock\(\);\s*closeMobileUserMenu\(\);\s*\}\]/);
    // CR-01 (25.5 review): act_93 must build a fresh link (never the empty
    // share-modal field); the modal's own copy keeps the field via its
    // semantic action. Behavioral coverage lives in users.test.ts.
    expect(usersActions).toMatch(/\['act_93'\s*,\s*\(\)\s*=>\s*copyContactLinkDirect\(\)\s*\]/);
    expect(usersActions).toMatch(/\['contact-share-copy-link'\s*,\s*\(\)\s*=>\s*copyContactLink\(\)\s*\]/);
    expect(html).toContain('id="contact-share-copy" data-action="contact-share-copy-link"');
    // Exactly one account entry point (trigger). No legacy menu-item actions inside the dialog.
    expect((html.match(/data-action="act_140"/g) || []).length).toBe(0);
    expect((html.match(/data-action="act_1"/g) || []).length).toBe(0);
    expect(html).not.toMatch(/class="topbar-user"[^>]*data-action="act_14"|data-action="act_14"[^>]*class="topbar-user"/);
    // Redundant bottom-sheet overlay removed (INV-18); native <dialog> backdrop handles dimming.
    expect(html).not.toContain('id="mobile-user-menu-overlay"');
  });

  it('opens as a centered modal window (not a giant bottom-sheet) with a visible close X (D-25.6-17)', () => {
    const menu = extractDialogById(html, 'mobile-user-menu');
    expect(menu).toContain('mobile-user-menu-header');
    // Close X: icon-only, aria-label Cerrar, act_3 wired.
    expect(menu).toMatch(/<button[^>]*class="mobile-user-menu-close"[^>]*>/);
    expect(menu).toContain('data-i18n-aria-label="common.close"');
    expect(menu).toMatch(/<svg[^>]*width="24"[^>]*stroke-width="1\.5"/);

    // Centered window (small modal), not a bottom-sheet giant panel.
    const menuBlocks = [...css.matchAll(/\.mobile-user-menu\s*\{([^}]*)\}/g)].map(m => m[1]).join('\n');
    expect(menuBlocks).toContain('margin: auto');
    // eb2223f (25.5 polish): wider two-column desktop window; still a bounded
    // centered modal (viewport-relative), never a bottom-sheet/full-width panel.
    expect(menuBlocks).toMatch(/width:\s*min\(720px/);
    expect(menuBlocks).not.toMatch(/bottom:\s*0/);
    expect(menuBlocks).not.toMatch(/transform:\s*translateY/);
    const dialogBlocks = [...css.matchAll(/dialog\.mobile-user-menu\s*\{([^}]*)\}/g)].map(m => m[1]).join('\n');
    expect(dialogBlocks).toContain('margin: auto');
    expect(dialogBlocks).not.toMatch(/max-width:\s*none/);
  });

  it('maps act_14 (settings "Cambiar nombre") to the single account window (no ReferenceError)', () => {
    // D-25.5-11: openAccountWindow is imported; legacy entry converges to it.
    expect(uiMisc).toMatch(/import\s*\{[^}]*openAccountWindow[^}]*\}\s*from\s*['\"]\.\/app-modals\.js['\"]/);
    expect(uiMisc).toMatch(/\['act_14'[\s\S]*?openAccountWindow\(\);/);
  });

  it('maps act_140 (legacy entry) to the single account window', () => {
    expect(uiMisc).toMatch(/\['act_140'[\s\S]*?openAccountWindow\(\);/);
  });

  it('does not copy initials into an avatar in toggleMobileUserMenu', () => {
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

  it('defines nav.change_name for ES and EN', () => {
    expect(i18n).toContain('"nav.change_name": "Cambiar nombre"');
    expect(i18n).toContain('"nav.change_name": "Change name"');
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
