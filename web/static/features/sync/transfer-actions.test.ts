// @vitest-environment jsdom
/**
 * 24.12-01 Wave 0: transfer-actions contracts pinned directly against
 * transfer-actions.js with fakes only (no real network, no real DOM
 * navigation): push confirm gate / timeout:0 / 202 never completed /
 * parked label / refresh after 2xx only, pull force=1 + emit, backup
 * confirm prompts + endpoints, download filename, collectLocalChanges
 * []-on-failure + WR-03 TypeError, pushResponseIndicatesCompletion
 * truth-table subset, cancelParkingEntry id guard.
 */
import { describe, it, expect, vi, afterEach } from 'vitest';
import {
    pushRemoteChanges,
    pullRemoteChanges,
    restoreBackup,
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

function makeDeps(overrides: Record<string, unknown> = {}) {
    const ctl = new AbortController();
    return {
        ConfirmationModal: { show: vi.fn(async () => true) },
        showToast: vi.fn(),
        getParkingStateLabel: vi.fn((_entry: Record<string, unknown>) => PARKED_LABEL),
        loadRemoteProjects: vi.fn(async () => {}),
        refreshPendingState: vi.fn(async () => {}),
        hideTransferToast: vi.fn(async () => {}),
        renderTransferPanelState: vi.fn(),
        showTransferToast: vi.fn(),
        showSyncCompletedToast: vi.fn(),
        emitIncomingChanges: vi.fn(),
        loadBackupList: vi.fn(async () => {}),
        loadPendingShipments: vi.fn(),
        transferStore: { state: {} as Record<string, unknown> },
        abortSignal: ctl.signal,
        api: pushRoutingApi(),
        ...overrides,
    };
}

type Deps = ReturnType<typeof makeDeps>;

function hideResult(deps: Deps) {
    const calls = (deps.hideTransferToast as unknown as { mock: { calls: unknown[][] } }).mock.calls;
    return calls[0][1] as Record<string, unknown>;
}

afterEach(() => {
    vi.restoreAllMocks();
    document.body.innerHTML = '';
});

describe('pushRemoteChanges (24.12 Wave 0 contracts)', () => {
    it('declined confirmation: api and showTransferToast never called, panel re-renders store state', async () => {
        const deps = makeDeps();
        (deps.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(false);
        await pushRemoteChanges(7, deps);
        expect(deps.api).not.toHaveBeenCalled();
        expect(deps.showTransferToast).not.toHaveBeenCalled();
        expect(deps.renderTransferPanelState).toHaveBeenCalledWith(deps.transferStore.state);
    });

    it('202 parked: timeout:0 POST, parked label with count, result without ok=true, refresh after 2xx', async () => {
        const deps = makeDeps({
            api: pushRoutingApi({ status: 202, data: { count: 2, status: 'queued' }, changes: [{}, {}] }),
        });
        await pushRemoteChanges(7, deps);

        expect(deps.api).toHaveBeenCalledTimes(2);
        expect(deps.api).toHaveBeenNthCalledWith(1, '/api/remote-projects/7/local-changes');
        expect(deps.api).toHaveBeenNthCalledWith(2, '/api/remote-projects/push?id=7', {
            method: 'POST',
            timeout: 0,
            signal: deps.abortSignal,
        });
        expect(deps.getParkingStateLabel).toHaveBeenCalledWith(expect.objectContaining({ state: 'parked' }));
        expect(deps.showToast).toHaveBeenCalledWith(`2 cambios: ${PARKED_LABEL}`, 'info');
        expect(hideResult(deps).ok).not.toBe(true);
        expect(deps.loadRemoteProjects).toHaveBeenCalledTimes(1);
        expect(deps.refreshPendingState).toHaveBeenCalledTimes(1);
    });

    it('200 without payload error: captured result has ok=true', async () => {
        const deps = makeDeps({ api: pushRoutingApi({ status: 200, data: { count: 1 } }) });
        await pushRemoteChanges(7, deps);
        expect(hideResult(deps).ok).toBe(true);
    });

    it('api throws on push: connection-error toast with thrown message, result with error, never ok=true', async () => {
        const api = vi.fn(async (url: string) => {
            if (String(url).includes('/local-changes')) return jsonResp(200, { changes: [] });
            throw new Error('sin conexión real');
        });
        const deps = makeDeps({ api });
        await pushRemoteChanges(7, deps);
        expect(deps.showToast).toHaveBeenCalledWith('Error de conexión: sin conexión real', 'error');
        expect(hideResult(deps).error).toBe('sin conexión real');
        expect(hideResult(deps).ok).not.toBe(true);
    });
});

describe('pullRemoteChanges', () => {
    it('ok: POST force=1 timeout:0, toast with data.message, emitIncomingChanges and loadRemoteProjects', async () => {
        const api = vi.fn(async () => jsonResp(200, { message: 'Proyecto actualizado ok' }));
        const deps = makeDeps({ api });
        await pullRemoteChanges(9, deps);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/pull?id=9&force=1', {
            method: 'POST',
            timeout: 0,
            signal: deps.abortSignal,
        });
        expect(deps.showToast).toHaveBeenCalledWith('Proyecto actualizado ok', 'success');
        expect(deps.emitIncomingChanges).toHaveBeenCalledWith(9, []);
        expect(deps.loadRemoteProjects).toHaveBeenCalledTimes(1);
    });

    it('non-ok: error toast with status and emitIncomingChanges never called', async () => {
        const api = vi.fn(async () => jsonResp(500, {}));
        const deps = makeDeps({ api });
        await pullRemoteChanges(9, deps);
        expect(deps.showToast).toHaveBeenCalledWith('Error al actualizar: 500', 'error');
        expect(deps.emitIncomingChanges).not.toHaveBeenCalled();
    });
});

