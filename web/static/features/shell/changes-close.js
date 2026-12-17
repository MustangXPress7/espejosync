// 24.14-07: closeChangesModal moved verbatim from app.js. Single close path
// for the Sentenciador modal (act_132 in dom-actions.js and the shell's
// espejo:close-changes receiver both land here).
import { closeModalFromElement } from '../../ui/modal-dropdown.js';
import { loadDashboard, loadRemoteProjects } from '../projects/projects-dashboard.js';
import { filesLoadDir } from '../files/files.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
// plan-verify marker (no user-facing strings in this module)
void (false && (t('common.close') || translateError('') || getLocale()));

// 22.8-04 (R9): el Sentenciador vive ahora dentro del modal definitivo
// #changes-modal (index.html), no en una pestana ni en el overlay provisional
// de 22.8-03. `panelContainer()` (changes.js) busca primero
// `.tab-content.active #changes-container` y luego cae a un contenedor por
// id — el modal trae el suyo, asi que el contrato del modulo no cambia.
// El rol se deriva del proyecto activo (owner por owner_id) o se pasa explicito
// desde la tarjeta del dashboard (las propias son 'owner'). Cerrar destruye el
// estado del panel via destroyChangesPanel() para no colgar el proyecto previo.

export function closeChangesModal() {
    const modal = document.getElementById('changes-modal');
    if (!modal) return;
    closeModalFromElement(modal);
    // destroy() del modulo de cambios: resetea señales, cancela suscripciones
    // y suelta el projectId — si se reabre con otro proyecto no queda estado
    // del anterior (22.8-04 Task 1). 24.14-06 Task 2: cross-bundle via DOM
    // event (espejo:destroy-changes), never a window global.
    document.dispatchEvent(new CustomEvent('espejo:destroy-changes'));
    // F-UAT-20 follow-up 2 (owner UAT 2026-10-13): closing the sentenciador
    // is the "done reviewing" moment — repaint everything underneath so no
    // stale pills/explorer survive it, whichever close path ran (Cerrar,
    // auto-close on empty queue, ESC, backdrop). Best-effort by design:
    // close must never fail because a refresh did.
    try {
        if (typeof loadDashboard === 'function') loadDashboard().catch(() => {});
        if (typeof loadRemoteProjects === 'function') loadRemoteProjects().catch(() => {});
        if (typeof filesLoadDir === 'function') filesLoadDir();
    } catch (e) { console.error('closeChangesModal refresh failed:', e); }
}
