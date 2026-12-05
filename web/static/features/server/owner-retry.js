/**
 * owner-retry — política de reintentos 5s/15s/30s con probe inyectable.
 *
 * Lógica pura (sin DOM, sin fetch, sin temporizadores globales) para el
 * reintento de alcance del propietario tras un join. sleepFn y probe se
 * inyectan explícitamente para que el test no dependa del reloj real.
 * esbuild inlines this module into dist/app.js (no second runtime copy).
 */

export const OWNER_RETRY_DELAYS_MS = [5000, 15000, 30000];

/**
 * Normaliza una URL de owner: trim, quita barras finales. Devuelve '' para vacío.
 */
export function normalizeOwnerURL(value) {
    return String(value || '').trim().replace(/\/+$/, '');
}

/**
 * Reintenta alcanzar al propietario con la secuencia 5s/15s/30s.
 *
 * - serverUrl vacía → { recovered: false, attempts: 0, skipped: true } (sin llamar a probe).
 * - Recorre OWNER_RETRY_DELAYS_MS en orden: await sleepFn(delay), luego await probe(base).
 * - Al primer probe truthy: llama onRecovered(base) una sola vez (try/catch), log de éxito,
 *   devuelve { recovered: true, attempts, skipped: false } sin esperar los delays restantes.
 * - Si todos fallan: devuelve { recovered: false, attempts: 3, skipped: false }.
 */
export async function retryOwnerReachability({ serverUrl, probe, onRecovered, sleepFn }) {
    const base = normalizeOwnerURL(serverUrl);
    if (!base) {
        return { recovered: false, attempts: 0, skipped: true };
    }

    for (let i = 0; i < OWNER_RETRY_DELAYS_MS.length; i++) {
        await sleepFn(OWNER_RETRY_DELAYS_MS[i]);
        const ok = await probe(base);
        if (ok) {
            console.info('[owner-retry] owner reachable again:', base);
            if (onRecovered) {
                try {
                    await onRecovered(base);
                } catch (e) {
                    console.error('[owner-retry] onRecovered falló:', e);
                }
            }
            return { recovered: true, attempts: i + 1, skipped: false };
        }
    }

    console.warn('[owner-retry] owner still unreachable after background retries:', base);
    return { recovered: false, attempts: OWNER_RETRY_DELAYS_MS.length, skipped: false };
}