describe('backup actions', () => {
    it('restoreBackup declined: api never called', async () => {
        const deps = makeDeps();
        (deps.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(false);
        await restoreBackup(11, 21, deps);
        expect(deps.api).not.toHaveBeenCalled();
    });

    it('restoreBackup accepted: POST restore endpoint and loadBackupList(projectId)', async () => {
        const api = vi.fn(async () => jsonResp(200, { message: 'Copia restaurada' }));
        const deps = makeDeps({ api });
        await restoreBackup(11, 21, deps);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/backups/restore', {
            method: 'POST',
            body: JSON.stringify({ id: 11 }),
        });
        expect(deps.loadBackupList).toHaveBeenCalledWith(21);
    });

    it('deleteBackup declined: api never called', async () => {
        const deps = makeDeps();
        (deps.ConfirmationModal.show as ReturnType<typeof vi.fn>).mockResolvedValue(false);
        await deleteBackup(11, 21, deps);
        expect(deps.api).not.toHaveBeenCalled();
    });

    it('deleteBackup accepted: POST delete endpoint and loadBackupList(projectId)', async () => {
        const api = vi.fn(async () => jsonResp(200, {}));
        const deps = makeDeps({ api });
        await deleteBackup(11, 21, deps);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/backups/delete', {
            method: 'POST',
            body: JSON.stringify({ id: 11 }),
        });
        expect(deps.loadBackupList).toHaveBeenCalledWith(21);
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
        const deps = makeDeps({ api });
        await downloadBackup(11, deps);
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
        const deps = makeDeps({ api });
        await downloadBackup(11, deps);
        expect(deps.showToast).toHaveBeenCalledWith('Error al descargar: 404', 'error');
        expect(createObjectURL).not.toHaveBeenCalled();
        expect(clickSpy).not.toHaveBeenCalled();
        expect(document.body.querySelector('a')).toBeNull();
    });
});

describe('collectLocalChanges', () => {
    it('ok response returns data.changes', async () => {
        const changes = [{ path: 'a.mp4' }, { path: 'b.wav' }];
        const api = vi.fn(async () => jsonResp(200, { changes }));
        await expect(collectLocalChanges(7, { api })).resolves.toEqual(changes);
        expect(api).toHaveBeenCalledWith('/api/remote-projects/7/local-changes');
    });

    it('non-ok response returns []', async () => {
        const api = vi.fn(async () => jsonResp(500, {}));
        await expect(collectLocalChanges(7, { api })).resolves.toEqual([]);
    });

    it('throwing api returns [] and warns', async () => {
        const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
        const boom = new Error('falla local');
        const api = vi.fn(async () => { throw boom; });
        await expect(collectLocalChanges(7, { api })).resolves.toEqual([]);
        expect(warn).toHaveBeenCalledWith('[collectLocalChanges] failed:', boom);
    });

    it('missing deps.api rejects TypeError with exact message before any fetch', async () => {
        const fetchSpy = vi.fn();
        vi.stubGlobal('fetch', fetchSpy);
        await expect(collectLocalChanges(7, {})).rejects.toThrow(
            new TypeError('[transfer-actions] missing required dep: api'),
        );
        expect(fetchSpy).not.toHaveBeenCalled();
        vi.unstubAllGlobals();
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
        const deps = makeDeps();
        await cancelParkingEntry(0, 'pending_inbox', deps);
        expect(deps.showToast).toHaveBeenCalledWith('No se pudo cancelar el envío', 'error');
        expect(deps.api).not.toHaveBeenCalled();
    });
});
