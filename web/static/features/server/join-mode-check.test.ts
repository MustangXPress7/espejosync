import { describe, expect, it } from 'vitest';
import { decideJoinMode } from './join-mode-check.js';

describe('decideJoinMode', () => {
    it('permite unirse con token de proyecto a servidor', () => {
        const res = decideJoinMode({ server_url: 'https://s.example.com', project_id: 42 }, { server_mode: true });
        expect(res.allow).toBe(true);
        expect(res.message).toBeTypeOf('string');
    });

    it('acepta project_id como string', () => {
        const res = decideJoinMode({ server_url: 'https://s.example.com', project_id: '42' }, { server_mode: true });
        expect(res.allow).toBe(true);
    });

    it('bloquea token sin project_id contra servidor', () => {
        const res = decideJoinMode({ server_url: 'https://s.example.com' }, { server_mode: true });
        expect(res.allow).toBe(false);
        expect(res.level).toBe('warning');
    });

    it('permite si destino no es servidor', () => {
        const res = decideJoinMode({ server_url: 'https://s.example.com' }, { server_mode: false });
        expect(res.allow).toBe(true);
        expect(res.message).toBeNull();
    });

    it('permite si no hay server_url', () => {
        const res = decideJoinMode({}, { server_mode: true });
        expect(res.allow).toBe(true);
        expect(res.message).toBeNull();
    });

    it('permite si health es nulo', () => {
        const res = decideJoinMode({ server_url: 'https://s.example.com' }, null);
        expect(res.allow).toBe(true);
        expect(res.message).toBeNull();
    });
});
