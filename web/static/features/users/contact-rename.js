/**
 * 23.17.1-11 (WR-03, D-24, INV-12): la fila visible del contacto solo cambia
 * cuando el modelo confirma, y el toast nombra el estado real: custodio
 * confirmado o guardado localmente, sin promesas de sincronización futura.
 *
 * Módulo puro (sin DOM, fetch ni store) para que Vitest fije los tres casos;
 * esbuild lo inlinea en el bundle como contact-name/share-card.
 */
import { t } from '../../lib/i18n.js';

export const CONTACT_RENAME_CONFIRMED = t('users.name_updated_custodian');
export const CONTACT_RENAME_LOCAL = t('users.name_saved_locally');

/**
 * @param {boolean} confirmed  el custodio respondió 2xx/ack
 * @param {boolean} hasCustodian  el id es un DID verificable (hay custodio al que pedir ack)
 * @returns {{mutateLocal: boolean, toastType: string, toastText: string}}
 */
export function contactRenameOutcome(confirmed, hasCustodian) {
    if (confirmed !== true) {
        // El llamador ya emitió el toast de error; no se toca la fila local.
        return { mutateLocal: false, toastType: '', toastText: '' };
    }
    if (hasCustodian === true) {
        return { mutateLocal: true, toastType: 'success', toastText: t('users.contact_rename_confirmed') };
    }
    return { mutateLocal: true, toastType: 'info', toastText: t('users.contact_rename_local') };
}
