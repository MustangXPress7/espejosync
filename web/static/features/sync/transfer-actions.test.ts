// @vitest-environment jsdom
/**
 * 24.14-05: transfer-actions contracts with module mocks (no bag).
 * push confirm gate / timeout:0 / 202 never completed / parked label /
 * refresh after 2xx only, pull force=1 + emit, backup confirm prompts +
 * endpoints, download filename, collectLocalChanges []-on-failure,
 * pushResponseIndicatesCompletion truth-table subset,
 * cancelParkingEntry id guard.
 */
import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest';

const mocks = vi.hoisted(() => ({
    apiRaw: vi.fn(),
    ConfirmationModal: { show: vi.fn(async () => true) },
    showToast: vi.fn(),
    getParkingStateLabel: vi.fn((_entry: Record<string, unknown>) => 'En la cola del custodio, pendiente de decisión'),
    showSyncCompletedToast: vi.fn(),
    emitIncomingChanges: vi.fn(),
    transferStore: { state: {} as Record<string, unknown> },
    transferAborts: new Map<string, AbortController>(),
    showTransferToast: vi.fn(),
    hideTransferToast: vi.fn(async () => {}),
    loadBackupList: vi.fn(async () => {}),
    renderTransferPanelState: vi.fn(),
    loadRemoteProjects: vi.fn(async () => {}),
    refreshPendingState: vi.fn(async () => {}),
    loadPendingShipments: vi.fn(),
}));

vi.mock('../../core/api.js', () => ({
    apiRaw: mocks.apiRaw,
}));

vi.mock('../../ui/dialogs.js', () => ({
    ConfirmationModal: mocks.ConfirmationModal,
}));

vi.mock('../../ui/toast.js', () => ({
    showToast: mocks.showToast,
}));

vi.mock('./parking-view.js', () => ({
    getParkingStateLabel: mocks.getParkingStateLabel,
}));

vi.mock('./sync-toast.js', () => ({
    showSyncCompletedToast: mocks.showSyncCompletedToast,
}));

vi.mock('../../core/events.js', () => ({
    emitIncomingChanges: mocks.emitIncomingChanges,
}));

vi.mock('./transfer-panel-actions.js', () => ({
    transferStore: mocks.transferStore,
    transferAborts: mocks.transferAborts,
    showTransferToast: mocks.showTransferToast,
    hideTransferToast: mocks.hideTransferToast,
    loadBackupList: mocks.loadBackupList,
    renderTransferPanelState: mocks.renderTransferPanelState,
}));

vi.mock('../projects/projects-dashboard.js', () => ({
    loadRemoteProjects: mocks.loadRemoteProjects,
}));

vi.mock('./inbox-parking.js', () => ({
    refreshPendingState: mocks.refreshPendingState,
    loadPendingShipments: mocks.loadPendingShipments,
}));

import {
    pushRemoteChanges,
    pullRemoteChanges,
    restoreBackup,
    resendCopiaAsNewChange,
    downloadBackup,
    deleteBackup,
    cancelParkingEntry,
    collectLocalChanges,
    pushResponseIndicatesCompletion,
} from './transfer-actions.js';

// Canonical parked label from parking-view.js CHANGE_STATE_LABELS.
const PARKED_LABEL = 'En la cola del custodio, pendiente de decisión';

function jsonResp(status: number, body: unknown, headers?: Record<string, string>) {
    return {
        ok: status >= 200 && status < 300,
        status,
        json: async () => body,
        headers: { get: (name: string) => (headers && headers[name]) || null },
    };
}

// Routing fake: collectLocalChanges reads local-changes first, push POSTs second.
function pushRoutingApi(opts: { status?: number; data?: Record<string, unknown>; changes?: unknown[] } = {}) {
    const status = opts.status ?? 200;
    const data = opts.data ?? { count: 1 };
    const changes = opts.changes ?? [{ path: 'clip.mp4' }];
    return vi.fn(async (url: string, _options?: unknown) => {
        if (String(url).includes('/local-changes')) {
            return jsonResp(200, { changes });
        }
        return jsonResp(status, data);
    });
}

