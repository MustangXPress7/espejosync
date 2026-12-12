// D-24.8-02 (wave 4): transfer actions extracted out of app.js.
// Dependencies are injected as a `deps` object so this module has no import
// cycle with app.js (esbuild inlines both into the same bundle, zero runtime
// surface change). Signatures stay compatible: app.js calls these with its
// own helpers bound in `deps`.

// pushRemoteChanges(id, deps) — deps: {
//   ConfirmationModal, api, showToast, renderTransferPanelState,
//   collectLocalChanges, showTransferToast, hideTransferToast,
//   pushResponseIndicatesCompletion, getParkingStateLabel,
//   loadRemoteProjects, refreshPendingState
// }
export async function pushRemoteChanges(id, deps) {
    const ok = await deps.ConfirmationModal.show('Enviar tus cambios locales al propietario para revisión?');
    if (!ok) { deps.renderTransferPanelState(deps.transferStore.state); return; }

    deps.showTransferToast(id, 'push');
    let transferResult = null;
    try {
        const changes = await collectLocalChanges(id, deps);
        const pushResp = await deps.api(`/api/remote-projects/push?id=${id}`, { method: 'POST', timeout: 0, signal: deps.abortSignal });

        if (pushResp.ok) {
            const data = await pushResp.json().catch(() => ({}));
            const count = data.count != null ? data.count : (changes ? changes.length : 0);
            const stateLabel = deps.getParkingStateLabel({ ...data, state: data.state || 'parked' });
            deps.showToast(`${count} cambios: ${stateLabel}`, 'info');
            transferResult = {
                status: pushResp.status,
                httpStatus: pushResp.status,
                phase: 'push',
                responseStatus: typeof data.status === 'string' ? data.status : '',
            };
            if ((deps.pushResponseIndicatesCompletion || pushResponseIndicatesCompletion)(pushResp, data)) transferResult.ok = true;
            await deps.loadRemoteProjects();
            await deps.refreshPendingState();
        } else {
            const err = await pushResp.json().catch(() => ({}));
            transferResult = {
                error: err.error || pushResp.statusText || String(pushResp.status || ''),
                status: pushResp.status,
                httpStatus: pushResp.status,
                phase: 'push',
            };
            deps.showToast('Error al enviar: ' + (err.error || pushResp.status), 'error');
        }
    } catch (e) {
        transferResult = { error: e.message || 'Error de conexión', phase: 'push' };
        deps.showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        await deps.hideTransferToast(id, transferResult || { error: 'No se pudo completar la transferencia.', phase: 'push' }, 'push');
    }
}

