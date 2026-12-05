import { describe, it, expect, vi, beforeEach } from 'vitest';
import {
    OWNER_RETRY_DELAYS_MS,
    normalizeOwnerURL,
    retryOwnerReachability,
} from './owner-retry.js';

describe('OWNER_RETRY_DELAYS_MS', () => {
    it('es exactamente [5000, 15000, 30000]', () => {
        expect(OWNER_RETRY_DELAYS_MS).toEqual([5000, 15000, 30000]);
    });
});

describe('normalizeOwnerURL', () => {
    it('trim y quita barras finales', () => {
        expect(normalizeOwnerURL('  https://owner/  ')).toBe('https://owner');
    });
    it('devuelve string vacío para valor vacío', () => {
        expect(normalizeOwnerURL('')).toBe('');
        expect(normalizeOwnerURL(null)).toBe('');
        expect(normalizeOwnerURL(undefined)).toBe('');
    });
});

describe('retryOwnerReachability', () => {
    beforeEach(() => {
        vi.useRealTimers();
    });

    it('fallo, fallo, éxito: attempts=2, sleep 5000+15000, onRecovered una vez, sin probe tras éxito', async () => {
        const probe = vi.fn()
            .mockResolvedValueOnce(null)
            .mockResolvedValueOnce({ ok: true });
        const sleepFn = vi.fn().mockResolvedValue(undefined);
        const onRecovered = vi.fn().mockResolvedValue(undefined);

        const result = await retryOwnerReachability({
            serverUrl: 'https://owner',
            probe,
            onRecovered,
            sleepFn,
        });

        expect(result).toEqual({ recovered: true, attempts: 2, skipped: false });
        expect(sleepFn).toHaveBeenCalledTimes(2);
        expect(sleepFn).toHaveBeenNthCalledWith(1, 5000);
        expect(sleepFn).toHaveBeenNthCalledWith(2, 15000);
        // probe llamado 2 veces (fallo + éxito), no se sigue sondeando tras el éxito
        expect(probe).toHaveBeenCalledTimes(2);
        expect(probe).toHaveBeenLastCalledWith('https://owner');
        expect(onRecovered).toHaveBeenCalledTimes(1);
        expect(onRecovered).toHaveBeenCalledWith('https://owner');
    });

    it('todos fallan: attempts=3, recovered:false, sleep con [5000,15000,30000]', async () => {
        const probe = vi.fn().mockResolvedValue(null);
        const sleepFn = vi.fn().mockResolvedValue(undefined);
        const onRecovered = vi.fn().mockResolvedValue(undefined);

        const result = await retryOwnerReachability({
            serverUrl: 'https://owner',
            probe,
            onRecovered,
            sleepFn,
        });

        expect(result).toEqual({ recovered: false, attempts: 3, skipped: false });
        expect(sleepFn).toHaveBeenCalledTimes(3);
        expect(sleepFn).toHaveBeenNthCalledWith(1, 5000);
        expect(sleepFn).toHaveBeenNthCalledWith(2, 15000);
        expect(sleepFn).toHaveBeenNthCalledWith(3, 30000);
        expect(onRecovered).not.toHaveBeenCalled();
    });

    it('serverUrl con espacios y barras finales: probe recibe URL normalizada', async () => {
        const probe = vi.fn().mockResolvedValue({ ok: true });
        const sleepFn = vi.fn().mockResolvedValue(undefined);
        const onRecovered = vi.fn().mockResolvedValue(undefined);

        await retryOwnerReachability({
            serverUrl: '  https://owner/  ',
            probe,
            onRecovered,
            sleepFn,
        });

        expect(probe).toHaveBeenCalledWith('https://owner');
    });

    it('URL vacía: skipped:true, probe no llamado', async () => {
        const probe = vi.fn().mockResolvedValue({ ok: true });
        const sleepFn = vi.fn().mockResolvedValue(undefined);
        const onRecovered = vi.fn().mockResolvedValue(undefined);

        const result = await retryOwnerReachability({
            serverUrl: '',
            probe,
            onRecovered,
            sleepFn,
        });

        expect(result).toEqual({ recovered: false, attempts: 0, skipped: true });
        expect(probe).not.toHaveBeenCalled();
        expect(sleepFn).not.toHaveBeenCalled();
    });

    it('onRecovered que lanza no impide recovered:true', async () => {
        const probe = vi.fn().mockResolvedValue({ ok: true });
        const sleepFn = vi.fn().mockResolvedValue(undefined);
        const onRecovered = vi.fn().mockRejectedValue(new Error('boom'));
        const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

        const result = await retryOwnerReachability({
            serverUrl: 'https://owner',
            probe,
            onRecovered,
            sleepFn,
        });

        expect(result).toEqual({ recovered: true, attempts: 1, skipped: false });
        expect(onRecovered).toHaveBeenCalledTimes(1);
        expect(errorSpy).toHaveBeenCalledWith('[owner-retry] onRecovered falló:', expect.any(Error));

        errorSpy.mockRestore();
    });
});
