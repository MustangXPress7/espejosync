// 24.14-05 (D-24.14-06): transfer actions with direct imports.
// Each long-running transfer creates its own AbortController and registers
// it in transferAborts BEFORE confirm/toast (mirrors former wrapper), so the
// close guard can abort it. Inner finally calls hideTransferToast; outer
// finally deletes the abort entry.

import { apiRaw } from '../../core/api.js';
import { ConfirmationModal } from '../../ui/dialogs.js';
import { showToast } from '../../ui/toast.js';
import { t, translateError } from '../../lib/i18n.js';
import { getParkingStateLabel } from './parking-view.js';
import { showSyncCompletedToast } from './sync-toast.js';
import { emitIncomingChanges } from '../../core/events.js';
import { getMissingMediaFromLocalChanges, buildMissingMediaWarningMessage } from './media-warning.js';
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
        const localPayload = await collectLocalChangesPayload(id);
        const missingMedia = getMissingMediaFromLocalChanges(localPayload);
        const noteField = {
            label: t('transfer.push_note_label'),
            placeholder: t('transfer.push_note_placeholder'),
        };
        let note = '';
        if (missingMedia.length > 0) {
            const proceed = await ConfirmationModal.show(buildMissingMediaWarningMessage(missingMedia), {
                title: 'Faltan clips en la carpeta',
                confirmText: 'Enviar de todos modos',
                cancelText: 'Cancelar (añadir clips primero)',
                variant: 'warning',
                noteField,
            });
            if (proceed === null || proceed === false) { renderTransferPanelState(transferStore.state); return; }
            note = typeof proceed === 'string' ? proceed : '';
        } else {
            const result = await ConfirmationModal.show(t('transfer.push_confirm'), { noteField });
            if (result === null || result === false) { renderTransferPanelState(transferStore.state); return; }
            note = typeof result === 'string' ? result : '';
        }

        showTransferToast(id, 'push');
        let transferResult = null;
        try {
            const changes = (localPayload && Array.isArray(localPayload.changes)) ? localPayload.changes : [];
            const pushResp = await apiRaw(`/api/remote-projects/push?id=${id}`, {
                method: 'POST',
                timeout: 0,
                signal: ctl.signal,
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ note }),
            });

            if (pushResp.ok) {
                const data = await pushResp.json().catch(() => ({}));
                const count = data.count != null ? data.count : (changes ? changes.length : 0);
                const stateLabel = getParkingStateLabel({ ...data, state: data.state || 'parked' });
                showToast(t('transfer.push_parked', { count, state: stateLabel }), 'info');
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
                showToast(t('transfer.send_error', { message: translateError(err.error || String(pushResp.status)) }), 'error');
            }
        } catch (e) {
            transferResult = { error: e.message || t('error.connection'), phase: 'push' };
            showToast(t('error.connection_detail', { message: translateError(e) }), 'error');
        } finally {
            await hideTransferToast(id, transferResult || { error: t('transfer.could_not_complete'), phase: 'push' }, 'push');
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
                showToast(data.message || t('transfer.project_updated'), 'success');
                if (data.collaborator_changes && Array.isArray(data.collaborator_changes) && data.collaborator_changes.length > 0) {
                    showToast(t('transfer.pending_collab_changes', { count: data.collaborator_changes.length }), 'info');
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
                showToast(t('transfer.update_error', { message: translateError(err.error || String(resp.status)) }), 'error');
            }
        } catch (e) {
            transferResult = { error: e.message || t('error.connection'), phase: 'pull' };
            showToast(t('error.connection_detail', { message: translateError(e) }), 'error');
        } finally {
            hideTransferToast(id, transferResult || { error: t('transfer.could_not_complete'), phase: 'pull' }, 'pull');
        }
    } finally {
        if (transferAborts.get(String(id)) === ctl) transferAborts.delete(String(id));
    }
}

export async function restoreBackup(id, projectId) {
    if (!await ConfirmationModal.show(t('transfer.restore_backup_confirm'))) return;
    try {
        const resp = await apiRaw('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            const data = await resp.json();
            showToast(data.message || t('transfer.backup_restored'), 'success');
            await loadBackupList(projectId);
            await loadRemoteProjects();
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(t('transfer.restore_error', { message: translateError(err.error || String(resp.status)) }), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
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
    if (!await ConfirmationModal.show(t('transfer.resend_copy_confirm', { path: path || '' }))) return false;
    try {
        const resp = await apiRaw('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id: backupId }),
        });
        if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(t('transfer.restore_error', { message: translateError(err.error || String(resp.status)) }), 'error');
            return false;
        }
    } catch (e) {
        showToast(t('error.connection_detail', { message: translateError(e) }), 'error');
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
            showToast(t('transfer.download_error', { message: translateError(err.error || String(resp.status)) }), 'error');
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
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
}

export async function cancelParkingEntry(id, source) {
    const numericId = typeof id === 'number' ? id : parseInt(id, 10);
    if (!Number.isFinite(numericId) || numericId <= 0) {
        showToast(t('transfer.cancel_send_error'), 'error');
        return;
    }
    try {
        const resp = await apiRaw('/api/parking/cancel', {
            method: 'POST',
            body: JSON.stringify({ id: numericId, source }),
        });
        if (!resp || !resp.ok) {
            const err = resp ? await resp.json().catch(() => ({})) : {};
            showToast(translateError(err.error) || t('transfer.cancel_send_error'), 'error');
            return;
        }
        showToast(t('transfer.send_cancelled'), 'success');
        loadPendingShipments();
    } catch (e) {
        showToast(t('transfer.cancel_connection_error'), 'error');
    }
}

export async function deleteBackup(id, projectId) {
    if (!await ConfirmationModal.show(t('transfer.delete_backup_confirm'))) return;
    try {
        const resp = await apiRaw('/api/remote-projects/backups/delete', {
            method: 'POST',
            body: JSON.stringify({ id }),
        });
        if (resp.ok) {
            showToast(t('transfer.backup_deleted'), 'success');
            await loadBackupList(projectId);
        } else {
            const err = await resp.json().catch(() => ({}));
            showToast(t('transfer.delete_error', { message: translateError(err.error || String(resp.status)) }), 'error');
        }
    } catch (e) { showToast(t('error.connection_detail', { message: translateError(e) }), 'error'); }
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
    const payload = await collectLocalChangesPayload(remoteId);
    return (payload && Array.isArray(payload.changes)) ? payload.changes : [];
}

// collectLocalChangesPayload devuelve el payload completo (changes + missing_media).
export async function collectLocalChangesPayload(remoteId) {
    try {
        const resp = await apiRaw(`/api/remote-projects/${remoteId}/local-changes`);
        if (!resp.ok) return { changes: [], missing_media: [] };
        const data = await resp.json();
        return {
            changes: Array.isArray(data.changes) ? data.changes : [],
            missing_media: Array.isArray(data.missing_media) ? data.missing_media : [],
        };
    } catch (e) {
        console.warn('[collectLocalChanges] failed:', e);
        return { changes: [], missing_media: [] };
    }
}
