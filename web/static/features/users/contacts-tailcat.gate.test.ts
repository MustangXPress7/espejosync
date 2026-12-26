import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const contacts = readFileSync(resolve(here, './users-contacts.js'), 'utf8');
const dashboard = readFileSync(resolve(here, '../projects/projects-dashboard.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../../lib/i18n.js'), 'utf8');

describe('25.6 contacts tailcat hidden+copy+reveal (P-10)', () => {
  it('renders Tailcat controls and does not expose full address as default visible text', () => {
    expect(contacts).toContain('contacts-copy-tailcat');
    expect(contacts).toContain('contacts-toggle-tailcat');
    expect(contacts).toContain('users.tailcat_configured');

    // Full address must not be rendered as default visible text content.
    expect(contacts).not.toContain('>${escapeHtml(contact.tailcat_addr)}</code>');
    expect(contacts).not.toContain('>${escapeHtml(shortContactURL(contact.tailcat_addr))}</code>');

    // Copy must use the full address from data attribute / contact value.
    expect(contacts).toMatch(/data-tailcat-addr/);
    expect(contacts).toMatch(/copyToClipboard\(/);
  });

  it('binds Tailcat row actions (copy + reveal toggle) with i18n labels', () => {
    expect(contacts).toMatch(/export function bindTailcatRowActions\s*\(/);
    expect(contacts).toContain("querySelectorAll('[data-action=\"contacts-copy-tailcat\"]')");
    expect(contacts).toContain("querySelectorAll('[data-action=\"contacts-toggle-tailcat\"]')");
    expect(contacts).toContain('users.tailcat_copied');
    expect(contacts).toContain('users.tailcat_copy_failed');
    expect(contacts).toContain('users.tailcat_reveal');
    expect(contacts).toContain('users.tailcat_hide');
  });

  it('wires bindTailcatRowActions at the contact-hub bind site after renderContactHub output', () => {
    expect(dashboard).toMatch(/import\s*\{[\s\S]*bindTailcatRowActions[\s\S]*\}\s*from\s*['"]\.\.\/users\/users-contacts\.js['"]/);
    // bind must happen in the card bind block after contact hub render/bind context.
    expect(dashboard).toMatch(/renderContactHub\([\s\S]*bindLeaveSharedProjectButtons[\s\S]*bindTailcatRowActions\(|bindLeaveSharedProjectButtons[\s\S]*bindTailcatRowActions\(/);
  });

  it('defines required i18n keys (ES + EN)', () => {
    for (const key of [
      'users.tailcat_configured',
      'users.tailcat_reveal',
      'users.tailcat_hide',
      'users.tailcat_copied',
      'users.tailcat_copy_failed',
    ]) {
      const first = i18n.indexOf("'" + key + "'");
      const last = i18n.lastIndexOf("'" + key + "'");
      expect(first, key + ' missing').toBeGreaterThan(-1);
      expect(last, key + ' missing EN').toBeGreaterThan(first);
    }
  });
});