function hideResult() {
    const calls = (mocks.hideTransferToast as unknown as { mock: { calls: unknown[][] } }).mock.calls;
    return calls[0][1] as Record<string, unknown>;
}

beforeEach(() => {
    vi.clearAllMocks();
    mocks.transferAborts.clear();
    mocks.transferStore.state = {};
    (mocks.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(true);
    mocks.getParkingStateLabel.mockReturnValue(PARKED_LABEL);
});

afterEach(() => {
    document.body.innerHTML = '';
});

describe('pushRemoteChanges (24.12 Wave 0 contracts)', () => {
    it('declined confirmation: api and showTransferToast never called, panel re-renders store state', async () => {
        (mocks.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(false);
        await pushRemoteChanges(7);
        const pushCalls = (mocks.apiRaw as ReturnType<typeof vi.fn>).mock.calls.filter((c: unknown[]) => String(c[0]).includes('/push'));
        expect(pushCalls).toHaveLength(0);
        expect(mocks.showTransferToast).not.toHaveBeenCalled();
        expect(mocks.renderTransferPanelState).toHaveBeenCalledWith(mocks.transferStore.state);
    });

    it('202 parked: timeout:0 POST, parked label with count, result without ok=true, refresh after 2xx', async () => {
        mocks.apiRaw.mockImplementation(pushRoutingApi({ status: 202, data: { count: 2, status: 'queued' }, changes: [{}, {}] }));
        await pushRemoteChanges(7);

        expect(mocks.apiRaw).toHaveBeenCalledTimes(2);
        expect(mocks.apiRaw).toHaveBeenNthCalledWith(1, '/api/remote-projects/7/local-changes');
        expect(mocks.apiRaw).toHaveBeenNthCalledWith(2, '/api/remote-projects/push?id=7', {
            method: 'POST',
            timeout: 0,
            signal: expect.any(AbortSignal),
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ note: '' }),
        });
        expect(mocks.getParkingStateLabel).toHaveBeenCalledWith(expect.objectContaining({ state: 'parked' }));
        expect(mocks.showToast).toHaveBeenCalledWith(`2 cambios: ${PARKED_LABEL}`, 'info');
        expect(hideResult().ok).not.toBe(true);
        expect(mocks.loadRemoteProjects).toHaveBeenCalledTimes(1);
        expect(mocks.refreshPendingState).toHaveBeenCalledTimes(1);
    });

    it('200 without payload error: captured result has ok=true', async () => {
        mocks.apiRaw.mockImplementation(pushRoutingApi({ status: 200, data: { count: 1 } }));
        await pushRemoteChanges(7);
        expect(hideResult().ok).toBe(true);
    });

    it('api throws on push: connection-error toast with thrown message, result with error, never ok=true', async () => {
        const api = vi.fn(async (url: string) => {
            if (String(url).includes('/local-changes')) return jsonResp(200, { changes: [] });
            throw new Error('sin conexión real');
        });
        mocks.apiRaw.mockImplementation(api);
        await pushRemoteChanges(7);
        expect(mocks.showToast).toHaveBeenCalledWith('Error de conexión: sin conexión real', 'error');
        expect(hideResult().error).toBe('sin conexión real');
        expect(hideResult().ok).not.toBe(true);
    });
});

describe('pullRemoteChanges', () => {
    it('ok: POST force=1 timeout:0, toast with data.message, emitIncomingChanges and loadRemoteProjects', async () => {
        const api = vi.fn(async () => jsonResp(200, { message: 'Proyecto actualizado ok' }));
        mocks.apiRaw.mockImplementation(api);
        await pullRemoteChanges(9);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/pull?id=9&force=1', {
            method: 'POST',
            timeout: 0,
            signal: expect.any(AbortSignal),
        });
        expect(mocks.showToast).toHaveBeenCalledWith('Proyecto actualizado ok', 'success');
        expect(mocks.emitIncomingChanges).toHaveBeenCalledWith(9, []);
        expect(mocks.loadRemoteProjects).toHaveBeenCalledTimes(1);
    });

    it('non-ok: error toast with status and emitIncomingChanges never called', async () => {
        const api = vi.fn(async () => jsonResp(500, {}));
        mocks.apiRaw.mockImplementation(api);
        await pullRemoteChanges(9);
        expect(mocks.showToast).toHaveBeenCalledWith('Error al actualizar: 500', 'error');
        expect(mocks.emitIncomingChanges).not.toHaveBeenCalled();
    });
});

