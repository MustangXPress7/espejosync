// 24.14-05 (D-24.14-06): close guard moved verbatim out of app.js.
// Installs beforeunload/pagehide listeners idempotently; synchronous abort
// of active transfers on close. requestAppClose gains defaults from imports
// (ConfirmationModal, transferStore, transferAborts, cancelParkingEntry,
// showToast) so shell callers pass only the message.
import { ConfirmationModal } from '../../ui/dialogs.js';
import { showToast } from '../../ui/toast.js';
import { transferStore, transferAborts } from './transfer-panel-actions.js';
import { cancelParkingEntry } from './transfer-actions.js';

// ==== Guardia de cierre: transferencias activas con bytes en vuelo ====

// Mensaje de confirmación al cerrar con transferencias en curso (español).
export const CLOSE_GUARD_MESSAGE = 'Hay transferencias en curso. Si cierras, se intentará interrumpirlas. ¿Cerrar?';

// Devuelve solo las transferencias con bytes en vuelo que un cierre interrumpiría:
// subida/bajada real (phase push|pull|upload|download, active === true) con
// evidencia real de progreso (bytes > 0, ya se vio active, o hay resultado de acción).
// Nunca: parked/applied/rejected/expired/completado/fallido/dismissed/idle,
// aunque active sea true o la fase sea push|pull.
export function activeTransfersForClose(state) {
    const source = state && typeof state === 'object' ? state : {};
    const out = [];
    const NON_BYTE_STATUSES = new Set([
        'parked', 'applied', 'rejected', 'expired', 'completado', 'fallido', 'dismissed', 'idle',
    ]);
    for (const [key, st] of Object.entries(source)) {
        if (!st || st.active !== true) continue;
        if (typeof st.status === 'string' && NON_BYTE_STATUSES.has(st.status)) continue;
        const phase = st.phase;
        if (phase !== 'push' && phase !== 'pull' && phase !== 'upload' && phase !== 'download') continue;
        const hasEvidence = (Number(st.bytes) || 0) > 0 || Boolean(st.sawActive) || Boolean(st.actionResult);
        if (!hasEvidence) continue;
        out.push({
            id: key,
            rpId: st.rpId,
            source: st.source || '',
            direction: st.direction || '',
            session_id: st.session_id || '',
            phase,
            project_name: st.project_name || '',
            parked: Boolean(st.parked),
        });
    }
    return out;
}

export function buildCloseGuardMessage(active) {
    const up = active.filter(t => t.direction === 'subiendo' || t.phase === 'push' || t.phase === 'upload').length;
    const down = active.filter(t => t.direction === 'bajando' || t.phase === 'pull' || t.phase === 'download').length;
    let msg = CLOSE_GUARD_MESSAGE;
    if (up || down) {
        msg = `Hay ${up} subida(s) y ${down} bajada(s) en curso. Si cierras, se intentará interrumpirlas. ¿Cerrar?`;
    }
    return msg;
}

// Interrumpe cada transferencia activa de forma honesta. `deps` se inyecta para
// poder probar la lógica sin tocar el DOM ni la red (INV-12: no se afirma éxito
// sin acierto real; si no se puede interrumpir, se avisa honestamente).
export function interruptTransfers(active, deps) {
    const { abortTransfer, cancelParkingEntry, showToast } = deps || {};
    for (const t of active) {
        const key = String(t.id);
        let interrupted = false;
        if (abortTransfer) {
            try { interrupted = Boolean(abortTransfer(key)); } catch (_) { interrupted = false; }
        }
        if (interrupted) continue;
        if (cancelParkingEntry && t.parked) {
            // El id de aparcamiento se resuelve de la entrada almacenada (su rpId),
            // no de t.rpId ni de la clave: las claves compuestas
            // (id|source|direction|session_id) no llevan rpId en la clave, y la
            // entrada guardada por startPolling es la fuente de verdad (IN-01/WR-02).
            const stored = (typeof transferStore !== 'undefined' && transferStore.state) ? transferStore.state[String(t.id)] : undefined;
            const parkingId = stored && stored.rpId != null ? Number(stored.rpId) : t.rpId;
            if (Number.isFinite(parkingId) && parkingId > 0) {
                try { cancelParkingEntry(parkingId, t.source || ''); } catch (_) { /* best effort */ }
                continue;
            }
            // Sin id de aparcamiento resoluble: aviso honesto, nunca se llama al
            // endpoint con una clave compuesta ni se inventa éxito (INV-12).
        }
        if (showToast) showToast('No se pudo interrumpir la transferencia; el servidor sigue ejecutándola.', 'warning');
    }
}

