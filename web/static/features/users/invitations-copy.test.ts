// @vitest-environment jsdom
// Nyquist 23.17.1 — behavioral check for the plan 07 truth
// "copyToClipboard es el único copiador y propaga errores" / INV-12.
// Plan 07's static gate only scans app.js and events.ts; this test exercises
// the invitations.js copy surface that the gate never looks at. The built
// bundle is used because the .js source carries TS type annotations.
import { describe, it, expect, vi, beforeEach } from 'vitest';

import { copyInvitationUrl } from '../../dist/features/users/invitations.js';

describe('copy invitation fallback must not claim success without ack (INV-12)', () => {
  const renderer = vi.fn();

  beforeEach(() => {
    renderer.mockClear();
    // 24.14-07: publishToast crosses by document espejo:toast (no window
    // renderer read); this listener stands in for the shell renderer.
    document.addEventListener('espejo:toast', (ev) => {
      const detail = (ev as CustomEvent).detail || {};
      renderer(detail.message, detail.type);
    });
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockRejectedValue(new Error('clipboard denied')) },
    });
    (document as unknown as { execCommand: () => boolean }).execCommand = vi.fn().mockReturnValue(false);
  });

  it('no afirma «Enlace copiado» cuando clipboard y execCommand fallan', async () => {
    await copyInvitationUrl('https://example.invalid/join?token=abc');

    expect(renderer).not.toHaveBeenCalledWith('Enlace copiado al portapapeles', 'success');
  });
});