describe('backup actions', () => {
    it('restoreBackup declined: api never called', async () => {
        (mocks.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(false);
        await restoreBackup(11, 21);
        expect(mocks.apiRaw).not.toHaveBeenCalled();
    });

    it('restoreBackup accepted: POST restore endpoint and loadBackupList(projectId)', async () => {
        const api = vi.fn(async () => jsonResp(200, { message: 'Copia restaurada' }));
        mocks.apiRaw.mockImplementation(api);
        await restoreBackup(11, 21);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id: 11 }),
        });
        expect(mocks.loadBackupList).toHaveBeenCalledWith(21);
    });

    // SC3: Copia resend — restore ack gates the push as a NEW change; no
    // success toast before both acks; refusal shows the backend error.
    function resendRoutingApi(restoreStatus = 200, restoreBody: unknown = { message: 'backup restored' }) {
        return vi.fn(async (url: string) => {
            const u = String(url);
            if (u.includes('/backups/restore')) return jsonResp(restoreStatus, restoreBody);
            if (u.includes('/local-changes')) return jsonResp(200, { changes: [{ path: 'scene.prproj' }] });
            return jsonResp(202, { count: 1, status: 'queued' });
        });
    }

    it('resendCopiaAsNewChange: confirma nombrando la ruta, restaura y solo tras el ack empuja', async () => {
        const api = resendRoutingApi();
        mocks.apiRaw.mockImplementation(api);
        const done = await resendCopiaAsNewChange(5, 9, 'scene.prproj');
        expect(done).toBe(true);
        const confirmMsg = String((mocks.ConfirmationModal.show as ReturnType<typeof vi.fn>).mock.calls[0][0]);
        expect(confirmMsg).toContain('scene.prproj');
        expect(confirmMsg).toContain('no se borra');
        const urls = api.mock.calls.map((c: unknown[]) => String(c[0]));
        expect(urls[0]).toBe('/api/remote-projects/backups/restore');
        expect(api.mock.calls[0][1]).toMatchObject({ method: 'POST', body: JSON.stringify({ id: 5 }) });
        expect(urls.some((u: string) => u.includes('/local-changes'))).toBe(true);
        expect(urls[urls.length - 1]).toBe('/api/remote-projects/push?id=9');
        const toastKinds = (mocks.showToast as unknown as { mock: { calls: unknown[][] } }).mock.calls.map((c) => c[1]);
        expect(toastKinds).not.toContain('success');
    });

    it('resendCopiaAsNewChange: restore rechaza -> error del backend y NUNCA empuja', async () => {
        const api = resendRoutingApi(400, { error: 'no se puede restaurar la copia' });
        mocks.apiRaw.mockImplementation(api);
        const done = await resendCopiaAsNewChange(5, 9, 'scene.prproj');
        expect(done).toBe(false);
        expect(api).toHaveBeenCalledTimes(1);
        expect(mocks.showToast).toHaveBeenCalledWith('Error al restaurar: no se puede restaurar la copia', 'error');
    });

    it('resendCopiaAsNewChange: confirmación denegada -> ni restaura ni empuja', async () => {
        (mocks.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(false);
        const done = await resendCopiaAsNewChange(5, 9, 'scene.prproj');
        expect(done).toBe(false);
        expect(mocks.apiRaw).not.toHaveBeenCalled();
    });

    it('deleteBackup declined: api never called', async () => {
        (mocks.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(false);
        await deleteBackup(11, 21);
        expect(mocks.apiRaw).not.toHaveBeenCalled();
    });

    it('deleteBackup accepted: POST delete endpoint and loadBackupList(projectId)', async () => {
        const api = vi.fn(async () => jsonResp(200, {}));
        mocks.apiRaw.mockImplementation(api);
        await deleteBackup(11, 21);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/backups/delete', {
            method: 'POST',
            body: JSON.stringify({ id: 11 }),
        });
        expect(mocks.loadBackupList).toHaveBeenCalledWith(21);
    });

    it('downloadBackup ok: anchor download gets filename from Content-Disposition', async () => {
        const createObjectURL = vi.fn(() => 'blob:fake-url');
        const revokeObjectURL = vi.fn();
        (URL as unknown as Record<string, unknown>).createObjectURL = createObjectURL;
        (URL as unknown as Record<string, unknown>).revokeObjectURL = revokeObjectURL;
        let capturedDownload = '';
        let capturedHref = '';
        vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
            capturedDownload = this.download;
            capturedHref = this.href;
        });
        const api = vi.fn(async () => ({
            ok: true,
            status: 200,
            blob: async () => new Blob(['x']),
            headers: { get: (name: string) => (name === 'Content-Disposition' ? 'attachment; filename="copia.zip"' : null) },
        }));
        mocks.apiRaw.mockImplementation(api);
        await downloadBackup(11);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/backups/download?id=11');
        expect(capturedDownload).toBe('copia.zip');
        expect(capturedHref).toContain('blob:fake-url');
        expect(createObjectURL).toHaveBeenCalledTimes(1);
        expect(revokeObjectURL).toHaveBeenCalledWith('blob:fake-url');
    });

    it('downloadBackup non-ok: error toast and no link created', async () => {
        const createObjectURL = vi.fn(() => 'blob:fake-url');
        (URL as unknown as Record<string, unknown>).createObjectURL = createObjectURL;
        (URL as unknown as Record<string, unknown>).revokeObjectURL = vi.fn();
        const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
        const api = vi.fn(async () => jsonResp(404, {}));
        mocks.apiRaw.mockImplementation(api);
        await downloadBackup(11);
        expect(mocks.showToast).toHaveBeenCalledWith('Error al descargar: 404', 'error');
        expect(createObjectURL).not.toHaveBeenCalled();
        expect(clickSpy).not.toHaveBeenCalled();
        expect(document.body.querySelector('a')).toBeNull();
    });
});

