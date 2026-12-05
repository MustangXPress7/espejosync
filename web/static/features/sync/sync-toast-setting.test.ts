import { describe, it, expect } from 'vitest';
import {
    parseSilencedResponse,
    buildSilencedBody,
    mergeSilencedState,
} from './sync-toast-setting.js';

describe('parseSilencedResponse', () => {
    it('respuesta {silenced:true} → true', () => {
        expect(parseSilencedResponse({ silenced: true })).toBe(true);
    });
    it('respuesta {value:\'1\'} → true', () => {
        expect(parseSilencedResponse({ value: '1' })).toBe(true);
    });
    it('respuesta {value:\'true\'} → true', () => {
        expect(parseSilencedResponse({ value: 'true' })).toBe(true);
    });
    it('respuesta vacía → false', () => {
        expect(parseSilencedResponse({})).toBe(false);
    });
    it('respuesta {value:\'0\'} → false', () => {
        expect(parseSilencedResponse({ value: '0' })).toBe(false);
    });
    it('undefined / null → false', () => {
        expect(parseSilencedResponse(undefined)).toBe(false);
        expect(parseSilencedResponse(null)).toBe(false);
    });
    it('{silenced:false} → false', () => {
        expect(parseSilencedResponse({ silenced: false })).toBe(false);
    });
    it('{value:\'false\'} → false', () => {
        expect(parseSilencedResponse({ value: 'false' })).toBe(false);
    });
});

describe('buildSilencedBody', () => {
    it('true → {silenced:true}', () => {
        expect(buildSilencedBody(true)).toEqual({ silenced: true });
    });
    it('false → {silenced:false}', () => {
        expect(buildSilencedBody(false)).toEqual({ silenced: false });
    });
    it('normaliza string \'1\' a booleano (no envía string)', () => {
        const body = buildSilencedBody('1');
        expect(body).toEqual({ silenced: true });
        expect(typeof body.silenced).toBe('boolean');
    });
    it('normaliza string \'0\' a booleano false', () => {
        const body = buildSilencedBody('0');
        expect(body).toEqual({ silenced: false });
        expect(typeof body.silenced).toBe('boolean');
    });
});

describe('mergeSilencedState', () => {
    it('usa el valor devuelto por el servidor', () => {
        expect(mergeSilencedState(false, { silenced: true })).toBe(true);
        expect(mergeSilencedState(true, { value: '1' })).toBe(true);
        expect(mergeSilencedState(true, {})).toBe(false);
    });
});
