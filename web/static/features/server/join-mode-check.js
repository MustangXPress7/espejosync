export function decideJoinMode(payload, targetHealth) {
    if (!payload?.server_url) {
        return { allow: true, message: null };
    }
    if (!targetHealth) {
        return { allow: true, message: null };
    }
    if (targetHealth.server_mode !== true) {
        return { allow: true, message: null };
    }
    const projectId = Number(payload?.project_id);
    if (projectId > 0) {
        return { allow: true, level: 'info', message: 'Destino en modo servidor. Continuando con la unión al proyecto...' };
    }
    return { allow: false, level: 'warning', message: 'Ese destino es un servidor. Usa + Nuevo > Servidor para registrar el servidor en lugar de unirte a un proyecto.' };
}
