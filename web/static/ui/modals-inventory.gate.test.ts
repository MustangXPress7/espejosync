import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

function walk(dir: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir)) {
    const p = join(dir, entry);
    const st = statSync(p);
    if (st.isDirectory()) {
      if (entry === 'dist' || entry === 'node_modules') continue;
      out.push(...walk(p));
    } else {
      out.push(p);
    }
  }
  return out;
}

const root = process.cwd();
const html = readFileSync(join(root, 'web/index.html'), 'utf8');
const jsFiles = walk(join(root, 'web/static')).filter((p) => p.endsWith('.js'));

function read(p: string): string {
  return readFileSync(p, 'utf8');
}

function dialogBlocks(source: string): Array<{ id: string; attrs: string; body: string }> {
  const out: Array<{ id: string; attrs: string; body: string }> = [];
  const re = /<dialog\b([^>]*)>([\s\S]*?)<\/dialog>/g;
  for (let m = re.exec(source); m; m = re.exec(source)) {
    const attrs = m[1] || '';
    const id = (attrs.match(/\bid="([^"]+)"/) || [])[1] || '';
    if (!id) continue;
    out.push({ id, attrs, body: m[2] || '' });
  }
  return out;
}

describe('modals inventory / consistency gate', () => {
  const staticDialogs = dialogBlocks(html);
  const staticIds = new Set(staticDialogs.map((d) => d.id));

  it('lists static modal dialogs (inventory anchor)', () => {
    const modalIds = staticDialogs
      .filter((d) => {
        const cls = (d.attrs.match(/\bclass="([^"]+)"/) || [])[1] || '';
        const classes = cls.split(/\s+/);
        return classes.includes('modal') || classes.includes('alerts-panel') || d.id === 'first-run-wizard';
      })
      .map((d) => d.id)
      .sort();
    // Keep this in sync with docs/internal/MODALS.md when adding/removing modals.
    expect(modalIds).toEqual([
      'accept-share-modal',
      'add-contact-did-modal',
      'add-server-modal',
      'alerts-panel-modal',
      'bulk-edit-modal',
      'changes-modal',
      'conflict-modal',
      'contact-share-modal',
      'copies-panel-modal',
      'create-project-modal',
      'create-user-modal',
      'exclusions-modal',
      'first-run-wizard',
      'invite-link-modal',
      'invite-pick-project-modal',
      'invite-project-modal',
      'join-project-modal',
      'network-status-modal',
      'pending-panel-modal',
      'persistent-modal',
      'relocate-modal',
      'revoke-member-modal',
      'server-share-modal',
      'share-modal',
      'trash-modal',
    ]);
  });

  it('static modal dialogs use dialog.modal (or alerts-panel) containers', () => {
    const allowedExceptions = new Set(['first-run-wizard']); // known non-modal dialog; tracked for consistency cleanup
    for (const d of staticDialogs) {
      if (!d.id.includes('modal') && !allowedExceptions.has(d.id)) continue;
      if (allowedExceptions.has(d.id)) continue;
      const cls = (d.attrs.match(/\bclass="([^"]+)"/) || [])[1] || '';
      const classes = cls.split(/\s+/);
      const ok = classes.includes('modal') || classes.includes('alerts-panel');
      expect(ok, `${d.id} must have class modal/alerts-panel`).toBe(true);
    }
  });

  it('static modal dialogs expose a close affordance', () => {
    const closeRe = /modal-close|data-action="[^"]*(?:close|cancel|dismiss)[^"]*"|btn-close-first-run|data-action="act_(?:55|58|62|72|76|78|81|83|85|86|91|93|94|96|98|100|103|105|107|109|110|120|122|124|127|129|132|136)"/;
    for (const d of staticDialogs) {
      if (!d.id.includes('modal') && d.id !== 'first-run-wizard') continue;
      expect(closeRe.test(d.body), `${d.id} missing close affordance`).toBe(true);
    }
  });

  it('no legacy <div class="modal"> container remains in html/js sources', () => {
    // Match class="modal" or class="modal ..." but NOT modal-content/header/body/footer/actions/close
    const legacy = /<div\s+class="modal(?:\s|")/;
    const offenders: string[] = [];
    for (const line of html.split(/\n/)) {
      if (legacy.test(line) && !/class="modal-(?:content|header|body|footer|actions|close)\b/.test(line)) {
        offenders.push('web/index.html');
        break;
      }
    }
    for (const f of jsFiles) {
      const s = read(f);
      for (const line of s.split(/\n/)) {
        if (legacy.test(line) && !/class="modal-(?:content|header|body|footer|actions|close)\b/.test(line)) {
          offenders.push(relative(root, f).replace(/\\/g, '/'));
          break;
        }
      }
    }
    expect(offenders).toEqual([]);
  });

  it('closeModal/getElementById modal references resolve to known ids', () => {
    const dynamicIds = new Set([
      'project-rules-modal',
      'extension-rules-scan-modal',
      'send-to-server-modal',
      'confirm-dialog',
    ]);
    const refs = new Set<string>();
    for (const f of jsFiles) {
      const s = read(f);
      const re = /closeModal\(\s*['"]([^'"]+)['"]\s*\)|getElementById\(\s*['"]([^'"]*modal[^'"]*)['"]\s*\)/g;
      for (let m = re.exec(s); m; m = re.exec(s)) {
        const id = m[1] || m[2];
        if (!id) continue;
        // Only modal container ids (end with -modal) or known dialog ids.
        if (id.endsWith('-modal') || dynamicIds.has(id) || id === 'confirm-dialog') refs.add(id);
      }
    }
    const missing = [...refs].filter((id) => !staticIds.has(id) && !dynamicIds.has(id)).sort();
    expect(missing).toEqual([]);
  });
});