// pullRemoteChanges(id, deps) — deps: api, showToast, showTransferToast,
// hideTransferToast, showSyncCompletedToast, loadRemoteProjects,
// emitIncomingChanges, transferStore
export async function pullRemoteChanges(id, deps) {
    deps.showTransferToast(id, 'pull');
    let transferResult = null;
    try {
        const resp = await deps.api(`/api/remote-projects/pull?id=${id}&force=1`, { method: 'POST', timeout: 0, signal: deps.abortSignal });
        if (resp.ok) {
            transferResult = { ok: true, status: resp.status, httpStatus: resp.status, phase: 'pull' };
            const data = await resp.json();
            deps.showToast(data.message || 'Proyecto actualizado', 'success');
            if (data.collaborator_changes && Array.isArray(data.collaborator_changes) && data.collaborator_changes.length > 0) {
                deps.showToast(`Tienes ${data.collaborator_changes.length} cambio(s) pendiente(s) del colaborador para revisar`, 'info');
            }
            try { deps.showSyncCompletedToast('pull', id); } catch (e) { /* best effort */ }
            await deps.loadRemoteProjects();
            deps.emitIncomingChanges(id, []);
        } else {
            const err = await resp.json().catch(() => ({}));
            transferResult = {
                error: err.error || resp.statusText || String(resp.status || ''),
                status: resp.status,
                httpStatus: resp.status,
                phase: 'pull',
            };
            deps.showToast('Error al actualizar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) {
        transferResult = { error: e.message || 'Error de conexión', phase: 'pull' };
        deps.showToast('Error de conexión: ' + e.message, 'error');
    } finally {
        deps.hideTransferToast(id, transferResult || { error: 'No se pudo completar la transferencia.', phase: 'pull' }, 'pull');
    }
}

// restoreBackup(id, projectId, deps) — deps: ConfirmationModal, api, showToast,
// loadBackupList, loadRemoteProjects
export async function restoreBackup(id, projectId, deps) {
    if (!await deps.ConfirmationModal.show('Restaurar esta copia sobre el archivo actual?')) return;
    try {
        const resp = await deps.api('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            const data = await resp.json();
            deps.showToast(data.message || 'Copia restaurada', 'success');
            await deps.loadBackupList(projectId);
            await deps.loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            deps.showToast('Error al restaurar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { deps.showToast('Error de conexión: ' + e.message, 'error'); }
}

// downloadBackup(id, deps) — deps: api, showToast
export async function downloadBackup(id, deps) {
    try {
        const resp = await deps.api(`/api/remote-projects/backups/download?id=${id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            deps.showToast('Error al descargar: ' + (err.error || resp.status), 'error');
            return;
        }
        const blob = await resp.blob();
        const disposition = resp.headers.get('Content-Disposition') || '';
        const match = disposition.match(/filename="?([^";]+)"?/);
        const filename = match ? match[1] : `backup-${id}`;
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = filename;
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
    } catch (e) { deps.showToast('Error de conexión: ' + e.message, 'error'); }
}

// deleteBackup(id, projectId, deps) — deps: ConfirmationModal, api, showToast,
// loadBackupList
// cancelParkingEntry(id, source, deps) — deps: api, showToast,
// loadPendingShipments
export async function cancelParkingEntry(id, source, deps) {
    const numericId = typeof id === 'number' ? id : parseInt(id, 10);
    if (!Number.isFinite(numericId) || numericId <= 0) {
        deps.showToast('No se pudo cancelar el envío', 'error');
        return;
    }
    try {
        const resp = await deps.api('/api/parking/cancel', {
            method: 'POST',
            body: JSON.stringify({ id: numericId, source }),
        });
        if (!resp || !resp.ok) {
            const err = resp ? await resp.json().catch(() => ({})) : {};
            deps.showToast(err.error || 'No se pudo cancelar el envío', 'error');
            return;
        }
        deps.showToast('Envío cancelado', 'success');
        deps.loadPendingShipments();
    } catch (e) {
        deps.showToast('Error de conexión al cancelar', 'error');
    }
}

export async function deleteBackup(id, projectId, deps) {
    if (!await deps.ConfirmationModal.show('Borrar esta copia de seguridad?')) return;
    try {
        const resp = await deps.api('/api/remote-projects/backups/delete', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            deps.showToast('Copia borrada', 'success');
            await deps.loadBackupList(projectId);
        } else {
            const err = await resp.json().catch(() => ({}));
            deps.showToast('Error al borrar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { deps.showToast('Error de conexión: ' + e.message, 'error'); }
}

export function pushResponseIndicatesCompletion(pushResp, data) {
    if (!pushResp || pushResp.ok !== true) return false;

    const responseStatus = Number(pushResp.status || 0);
    if (!Number.isFinite(responseStatus) || responseStatus < 200 || responseStatus >= 300) return false;
    if (responseStatus === 202) return false;   // accepted/queued/parking/retry, not transfer completion

    const payload = data && typeof data === 'object' && !Array.isArray(data) ? data : {};
    if (payload.status === 'queued') return false;
    if (payload.error) return false;
    if (payload.transfer_completed === true || payload.transferCompleted === true) return true;
    if (payload.sync_push_received === true || payload.sync_push_completed === true) return true;
    if (payload.push_completed === true || payload.completed === true) return true;
    if (
        payload.status === 'completed' ||
        payload.status === 'transfer_completed' ||
        payload.status === 'sync_push_received' ||
        payload.status === 'sync_push_completed'
    ) return true;

    // Backend `handleRemoteProjectPush`: 200 is returned only after
    // `PushChanges` returns without error; 202 is parking/retry/no-changes,
    // never completed `PushChanges`. `parked` remains parked, never `applied`.
    return responseStatus === 200;
}

// collectLocalChanges recoge los cambios locales pendientes para un proyecto remoto.
// Devuelve un array de operaciones de cambio (create/update/delete/move).
export async function collectLocalChanges(remoteId, deps = {}) {
    if (!deps || typeof deps.api !== 'function') {
        throw new TypeError('[transfer-actions] missing required dep: api');
    }
    try {
        const resp = await deps.api(`/api/remote-projects/${remoteId}/local-changes`);
        if (!resp.ok) return [];
        const data = await resp.json();
        return data.changes || [];
    } catch (e) {
        console.warn('[collectLocalChanges] failed:', e);
        return [];
    }
}
