// 24.14-05 (D-24.14-06): transfer actions with direct imports.
// Each long-running transfer creates its own AbortController and registers
// it in transferAborts BEFORE confirm/toast (mirrors former wrapper), so the
// close guard can abort it. Inner finally calls hideTransferToast; outer
// finally deletes the abort entry.

import { apiRaw } from '../../core/api.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { showToast } from '../../ui/toast.js';
import { getParkingStateLabel } from './parking-view.js';
import { showSyncCompletedToast } from './sync-toast.js';
import { emitIncomingChanges } from '../../core/events.js';
import {
    transferStore,
    transferAborts,
    showTransferToast,
    hideTransferToast,
    loadBackupList,
    renderTransferPanelState,
} from './transfer-panel-actions.js';
import { loadRemoteProjects } from '../projects/projects-dashboard.js';
import { refreshPendingState, loadPendingShipments } from './inbox-parking.js';

export async function pushRemoteChanges(id) {
    const ctl = new AbortController();
    transferAborts.set(String(id), ctl);
    try {
        const ok = await ConfirmationModal.show('Enviar tus cambios locales al propietario para revisión?');
        if (!ok) { renderTransferPanelState(transferStore.state); return; }

        showTransferToast(id, 'push');
        let transferResult = null;
        try {
            const changes = await collectLocalChanges(id);
            const pushResp = await apiRaw(`/api/remote-projects/push?id=${id}`, { method: 'POST', timeout: 0, signal: ctl.signal });

            if (pushResp.ok) {
                const data = await pushResp.json().catch(() => ({}));
                const count = data.count != null ? data.count : (changes ? changes.length : 0);
                const stateLabel = getParkingStateLabel({ ...data, state: data.state || 'parked' });
                showToast(`${count} cambios: ${stateLabel}`, 'info');
                transferResult = {
                    status: pushResp.status,
                    httpStatus: pushResp.status,
                    phase: 'push',
                    responseStatus: typeof data.status === 'string' ? data.status : '',
                };
                if (pushResponseIndicatesCompletion(pushResp, data)) transferResult.ok = true;
                await loadRemoteProjects();
                await refreshPendingState();
            } else {
                const err = await pushResp.json().catch(() => ({}));
                transferResult = {
                    error: err.error || pushResp.statusText || String(pushResp.status || ''),
                    status: pushResp.status,
                    httpStatus: pushResp.status,
                    phase: 'push',
                };
                showToast('Error al enviar: ' + (err.error || pushResp.status), 'error');
            }
        } catch (e) {
            transferResult = { error: e.message || 'Error de conexión', phase: 'push' };
            showToast('Error de conexión: ' + e.message, 'error');
        } finally {
            await hideTransferToast(id, transferResult || { error: 'No se pudo completar la transferencia.', phase: 'push' }, 'push');
        }
    } finally {
        if (transferAborts.get(String(id)) === ctl) transferAborts.delete(String(id));
    }
}

export async function pullRemoteChanges(id) {
    const ctl = new AbortController();
    transferAborts.set(String(id), ctl);
    try {
        showTransferToast(id, 'pull');
        let transferResult = null;
        try {
            const resp = await apiRaw(`/api/remote-projects/pull?id=${id}&force=1`, { method: 'POST', timeout: 0, signal: ctl.signal });
            if (resp.ok) {
                transferResult = { ok: true, status: resp.status, httpStatus: resp.status, phase: 'pull' };
                const data = await resp.json();
                showToast(data.message || 'Proyecto actualizado', 'success');
                if (data.collaborator_changes && Array.isArray(data.collaborator_changes) && data.collaborator_changes.length > 0) {
                    showToast(`Tienes ${data.collaborator_changes.length} cambio(s) pendiente(s) del colaborador para revisar`, 'info');
                }
                try { showSyncCompletedToast('pull', id); } catch (e) { /* best effort */ }
                await loadRemoteProjects();
                emitIncomingChanges(id, []);
            } else {
                const err = await resp.json().catch(() => ({}));
                transferResult = {
                    error: err.error || resp.statusText || String(resp.status || ''),
                    status: resp.status,
                    httpStatus: resp.status,
                    phase: 'pull',
                };
                showToast('Error al actualizar: ' + (err.error || resp.status), 'error');
            }
        } catch (e) {
            transferResult = { error: e.message || 'Error de conexión', phase: 'pull' };
            showToast('Error de conexión: ' + e.message, 'error');
        } finally {
            hideTransferToast(id, transferResult || { error: 'No se pudo completar la transferencia.', phase: 'pull' }, 'pull');
        }
    } finally {
        if (transferAborts.get(String(id)) === ctl) transferAborts.delete(String(id));
    }
}

