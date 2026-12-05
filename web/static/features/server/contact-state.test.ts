/**
 * 23.17.1 (bug 1): una solicitud pendiente no debe pintarse como aceptada,
 * ni en la tarjeta ni en el desplegable de información.
 */

import { describe, it, expect } from 'vitest';
import {
    isAcceptedContact,
    contactStateLabel,
    contactTypeLabel,
    contactDetailStateLabel,
} from './contact-state.js';

describe('contact-state (bug 1: pendiente != aceptado)', () => {
    it('una fila recién creada queda pendiente hasta el ack', () => {
        const pending = { id: 1, display_name: 'Nuevo', verified_at: '' };
        expect(isAcceptedContact(pending)).toBe(false);
        expect(contactStateLabel(pending)).toBe('○ Pendiente');
        expect(contactTypeLabel(pending)).toBe('Solicitud pendiente');
        expect(contactDetailStateLabel(pending)).toBe('Pendiente');
    });

    it('una fila verificada por el backend sí se muestra aceptada', () => {
        const accepted = { id: 2, display_name: 'Alicia', verified_at: '2026-11-25T10:00:00Z' };
        expect(isAcceptedContact(accepted)).toBe(true);
        expect(contactStateLabel(accepted)).toBe('● Aceptado');
        expect(contactTypeLabel(accepted)).toBe('Usuario aceptado');
        expect(contactDetailStateLabel(accepted)).toBe('Verificado/Aceptado');
    });

    it('un campo ausente o con espacios no cuenta como verificado', () => {
        expect(isAcceptedContact({})).toBe(false);
        expect(isAcceptedContact({ verified_at: '   ' })).toBe(false);
        expect(isAcceptedContact({ verified_at: null })).toBe(false);
    });
});
