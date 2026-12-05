/**
 * sync-toast-setting — normalización del payload del toggle y del body del POST.
 *
 * Lógica pura (sin DOM ni fetch) para el round-trip del setting
 * sync_toast_silenced (operador-only, modo servidor). esbuild inlines this
 * module into dist/app.js (no second runtime copy).
 */

/**
 * Devuelve true solo cuando el servidor reporta silenciado:
 *  data.silenced === true, o data.value === '1' / 'true' (case-insensitive).
 * Cualquier otro valor (undefined, null, '', '0', 'false', false) → false.
 */
export function parseSilencedResponse(data) {
    if (!data) return false;
    if (data.silenced === true) return true;
    const v = data.value;
    if (typeof v === 'string') {
        return v === '1' || v.toLowerCase() === 'true';
    }
    if (typeof v === 'boolean') return v === true;
    return false;
}

/**
 * Cuerpo del POST al endpoint /api/settings/sync-toast-silenced.
 * Siempre envía un booleano (nunca un string).
 */
export function buildSilencedBody(enabled) {
    if (typeof enabled === 'string') {
        return { silenced: enabled === '1' || enabled.toLowerCase() === 'true' };
    }
    return { silenced: !!enabled };
}

/**
 * Fusiona la respuesta del servidor en el estado local: el valor devuelto por
 * el servidor es el que se usa (local y checkbox se sincronizan con el server).
 */
export function mergeSilencedState(current, response) {
    return parseSilencedResponse(response);
}