export async function restoreBackup(id, projectId) {
    if (!await ConfirmationModal.show('Restaurar esta copia sobre el archivo actual?')) return;
    try {
        const resp = await apiRaw('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || 'Copia restaurada', 'success');
            await loadBackupList(projectId);
            await loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al restaurar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

// SC3 (INV-07/08/12): resend a preserved Copia as a NEW change. The
// preserved bytes are restored into the workspace through the existing
// restore endpoint (pathguard-validated server-side; the Copia row itself
// is kept), and only on its ack does the normal push run, so the restored
// file travels as a brand-new change through the existing primitives
// (parked until the authority decides). No success toast of our own
// before both acks: pushRemoteChanges owns the parked-state toast, and a
// restore refusal surfaces the backend error and never pushes.
export async function resendCopiaAsNewChange(backupId, projectId, path) {
    if (!await ConfirmationModal.show(`Reenviar esta copia como cambio nuevo? Se restaurará «${path || ''}» en tu espacio de trabajo. Tu versión conservada no se borra.`)) return false;
    try {
        const resp = await apiRaw('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id: backupId }),
        });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al restaurar: ' + (err.error || resp.status), 'error');
            return false;
        }
    } catch (e) {
        showToast('Error de conexión: ' + e.message, 'error');
        return false;
    }
    await pushRemoteChanges(projectId);
    return true;
}

export async function downloadBackup(id) {
    try {
        const resp = await apiRaw(`/api/remote-projects/backups/download?id=${id}`);
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al descargar: ' + (err.error || resp.status), 'error');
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
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
}

export async function cancelParkingEntry(id, source) {
    const numericId = typeof id === 'number' ? id : parseInt(id, 10);
    if (!Number.isFinite(numericId) || numericId <= 0) {
        showToast('No se pudo cancelar el envío', 'error');
        return;
    }
    try {
        const resp = await apiRaw('/api/parking/cancel', {
            method: 'POST',
            body: JSON.stringify({ id: numericId, source }),
        });
        if (!resp || !resp.ok) {
            const err = resp ? await resp.json().catch(() => ({})) : {};
            showToast(err.error || 'No se pudo cancelar el envío', 'error');
            return;
        }
        showToast('Envío cancelado', 'success');
        loadPendingShipments();
    } catch (e) {
        showToast('Error de conexión al cancelar', 'error');
    }
}

export async function deleteBackup(id, projectId) {
    if (!await ConfirmationModal.show('Borrar esta copia de seguridad?')) return;
    try {
        const resp = await apiRaw('/api/remote-projects/backups/delete', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            showToast('Copia borrada', 'success');
            await loadBackupList(projectId);
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast('Error al borrar: ' + (err.error || resp.status), 'error');
        }
    } catch (e) { showToast('Error de conexión: ' + e.message, 'error'); }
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
export async function collectLocalChanges(remoteId) {
    try {
        const resp = await apiRaw(`/api/remote-projects/${remoteId}/local-changes`);
        if (!resp.ok) return [];
        const data = await resp.json();
        return data.changes || [];
    } catch (e) {
        console.warn('[collectLocalChanges] failed:', e);
        return [];
    }
}
