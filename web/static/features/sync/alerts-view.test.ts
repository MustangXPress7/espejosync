/**
 * 23.17.1 (bug 3): el contador de alertas y el panel deben leerse de la misma
 * fuente (`/api/activity`). Estas pruebas fijan el contrato del render puro.
 */

import { describe, it, expect } from 'vitest';
import {
    activityActionLabel,
    activityActorName,
    activityAlertHtml,
    alertsPageInfoLabel,
    alertsEmptyHtml,
    membershipNoticeHtml,
    memberAddedHtml,
    expiredParkingAlertHtml,
} from './alerts-view.js';

describe('alerts-view (bug 3: contador y panel coinciden)', () => {
    it('usa las etiquetas en español del backend, sin claves crudas', () => {
        expect(activityActionLabel('sync_push_started')).toBe('empezó a enviar cambios en');
        expect(activityActionLabel('changes_published')).toBe('publicó nuevos cambios en');
        expect(activityActionLabel('upload')).toBe('subió archivos en');
        // D-25.6-15: unknown types render as humanized "Notificación: <tipo legible>", never raw snake_case.
        const unknown = activityActionLabel('accion_nueva');
        expect(unknown).not.toBe('accion_nueva');
        expect(unknown.toLowerCase()).toContain('accion nueva');
    });

    it('muestra el nombre del actor que envía el backend', () => {
        expect(activityActorName({ username: 'bob', display_name: 'Alicia' })).toBe('Alicia');
        expect(activityActorName({ username: 'bob' })).toBe('bob');
        expect(activityActorName({})).toBe('alguien');
    });

    it('pinta una fila por entrada de actividad y escapa el contenido', () => {
        const html = activityAlertHtml({
            id: 7,
            display_name: '<script>ana</script>',
            action: 'upload',
            path: 'video/movie.mp4',
            created_at: '2026-11-25T10:00:00Z',
            is_new: true,
        });
        expect(html).toContain('data-activity-id="7"');
        expect(html).toContain('activity-item-new');
        expect(html).toContain('&lt;script&gt;');
        expect(html).not.toContain('<script>');
        expect(html).toContain('subió archivos en');
        expect(html).toContain('video/movie.mp4');
    });

    it('el pie del panel cuenta lo que se ve, no un número inventado', () => {
        expect(alertsPageInfoLabel(3, 3)).toBe('3 alerta(s) reciente(s)');
        expect(alertsPageInfoLabel(2, 5)).toBe('2 de 5 alerta(s) reciente(s)');
        expect(alertsPageInfoLabel(0, 0)).toBe('0 alerta(s) reciente(s)');
    });

    it('los estados vacíos explican el motivo en español', () => {
        expect(alertsEmptyHtml(false, true)).toContain('No hay alertas');
        expect(alertsEmptyHtml(false, false)).toContain('No hay más alertas');
        expect(alertsEmptyHtml(true, true)).toContain('Sin actividad de este contacto');
    });
});

describe('membershipNoticeHtml (24.7-01: nombre de contacto resuelto, nunca DID crudo)', () => {
    it('muestra el nombre del contacto resuelto sin exponer el DID', () => {
        const h = membershipNoticeHtml({ did: 'did:ed25519:xyz', nombre: 'Ana', count: 1 });
        expect(h).toContain('1 cambio pendiente');
        expect(h).toContain('Ana');
        expect(h).not.toContain('did:ed25519');
    });

    it('muestra Contacto desconocido cuando solo se tiene el DID del contacto', () => {
        const h = membershipNoticeHtml({ did: 'did_ed25519_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', count: 2 });
        expect(h).toContain('2 cambios pendientes');
        expect(h).toContain('Contacto desconocido');
        expect(h).not.toContain('did_ed25519');
    });

    it('esta vacia cuando no hay cambios pendientes', () => {
        expect(membershipNoticeHtml({ did: 'did:ed25519:xyz', count: 0 })).toBe('');
        expect(membershipNoticeHtml({})).toBe('');
    });
});

describe('memberAddedHtml (24.7-02: notificación de miembro añadido para el propietario)', () => {
    it('renderiza "Nombre se ha unido a tu proyecto" en español', () => {
        const h = memberAddedHtml('María');
        expect(h).toContain('María se ha unido a tu proyecto');
    });

    it('escapa el nombre del miembro (sin HTML crudo)', () => {
        const h = memberAddedHtml('<script>x</script>');
        expect(h).not.toContain('<script>');
        expect(h).toContain('&lt;script&gt;');
        expect(h).toContain('se ha unido a tu proyecto');
    });

    it('devuelve vacía sin nombre', () => {
        expect(memberAddedHtml('')).toBe('');
        expect(memberAddedHtml(null as unknown as string)).toBe('');
        expect(memberAddedHtml(undefined as unknown as string)).toBe('');
    });
});

describe('expiredParkingAlertHtml (261215-u5o: la expiración de parking llega a Alertas)', () => {
    it('usa la etiqueta canónica de parking y el destino escapado, sin botones', () => {
        const h = expiredParkingAlertHtml({ state: 'expired', path: 'carpeta/viejo.mov', created_at: '2026-12-15T10:00:00Z' });
        expect(h).toContain('Retirado por la política de retención sin decisión');
        expect(h).toContain('carpeta/viejo.mov');
        expect(h).toContain('data-expired-parking="true"');
        expect(h).not.toContain('<button');
    });

    it('escapa HTML en el destino (sin markup crudo)', () => {
        const h = expiredParkingAlertHtml({ state: 'expired', path: '<script>x</script>', created_at: '' });
        expect(h).not.toContain('<script>');
        expect(h).toContain('&lt;script&gt;');
    });

    it('prioriza target_path sobre path y tolera entradas vacías', () => {
        const h = expiredParkingAlertHtml({ state: 'expired', target_path: 'destino.mov', path: 'otro.mov', created_at: '' });
        expect(h).toContain('destino.mov');
        expect(h).not.toContain('otro.mov');
        const empty = expiredParkingAlertHtml({});
        expect(empty).toContain('Retirado por la política de retención sin decisión');
        expect(empty).not.toContain('<button');
    });
});
