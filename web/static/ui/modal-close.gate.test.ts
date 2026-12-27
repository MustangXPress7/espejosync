import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(resolve(here, '../../index.html'), 'utf8');
const css = readFileSync(resolve(here, '../style.css'), 'utf8');
const modalJs = readFileSync(resolve(here, './modal.js'), 'utf8');
const i18n = readFileSync(resolve(here, '../lib/i18n.js'), 'utf8');
const appTabsJs = readFileSync(resolve(here, '../features/ui/app-tabs.js'), 'utf8');

function blockById(source, id, window = 2500) {
  const idx = source.indexOf(`id="${id}"`);
  if (idx < 0) return '';
  const start = Math.max(0, source.lastIndexOf('<div class="modal"', idx));
  return source.slice(start, Math.min(source.length, idx + window));
}

function dialogBlockById(source, id, window = 2500) {
  const idx = source.indexOf(`id="${id}"`);
  if (idx < 0) return '';
  const start = Math.max(0, source.lastIndexOf('<dialog', idx));
  const end = source.indexOf('</dialog>', idx);
  return source.slice(start, end > start ? end + '</dialog>'.length : Math.min(source.length, idx + window));
}

describe('25.6 modal close normalization (P-09)', () => {
  it('dynamic modal close uses common.close for aria-label and title and renders SVG X icon', () => {
    expect(modalJs).toContain("aria-label=\"${escapeHtml(t('common.close'))}\"");
    expect(modalJs).toContain("title=\"${escapeHtml(t('common.close'))}\"");
    expect(modalJs).toMatch(/class="modal-close"[\s\S]*<svg[\s\S]*stroke="currentColor"[\s\S]*stroke-width="1.5"[\s\S]*stroke-linecap="round"/);
    expect(modalJs).toContain('aria-hidden="true"');
  });

  it('audited static modals expose top-right X close controls with existing close actions', () => {
    const cases = [
      ['invite-link-modal', 'act_98'],
      ['persistent-modal', 'act_106'],
      ['exclusions-modal', 'act_107'],
      ['trash-modal', 'act_108'],
      ['copies-panel-modal', 'act_109'],
      ['relocate-modal', 'act_110'],
      ['network-status-modal', 'act_123'],
    ];
    for (const [id, action] of cases) {
      const block = id === 'copies-panel-modal' ? dialogBlockById(html, id) : blockById(html, id);
      expect(block, `${id} block missing`).not.toBe('');
      expect(block, `${id} action`).toContain(`data-action="${action}"`);
      expect(block, `${id} modal-close`).toMatch(/class="[^"]*modal-close[^"]*"/);
      expect(block, `${id} aria`).toMatch(/aria-label="Cerrar"|data-i18n-aria-label="common.close"/);
      expect(block, `${id} title`).toMatch(/title="Cerrar"|data-i18n-title="common.close"/);
      expect(block, `${id} svg`).toContain('<svg');
    }
  });

  it('changes-modal close keeps id and act_132 as icon-only X control', () => {
    const idx = html.indexOf('id="changes-modal-close"');
    expect(idx).toBeGreaterThan(-1);
    const block = html.slice(Math.max(0, idx - 120), idx + 320);
    expect(block).toContain('id="changes-modal-close"');
    expect(block).toContain('data-action="act_132"');
    expect(block).toMatch(/class="[^"]*modal-close[^"]*"/);
    expect(block).toContain('<svg');
    expect(block).not.toMatch(/>\s*Cerrar\s*<\/button>/);
  });

  it('removes redundant footer-only Cerrar buttons for audited close actions', () => {
    for (const action of ['act_98', 'act_106', 'act_107', 'act_108', 'act_109', 'act_123']) {
      const textClose = new RegExp(`<button[^>]*data-action="${action}"[^>]*>\\s*Cerrar\\s*<\\/button>`);
      expect(html, `redundant text close ${action}`).not.toMatch(textClose);
    }
  });

  it('keeps real action footers and non-close controls intact', () => {
    expect(html).toContain('data-action="act_99"'); // copy invite link
    expect(html).toContain('data-action="act_105"'); // persistent mark
    expect(html).toContain('data-action="act_120"'); // net refresh
    expect(html).toContain('data-action="act_121"'); // net disconnect
    expect(html).toContain('data-action="act_111"'); // relocate continue
    const relocate = blockById(html, 'relocate-modal');
    expect(relocate).toContain('data-action="act_110"');
    expect(relocate).toContain('Cancelar');
  });

  it('alerts and pending panel close buttons keep title/aria-label i18n hooks', () => {
    const alerts = dialogBlockById(html, 'alerts-panel-modal');
    const pending = dialogBlockById(html, 'pending-panel-modal');
    expect(alerts).toContain('data-action="act_124"');
    expect(alerts).toMatch(/data-i18n-title="common.close"|title="Cerrar"/);
    expect(pending).toContain('data-action="act_127"');
    expect(pending).toMatch(/data-i18n-title="common.close"|title="Cerrar"/);
  });

  it('project-rules-modal dynamic close uses icon-only X with preserved data-action', () => {
    const idx = appTabsJs.indexOf("id = 'project-rules-modal'");
    expect(idx).toBeGreaterThan(-1);
    const block = appTabsJs.slice(idx, idx + 1200);
    expect(block).toContain('data-action="project-rules-close"');
    expect(block).toMatch(/class="[^"]*modal-close[^"]*"/);
    expect(block).toContain("t('common.close')");
    expect(block).toContain('<svg');
    expect(block).not.toMatch(/>\s*Cerrar\s*<\/button>/);
  });

  it('defines modal-close style with tokenized hit area and no backdrop-filter', () => {
    expect(css).toMatch(/\.modal-close\s*\{[\s\S]*min-width:\s*var\(--touch-min\)[\s\S]*min-height:\s*var\(--touch-min\)/);
    expect(css).toMatch(/\.modal-close\s*\{[\s\S]*color:\s*var\(--text-secondary\)/);
    const closeRule = css.match(/\.modal-close\s*\{[^}]+\}/)?.[0] ?? '';
    expect(closeRule).not.toContain('backdrop-filter');
  });

  it('keeps modal header sticky/tokenized so close control stays reachable (E8)', () => {
    expect(css).toMatch(/\.modal-header\s*\{[\s\S]*position:\s*sticky/);
    expect(css).toMatch(/\.modal-header\s*\{[\s\S]*background:\s*color-mix\(in srgb,\s*var\(--surface\)/);
    const headerRule = css.match(/\.modal-header\s*\{[^}]+\}/)?.[0] ?? '';
    expect(headerRule).not.toContain('backdrop-filter');
  });

  it('keeps common.close i18n key present', () => {
    expect(i18n).toContain('"common.close"');
  });
});
