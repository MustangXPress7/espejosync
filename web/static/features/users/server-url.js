/**
 * 23.17.1-11 (WR-04, D-25/F1, T-23.17.1-26): un `server_url` controlado por
 * quien emite un enlace compartido nunca llega crudo a un `innerHTML`.
 *
 * Módulo puro (sin DOM ni fetch) para que Vitest cubra el sumidor XSS
 * directamente; esbuild lo inlinea en app.js como share-card/contact-name.
 */
import { t } from '../../lib/i18n.js';
import { escapeText, escapeAttr } from '../../lib/escape.js';

/**
 * Devuelve la cadena original recortada SOLO si es una URL http(s) absoluta
 * con hostname no vacío; '' para esquemas ajenos, relativas o entradas
 * inválidas. No devuelve `url.href`: queremos que `serverOptionHtml` ejercite
 * el escape sobre la cadena exacta que trae el enlace, no sobre una versión
 * canónica donde el navegador ya habría codificado el markup.
 */
export function safeServerUrl(raw) {
    const value = String(raw ?? '').trim();
    if (!value) return '';
    let url;
    try {
        url = new URL(value);
    } catch (e) {
        return '';
    }
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return '';
    if (!url.hostname) return '';
    return value;
}

/** Renderiza una opción del selector de custodio con todo interpolado escapado. */
export function serverOptionHtml(contact) {
    const id = escapeAttr(String((contact && contact.id) ?? ''));
    const name = escapeText((contact && contact.display_name) || t('users.server_fallback'));
    const url = escapeAttr(safeServerUrl(contact && contact.server_url));
    return `<option value="${id}">${name} (${url})</option>`;
}