describe('collectLocalChanges', () => {
    it('ok response returns data.changes', async () => {
        const changes = [{ path: 'a.mp4' }, { path: 'b.wav' }];
        const api = vi.fn(async () => jsonResp(200, { changes }));
        mocks.apiRaw.mockImplementation(api);
        await expect(collectLocalChanges(7)).resolves.toEqual(changes);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/7/local-changes');
    });

    it('non-ok response returns []', async () => {
        const api = vi.fn(async () => jsonResp(500, {}));
        mocks.apiRaw.mockImplementation(api);
        await expect(collectLocalChanges(7)).resolves.toEqual([]);
    });

    it('throwing api returns [] and warns', async () => {
        const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
        const boom = new Error('falla local');
        const api = vi.fn(async () => { throw boom; });
        mocks.apiRaw.mockImplementation(api);
        await expect(collectLocalChanges(7)).resolves.toEqual([]);
        expect(warn).toHaveBeenCalledWith('[collectLocalChanges] failed:', boom);
    });
});

describe('pushResponseIndicatesCompletion (subset; full CR-02 table in transfer-panel-review-fixes)', () => {
    it('202=false, 200 {}=true, 200 with payload error=false, 204 {}=false, 204 transfer_completed=true', () => {
        expect(pushResponseIndicatesCompletion({ ok: true, status: 202 }, { status: 'queued' })).toBe(false);
        expect(pushResponseIndicatesCompletion({ ok: true, status: 200 }, {})).toBe(true);
        expect(pushResponseIndicatesCompletion({ ok: true, status: 200 }, { error: 'PushChanges failed' })).toBe(false);
        expect(pushResponseIndicatesCompletion({ ok: true, status: 204 }, {})).toBe(false);
        expect(pushResponseIndicatesCompletion({ ok: true, status: 204 }, { transfer_completed: true })).toBe(true);
    });
});

describe('cancelParkingEntry', () => {
    it('id 0: guard toast and api never called', async () => {
        await cancelParkingEntry(0, 'pending_inbox');
        expect(mocks.showToast).toHaveBeenCalledWith('No se pudo cancelar el envío', 'error');
        expect(mocks.apiRaw).not.toHaveBeenCalled();
    });
});
