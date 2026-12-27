/**
 * Phase 23.17.1 plan 01 — single canonical network label (D-08/D-09/D-10).
 *
 * Pins the three published transport labels, proves that active_route is the
 * sole source of label/state/reason, and that the removed DERP/direct deciders
 * cannot come back unnoticed. Zero DOM, zero backend.
 */

import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { networkStatusText, activeRouteView, escapeHtml } from './status.js';

describe('networkStatusText (fallback copy)', () => {
    it('LAN healthy returns Conectado (LAN)', () => {
        expect(networkStatusText('LAN', true)).toBe('Conectado (LAN)');
    });

    it('LAN unhealthy returns Solo LAN (sin IP)', () => {
        expect(networkStatusText('LAN', false)).toBe('Solo LAN (sin IP)');
    });

    it('Tailcat healthy returns Conectado (Tailcat)', () => {
        expect(networkStatusText('Tailcat', true)).toBe('Conectado (Tailcat)');
    });

    it('Tailcat unhealthy returns Tailcat: Reconectando...', () => {
        expect(networkStatusText('Tailcat', false)).toBe('Tailcat: Reconectando...');
    });

    it('Relay healthy returns Conectado (Relay)', () => {
        expect(networkStatusText('Relay', true)).toBe('Conectado (Relay)');
    });

    it('Relay unhealthy returns Relay: Sin conexión', () => {
        expect(networkStatusText('Relay', false)).toBe('Relay: Sin conexión');
    });

    it('DERP and direct cases are gone', () => {
        expect(networkStatusText('DERP', true)).toBe('Desconocido');
        expect(networkStatusText('direct', true)).toBe('Desconocido');
    });

    it('unknown mode returns Desconocido', () => {
        expect(networkStatusText('whatever', true)).toBe('Desconocido');
        expect(networkStatusText(undefined, false)).toBe('Desconocido');
    });
});

describe('activeRouteView (single backend-owned route)', () => {
    it('reads label, state, healthy and reason verbatim from active_route', () => {
        const view = activeRouteView({
            mode: 'LAN',
            active_route: {
                id: 'lan', state: 'up', healthy: true,
                label: 'Conectado (LAN)', reason: 'ruta local disponible', addr: '192.168.1.34:9091',
            },
        });
        expect(view).toEqual({
            id: 'lan', state: 'up', healthy: true,
            label: 'Conectado (LAN)', reason: 'ruta local disponible',
        });
    });

    it('keeps the Tailcat loopback reason "comprobado localmente"', () => {
        const view = activeRouteView({
            active_route: {
                id: 'tailcat', state: 'up', healthy: true,
                label: 'Conectado (Tailcat)', reason: 'comprobado localmente',
            },
        });
        expect(view.reason).toBe('comprobado localmente');
        expect(view.label).toBe('Conectado (Tailcat)');
    });

    it('never infers a transport from display-only addresses', () => {
        const view = activeRouteView({
            active_route: { id: 'lan', state: 'up', healthy: true, label: 'Conectado (LAN)', reason: 'ruta local disponible' },
            addresses: { lan_ip: '10.0.0.2', tailcat_addr: '100.64.0.1:41641', external_url: 'https://trycloudflare.com' },
            mode: 'Tailcat',
        });
        expect(view.id).toBe('lan');
        expect(view.label).toBe('Conectado (LAN)');
    });

    it('falls back to an honest unknown label when the contract is absent', () => {
        expect(activeRouteView({ mode: 'LAN' })).toEqual({
            id: 'unknown', state: 'down', healthy: false, label: 'Desconocido', reason: '',
        });
        expect(activeRouteView(null).label).toBe('Desconocido');
    });
});

describe('escapeHtml (render boundary)', () => {
    it('escapes backend-provided label text', () => {
        expect(escapeHtml('<img src=x onerror=alert(1)>')).toBe('&lt;img src=x onerror=alert(1)&gt;');
        expect(escapeHtml('a & b "c"')).toBe('a &amp; b &quot;c&quot;');
    });
});

// 261215-u5o (Task 2F): loadTLSStatus gated the whole TLS badge on
// GET /api/network/transport — a route retired from the contract
// (routes_contract_test.go) with no dedicated handler: a GET falls through
// the /api/network/ subtree into handleStatus, whose payload never fed the
// badge. The dead call is gone; the CA cert logic (/api/cert/ca) stays.
describe('network-polling loadTLSStatus (261215-u5o: sin llamada muerta al transporte retirado)', () => {
    const src = readFileSync(resolve(process.cwd(), 'web/static/features/network/network-polling.js'), 'utf8');

    it('no longer calls /api/network/transport', () => {
        expect(src).not.toContain('/api/network/transport');
    });

    it('keeps the /api/cert/ca logic', () => {
        expect(src).toContain('/api/cert/ca');
        expect(src).toContain('loadTLSStatus');
    });
});
