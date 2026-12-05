/**
 * Clasificación pura de las invitaciones pendientes de `/api/network/shares`.
 *
 * El flujo de contacto y el de proyecto comparten la misma fila durable
 * (`incoming_shares`) pero se pintan en columnas distintas del dashboard:
 *
 *  - una **solicitud de contacto** (project_id=0/«Contacto») va a Conexiones;
 *  - una **invitación de proyecto** (project_id>0) va a Proyectos, porque
 *    aceptarla es lo que crea el proyecto remoto con su carpeta local;
 *  - una fila `direction="out"` es una solicitud que ESTE nodo envió: nunca
 *    ofrece Aceptar/Rechazar (solo el peer puede resolverla) y se usa para
 *    mostrar «Solicitud enviada» junto al contacto.
 *
 * Sin DOM y sin fetch: app.js importa estas funciones y los tests las cubren
 * sin arrancar la SPA.
 */

export function isContactRequestShare(share) {
	return !!share && Number(share.project_id) === 0 && share.project_name === 'Contacto';
}

export function isOutgoingShare(share) {
	return !!share && share.direction === 'out';
}

export function isPendingShare(share) {
	return !!share && (share.status || 'pending') === 'pending';
}

/**
 * Separa las filas pendientes en sus tres usos. Las respuestas ya resueltas
 * (accepted/rejected) no se pintan como tarjeta accionable.
 */
export function partitionPendingShares(shares) {
	const list = Array.isArray(shares) ? shares : [];
	const pending = list.filter(isPendingShare);
	return {
		contactRequests: pending.filter((s) => !isOutgoingShare(s) && isContactRequestShare(s)),
		incomingProjects: pending.filter((s) => !isOutgoingShare(s) && !isContactRequestShare(s)),
		outgoing: pending.filter(isOutgoingShare),
	};
}

/** La solicitud saliente pendiente hacia `did`, o null. */
export function outgoingRequestForDid(shares, did) {
	const target = String(did || '').trim();
	if (!target) return null;
	const list = Array.isArray(shares) ? shares : [];
	for (const s of list) {
		if (!isOutgoingShare(s) || !isPendingShare(s)) continue;
		if (String((s && s.to_did) || '').trim() === target) return s;
	}
	return null;
}

/**
 * Diff de las solicitudes salientes entre dos polls. `previous`/`next` son los
 * payloads completos de `/api/network/shares`. Devuelve las filas que dejaron
 * de estar pendientes (aceptadas o rechazadas): exactamente cuando la agenda y
 * el dashboard del solicitante deben repintarse sin F5.
 */
export function outgoingStatusChanges(previous, next) {
	const prev = new Map();
	for (const s of Array.isArray(previous) ? previous : []) {
		if (isOutgoingShare(s)) prev.set(Number(s.id), s.status || 'pending');
	}
	const changed = [];
	for (const s of Array.isArray(next) ? next : []) {
		if (!isOutgoingShare(s)) continue;
		const before = prev.get(Number(s.id));
		const after = s.status || 'pending';
		if (before === 'pending' && after !== 'pending') changed.push(s);
	}
	return changed;
}
