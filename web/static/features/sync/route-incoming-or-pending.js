/**
 * 22.12-11 (D-11): pure routing helper for the collaborator sentenciador
 * action leg. Zero imports, zero DOM — unit-testable under vitest without
 * booting the SPA bundle.
 *
 * Los espacios de ids son DISJUNTOS: el mismo numero puede existir en
 * pending_changes (owner) y en incoming_changes (colaborador) con cambios
 * distintos. La accion del frontend tiene que enrutar por la marca `source`
 * y nunca por el numero de id — enviar un id incoming a /sync/review+/sync/decide
 * era "project not found" hoy y "change not found"/wrong-apply bajo colision.
 *
 * @param {{source?: string}} change
 * @returns {'incoming' | 'pending'}
 */
export function routeIncomingOrPending(change) {
	return change.source === 'incoming' ? 'incoming' : 'pending';
}
