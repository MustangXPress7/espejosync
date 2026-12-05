/**
 * 23.17.1 (bug 1): una solicitud enviada NO es un contacto aceptado. Toda la
 * UI deriva el estado de `verified_at`, que el backend solo rellena tras el ack
 * mutuo. Módulo puro para que la regla se pruebe sin DOM ni fetch.
 */

export function isAcceptedContact(contact) {
    const v = contact && contact.verified_at;
    return typeof v === 'string' ? v.trim() !== '' : !!v;
}

/** Chip compacto de la fila (el que ve el usuario de a un vistazo). */
export function contactStateLabel(contact) {
    return isAcceptedContact(contact) ? '● Aceptado' : '○ Pendiente';
}

/** Tipo de la fila: antes se decía «Usuario aceptado» incluso sin ack. */
export function contactTypeLabel(contact) {
    return isAcceptedContact(contact) ? 'Usuario aceptado' : 'Solicitud pendiente';
}

/** Detalle ampliado del desplegable «Información del contacto». */
export function contactDetailStateLabel(contact) {
    return isAcceptedContact(contact) ? 'Verificado/Aceptado' : 'Pendiente';
}
