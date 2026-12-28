import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const css = readFileSync(resolve(here, 'style.css'), 'utf8');
const index = readFileSync(resolve(here, '../index.html'), 'utf8');
const conexion = readFileSync(resolve(here, 'views/conexion.html'), 'utf8');
const dashboard = readFileSync(resolve(here, 'views/dashboard.html'), 'utf8');
const serverShare = readFileSync(resolve(here, 'features/server/server-share.js'), 'utf8');
const syncActions = readFileSync(resolve(here, 'features/sync/sync-actions.js'), 'utf8');
const projectsDashboard = readFileSync(resolve(here, 'features/projects/projects-dashboard.js'), 'utf8');
const serverDashboard = readFileSync(resolve(here, 'features/server/server-dashboard.js'), 'utf8');
const cardInvite = readFileSync(resolve(here, 'features/users/card-invite.js'), 'utf8');
const shareCard = readFileSync(resolve(here, 'features/network/share-card.js'), 'utf8');
const renderHelpers = readFileSync(resolve(here, 'ui/render-helpers.js'), 'utf8');

function ruleBodies(source: string, selector: string): string[] {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const re = new RegExp('(^|\\n)[ \\t]*' + escaped + '[ \\t]*\\{([^}]*)\\}', 'gm');
  const bodies: string[] = [];
  let match: RegExpExecArray | null;
  while ((match = re.exec(source)) !== null) bodies.push(match[2]);
  return bodies;
}

function flat(body: string): string {
  return body.replace(/\s+/g, ' ').trim();
}

