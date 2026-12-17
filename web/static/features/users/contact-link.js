// 24.14-04: personal contact-link parsing lowered out of app.js as a pure
// module (single home, like parseServerShareLink in server-connections.js).
// app.js re-exports parseContactLink so the built bundle keeps exporting it.

import { decodeBase64Url } from '../server/server-connections.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';

void (false && (t('common.close') || translateError('') || getLocale()));

export const CONTACT_SHARE_PREFIX = 'espejosync://contacto/';

// 23.10-02 T1: parsea un enlace de contacto espejosync://contacto/<base64url>
// y devuelve {v, role:'Contacto', did, name, server_url, tailcat_addr, tailcat_port}.
export function parseContactLink(raw) {
    const value = String(raw || '').trim();
    if (!value) return null;
    if (value.indexOf(CONTACT_SHARE_PREFIX) === 0) {
        try {
            const parsed = JSON.parse(decodeBase64Url(value.slice(CONTACT_SHARE_PREFIX.length)));
            return parsed && typeof parsed === 'object' ? parsed : null;
        } catch (e) {
            return null;
        }
    }
    return null;
}