// Pide confirmación al usuario antes de cerrar. Devuelve promesa que resuelve
// true si se puede proceder al cierre, false si el usuario cancela (sin toast,
// app + transferencias intactas).
export function requestAppClose(message, deps) {
    const state = (deps && deps.state) ?? transferStore.state;
    const ConfirmationModalImpl = (deps && deps.ConfirmationModal) ?? ConfirmationModal;
    const interrupt = (deps && deps.interrupt) ?? interruptTransfers;
    const cancelParkingEntryImpl = (deps && deps.cancelParkingEntry) ?? cancelParkingEntry;
    const showToastImpl = (deps && deps.showToast) ?? showToast;
    const active = activeTransfersForClose(state);
    if (!active || active.length === 0) return Promise.resolve(true);
    return ConfirmationModalImpl.show(message || buildCloseGuardMessage(active), {
        title: 'Cerrar con transferencias en curso',
        confirmText: 'Cerrar e interrumpir',
        cancelText: 'Cancelar',
        variant: 'danger',
    }).then((ok) => {
        if (!ok) return false;   // Cancelar: app + transferencias sin cambios, sin toast
        interrupt(active, {
            cancelParkingEntry: cancelParkingEntryImpl,
            showToast: showToastImpl,
            abortTransfer: (key) => {
                const ctl = transferAborts.get(key);
                if (ctl && !ctl.signal.aborted) {
                    ctl.abort();
                    transferAborts.delete(key);
                    return true;
                }
                return false;
            },
        });
        return true;
    });
}

// Intento sincrónico de cierre (beforeunload/pagehide): no hay promesa que
// esperar, solo se abortan las peticiones en vuelo y se avisa al navegador.
export function guardCloseIntent() {
    const active = activeTransfersForClose(transferStore.state);
    if (!active || active.length === 0) return;
    for (const t of active) {
        const ctl = transferAborts.get(String(t.id));
        if (ctl && !ctl.signal.aborted) ctl.abort();
    }
}

// Cierre controlado de la app: guardia + confirmación + window.close cuando
// el usuario acepta. Se expone para los caminos de cierre controlados.
export function closeApp() {
    return requestAppClose(CLOSE_GUARD_MESSAGE, {
        state: transferStore.state,
        ConfirmationModal,
        interrupt: (active, d) => interruptTransfers(active, {
            abortTransfer: (key) => {
                const ctl = transferAborts.get(key);
                if (ctl && !ctl.signal.aborted) {
                    ctl.abort();
                    transferAborts.delete(key);
                    return true;
                }
                return false;
            },
            cancelParkingEntry: (id, source) => cancelParkingEntry(id, source),
            showToast,
        }),
    }).then((ok) => {
        if (ok) window.close();
        return ok;
    });
}

let closeGuardInstalled = false;

export function installCloseGuard() {
    if (closeGuardInstalled) return;
    closeGuardInstalled = true;
    // beforeunload: el navegador muestra su propio diálogo; si el usuario se queda,
    // la página no se descarga. Si se va, se intentó abortar las peticiones en vuelo.
    window.addEventListener('beforeunload', (e) => {
        if (activeTransfersForClose(transferStore.state).length === 0) return;
        const message = CLOSE_GUARD_MESSAGE;
        e.returnValue = message;
        e.preventDefault();
        return message;
    });

    // pagehide: fallback cuando el navegador no permite bloquear la descarga.
    window.addEventListener('pagehide', () => {
        guardCloseIntent();
    });
}