describe('forms-controls gate (25.3 D-01..D-08,D-16,D-17,D-02)', () => {
  it('D-01/D-03: form-group base covers textarea and defines hint/error slots', () => {
    expect(css).toMatch(/\.form-group\s+input\s*,[\s\S]*?\.form-group\s+textarea\s*\{/);
    expect(css).toMatch(/\.form-group\s+\.form-hint\s*\{/);
    expect(css).toMatch(/\.form-group\s+\.form-error\s*\{/);
  });

  it('D-05: plain :focus does not suppress keyboard ring and focus-visible covers input/select/textarea', () => {
    // Must not have the old suppression block as the active pattern.
    expect(css).not.toMatch(/\.form-group\s+input:focus\s*,\s*\n?\s*\.form-group\s+select:focus\s*\{[^}]*outline:\s*none\s*;?/);
    expect(css).toMatch(/\.form-group\s+input:focus-visible[\s\S]*?\.form-group\s+textarea:focus-visible/);
    // focus-visible must declare an accent outline (visible ring)
    const fv = flat(css.match(/\.form-group\s+input:focus-visible[\s\S]*?\{([^}]*)\}/)?.[1] ?? '');
    expect(fv).toContain('outline');
    expect(fv).toContain('var(--accent)');
  });

  it('D-03/D-07: disabled and readonly states are styled for form-group controls', () => {
    expect(css).toMatch(/\.form-group\s+input:disabled\s*,/);
    expect(css).toMatch(/\.form-group\s+textarea:disabled/);
    expect(css).toMatch(/\.form-group\s+input\[readonly\]/);
    expect(css).toMatch(/\.form-group\s+textarea\[readonly\]/);
  });

  it('D-02 tracer: named DID/server-link controls keep ids and drop ad-hoc utility class pattern', () => {
    // 25.5-02 (D-25.5-09): single surviving token input is identity-token in account window.
    expect(index).toContain('id="identity-token"');
    expect(index).toContain('id="add-contact-did"');
    expect(index).toContain('id="add-server-link"');
    // Global absence of the exact utility pattern (migrated in Task 1 tracer).
    expect(index).not.toContain('class="w-full px-3 py-2 rounded border bg-bg font-mono text-xs"');
  });

  it('D-16 tracer: opt-in share labels use canonical setup-option check-row class', () => {
    // server-share-optin label
    expect(index).toMatch(/<label[^>]*class="setup-option"[^>]*>[\s\S]*?id="server-share-optin"/);
    // contact-share-optin label
    expect(index).toMatch(/<label[^>]*class="setup-option"[^>]*>[\s\S]*?id="contact-share-optin"/);
  });

  it('D-08/D-05 wiring: real validation fields keep aria-describedby to their error slots', () => {
    expect(index).toMatch(/id="add-contact-did"[^>]*aria-describedby="add-contact-did-error"/);
    // Real existing error slot id is add-server-error (not add-server-link-error).
    expect(index).toMatch(/id="add-server-link"[^>]*aria-describedby="add-server-error"/);
    expect(index).toContain('id="add-contact-did-error"');
    expect(index).toContain('id="add-server-error"');
  });

  it('D-17 presence smoke: toggle/checkbox controls keep ids and data-action wiring', () => {
    expect(conexion).toContain('id="autostart-toggle"');
    expect(conexion).toContain('data-action="act_autostart_toggle"');
    expect(conexion).toContain('id="server-mode-toggle"');
    expect(dashboard).toContain('id="sync-toast-silenced-toggle"');
    expect(dashboard).toContain('data-action="act_22"');
  });

  it('D-02/D-17 migrated view/js cases: utility form patterns removed and system classes wired', () => {
    // conexion.html: net-tailcat-addr utility form pattern removed
    const tailcatInput = conexion.match(/<input[^>]*id="net-tailcat-addr"[^>]*>/)?.[0] ?? '';
    expect(tailcatInput, 'net-tailcat-addr input missing').not.toBe('');
    expect(tailcatInput).not.toContain('px-2 py-1 rounded border bg-bg font-mono text-xs');
    // 25.5-04 (D-25.5-06): data-folder-path moved into conexion reusing its existing
    // class verbatim; the global absence assertion above was narrowed to net-tailcat-addr.
    expect(conexion).toContain('id="net-tailcat-addr"');
    expect(conexion).toContain('data-action="act_27"');
    expect(conexion).toContain('data-action="act_28"');
    // server-mode-toggle label uses setup-option
    expect(conexion).toMatch(/<label[^>]*class="setup-option"[^>]*>[\s\S]*?id="server-mode-toggle"/);
    // autostart keeps structure/wiring
    expect(conexion).toContain('aria-describedby="autostart-hint"');

    // dashboard toggle uses setup-option
    expect(dashboard).toMatch(/<label[^>]*class="setup-option"[^>]*>[\s\S]*?id="sync-toast-silenced-toggle"/);

    // server-share.js: select no longer uses w-full utility class
    expect(serverShare).not.toContain('class="w-full"');
    expect(serverShare).toContain('id="send-to-server-select"');
    expect(serverShare).toContain('data-action="server-share-confirm"');

    // sync-actions.js: owner merge textarea uses system class and keeps ids/aria
    expect(syncActions).toContain('owner-merge-${changeId}');
    expect(syncActions).toContain('aria-label="Contenido fusionado"');
    expect(syncActions).toMatch(/owner-merge-\$\{changeId\}[\s\S]*?class="[^"]*\bform-control\b[^"]*"/);
    // no reliance on inline width:100% style block for the textarea
    expect(syncActions).not.toMatch(/owner-merge-\$\{changeId\}[\s\S]*?style="width:100%/);
  });

  it('D-09/D-10/D-12/D-13: canonical button contract, disabled/loading/icon-hit-area, no back/logout ghosts', () => {
    expect(css).toMatch(/\.btn:disabled\s*,\s*\.btn\[aria-disabled="true"\]/);
    expect(css).toMatch(/\.btn\.is-loading\s*\{/);
    expect(css).toMatch(/\.btn\.btn-icon\s*,\s*\.btn-icon\s*\{/);
    // icon-only hit area >= touch-min token
    expect(css).toMatch(/\.btn\.btn-icon[\s\S]*?min-width:\s*var\(--touch-min\)/);
    expect(css).toMatch(/\.btn\.dash-icon-btn\s*,\s*\n?\.dash-icon-btn\s*\{[\s\S]*?min-height:\s*var\(--touch-min\)/);
    // no legacy named variants
    expect(css).not.toContain('.btn-back {');
    expect(css).not.toContain('.btn-logout {');
    // focus-visible remains declared for .btn
    expect(css).toMatch(/\.btn:focus-visible/);
  });

  it('D-09/D-10/D-11: legacy btn variants fused out; icon-only controls migrated to btn-icon + SVG', () => {
    expect(index).not.toContain('btn-ghost');
    expect(syncActions).not.toContain('btn-ghost');
    expect(projectsDashboard).not.toContain('btn-outline');
    expect(projectsDashboard).not.toContain('btn-success');
    expect(serverDashboard).not.toContain('btn-outline');
    expect(renderHelpers).not.toContain('btn-outline');
    expect(renderHelpers).toContain("'btn btn-secondary'");
    expect(css).not.toContain('.btn-ghost');
    expect(css).not.toContain('.btn-outline');
    expect(css).not.toContain('.btn-success');

    // alerts/pending close buttons are icon-only with btn-icon
    expect(index).toMatch(/class="btn btn-secondary btn-icon"[^>]*data-action="act_124"/);
    expect(index).toMatch(/class="btn btn-secondary btn-icon"[^>]*data-action="act_127"/);

    // all four reveal buttons migrated, keep a11y attrs
    // 25.5-02 (D-25.5-09): profile-identity-token removed; identity-token is the single survivor.
    for (const target of ['identity-token', 'server-share-link', 'contact-share-link', 'invite-link-url']) {
      const block = index.match(new RegExp(`<button[^>]*data-reveal-target="${target}"[^>]*>[\\s\\S]*?<\\/button>`));
      expect(block, `reveal ${target}`).toBeTruthy();
      const btn = block![0];
      expect(btn).toContain('btn-icon');
      expect(btn).toContain('aria-label="Ver"');
      expect(btn).toContain('title="Ver"');
      expect(btn).toContain('data-i18n-aria-label="common.view"');
      expect(btn).toContain('data-i18n-title="common.view"');
      expect(btn).toContain('aria-pressed="false"');
      expect(btn).toContain('aria-hidden="true"');
      expect(btn).toContain('<svg');
    }

    // icon-only migrated templates carry SVG + aria-hidden
    expect(projectsDashboard).toContain('btn-icon dash-icon-btn');
    expect(projectsDashboard).toContain('data-action="projects-force-sync"');
    expect(projectsDashboard).toContain('data-action="projects-lock"');
    expect(projectsDashboard).toContain('role="switch"');
    expect(projectsDashboard).toContain('dash-host-server');
    expect(projectsDashboard).toMatch(/dash-icon-btn[\s\S]*?<svg[^>]*aria-hidden="true"/);

    // preserved data-action/testids/roles
    expect(shareCard).toContain('data-testid="accept-share-btn"');
    expect(shareCard).toContain('data-testid="reject-share-btn"');
    expect(syncActions).toContain('data-action="sync-conflict-close"');
    expect(syncActions).toContain('data-action="cancel"');
    expect(serverDashboard).toContain('contact-logs-btn');
    expect(cardInvite).toContain('data-action="invite-general"');

    // migrated icon-only templates use SVG icons (no legacy emoji glyph icons)
    expect(serverDashboard).not.toMatch(/dash-icon-btn"[^>]*>[^<]*[\u{1F4E4}\u{1F4C1}\u{1F512}\u{1F4CB}\u{1F5D1}\u21BB]/u);
    expect(cardInvite).not.toMatch(/dash-icon-btn"[^>]*>[^<]*[\u2709\u{1F4E9}]/u);
    expect(shareCard).not.toMatch(/dash-icon-btn"[^>]*>[^<]*[\u2713\u2717\u2715]/u);
  });

  it('D-14/D-15: chip base unified, persistent coupling preserved, transfer/ball semantics preserved', () => {
    expect(css).toMatch(/\.persistent-kind-chip:focus-visible\s*\{/);
    expect(css).toContain('.ball-chip');
    expect(css).toContain('.ball-chip--envio');
    expect(css).toContain('.ball-chip--proceso');
    expect(css).toContain('.ball-chip--reenviado');
    expect(css).toContain('.ball-chip--decision');
    expect(css).toContain('.transfer-pill');
    expect(index).toContain('persistent-kind-chip');
    expect(index).toContain('aria-pressed="true"');
    expect(index).toContain('data-kind="persistent"');
    expect(projectsDashboard).toContain("querySelectorAll('.persistent-kind-chip')");
    expect(projectsDashboard).toContain("closest('.persistent-kind-chip')");
  });

  it('D-25.5-08: internal keys never rendered as form controls in index/conexion', () => {
    const internalKeys = [
      'master_password_hash',
      'operator_user_id',
      'identity_private_key',
      'identity_user_id',
      'instance_id',
      'hosted_owner_did',
      'ca_key_path',
      'ca_cert_path',
      'firewall_setup_result',
    ];
    for (const key of internalKeys) {
      const nameAttr = new RegExp('\\b(?:name|id)=["\']' + key + '["\']');
      expect(index).not.toMatch(nameAttr);
      expect(conexion).not.toMatch(nameAttr);
    }
  });

  it('D-25.5-07: forbidden transport/tunnel selector names absent in conexion', () => {
    const forbidden = ['transport_mode', 'network_mode', 'tunnel_mode', 'frps_enabled', 'tunnel_provider', 'relay_enabled'];
    for (const name of forbidden) {
      const nameAttr = new RegExp('\\bname=["\']' + name + '["\']');
      expect(conexion).not.toMatch(nameAttr);
    }
  });
});
