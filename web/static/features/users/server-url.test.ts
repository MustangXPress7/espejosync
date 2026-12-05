/**
 * 23.17.1-11 (WR-04, D-25/F1, T-23.17.1-26): el `server_url` que llega en un
 * enlace compartido se renderiza inerte en el modal y los esquemas no
 * http/https se rechazan antes de persistir el contacto.
 *
 * Módulo puro bajo test: importa la fuente directamente (misma forma que
 * contact-name.test.ts), sin reconstruir dist.
 */

import { describe, it, expect } from 'vitest';
import { safeServerUrl, serverOptionHtml } from './server-url.js';

describe('server-url helper (WR-04)', () => {
	it('renderiza markup inerte cuando server_url trae una inyección', () => {
		const html = serverOptionHtml({
			id: 7,
			display_name: 'Servidor',
			server_url: 'http://host/x"><img src=x onerror=alert(1)>',
		});
		expect(html).not.toContain('<img');
		expect(html).toContain('&lt;img');
		expect(html).toContain('&quot;');
		expect(html).toContain('&gt;');
	});

	it('rechaza esquemas distintos de http/https y markup suelto', () => {
		expect(safeServerUrl('javascript:alert(1)')).toBe('');
		expect(safeServerUrl('data:text/html,<script>alert(1)</script>')).toBe('');
		expect(safeServerUrl('file:///etc/passwd')).toBe('');
		expect(safeServerUrl('/ruta/relativa')).toBe('');
		expect(safeServerUrl('<img src=x onerror=alert(1)>')).toBe('');
	});

	it('conserva la URL http válida y escapa el display name con <', () => {
		const url = 'http://host:9091/ruta';
		expect(safeServerUrl('  ' + url + '  ')).toBe(url);
		const html = serverOptionHtml({ id: 7, display_name: 'Servidor <principal>', server_url: url });
		expect(html).toContain(url);
		expect(html).toContain('Servidor &lt;principal&gt;');
		expect(html).not.toContain('<principal>');
	});
});
