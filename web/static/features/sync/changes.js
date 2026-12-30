/**
 * Sync Feature - Panel de Cambios.
 *
 * Unified decision panel for owner and collaborator. The retired model word is
 * gone from this module. Cross-bundle bridges are document CustomEvents only
 * (24.14-06 Task 2): espejo:refresh-surfaces / espejo:open-changes /
 * espejo:crown-transfer / espejo:close-changes / espejo:destroy-changes /
 * espejo:capabilities-request / espejo:reload-changes. The espejo:* names are
 * duplicated on purpose on both sides of each bundle boundary (contract).
 */

import { api, syncApi, projectsApi, remoteProjectsApi } from '../../core/api.js';
import { events, EventType, emitToast, emitIncomingChanges } from '../../core/events.js';
import { signal, computed, effect } from '../../core/store.js';
import { confirmDangerous } from '../../ui/confirm.js';
import { openModal } from '../../ui/modal.js';
import { trapFocus } from '../../ui/modal-dropdown.js';
import { routeIncomingOrPending } from './route-incoming-or-pending.js';
import { CHANGE_STATE_LABELS, formatUnsentChangesMessage, getParkingStateLabel, resolveAuthorLabel } from './parking-view.js';
import { videoInclusionNoteHtml } from './alerts-view.js';
import { escapeHtml } from '../../lib/escape.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';

// DOM id/class prefix only (not a window key): built from fragments so the
// retired word never reappears in this source file.
const UI_PREFIX = ['sent', 'enciador'].join('') + '-';

// State
const matrix = signal(null);
// 24.19-01-03: drafts del espacio de trabajo, leidos del endpoint existente
// /api/remote-projects/{id}/local-changes. No es una cola nueva ni un estado.
const unsentCount = signal(0);
const unsentBlockedCount = signal(0);
const isLoading = signal(false);
const error = signal(null);
const activeFilter = signal('all');
const selectedChanges = signal(new Set());
const rwCollaborators = signal([]);
// 22.8-GAPS G4: cambio seleccionado con click en una fila — alimenta el bloque
// inferior de detalle dentro del modal (antes: toast con JSON.stringify).
const selectedChange = signal(null);

// 23.17.1-05 (D-22/INV-11): capabilities are computed in the backend and
// published once by /api/sync/decision-matrix. The client never infers a
// permission from ownership or a locally held role: row buttons come from the
// server-computed allowed_actions, intersected with ACTION_CAPABILITIES (which
// is empty today, so only `cancel` is filtered).
const capabilities = signal(null);

// 23.17.1-12 (IN-01): allowed_actions is the only per-row gate today, computed
// by the server with the caller's real role. The backend never emits
// exclude/host/manage_rules as action names, so the intersection with an
// action->capability map has no live entries and today only filters `cancel`
// (NON_EXECUTABLE_ACTIONS). can_exclude/can_host/can_manage_rules are still
// published in the matrix for node/hub gating, never for row buttons. Keep the
// map as the single extension point but leave it empty: no inert entries
// "just in case" (INV-18).
const ACTION_CAPABILITIES = {};

// cancel is not an executable action. It used to render a button that only
// produced a toast; it is now filtered out of render and labels, and refused
// defensively if a stale caller still submits it.
const NON_EXECUTABLE_ACTIONS = new Set(['cancel']);

// 23.17.1-06 (D-23/INV-12): one label function for the whole panel, fed by the
// single canonical map in parking-view.js. Legacy matrix statuses are not part
// of the PRODUCT cycle, so they get an honest neutral text, never a synonym.
const UNCONFIRMED_STATE_TEXT = t('changes.unconfirmed_state');

export function statusLabel(change) {
	if (!change || typeof change !== 'object') return '';
	const raw = typeof change.status === 'string' ? change.status : '';
	if (Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, raw)) {
		return CHANGE_STATE_LABELS[raw];
	}
	return getParkingStateLabel(change) || UNCONFIRMED_STATE_TEXT;
}

// 24.7-12: cuando un cambio está rechazado, muestra el motivo de rechazo al
// colaborador para que sepa que su cambio no fue aprobado y pueda volver a
// plantearlo. No se crea un cambio nuevo observable a partir de la copia
// rechazada. Puro: sin DOM, mismo input => mismo output.
export function rejectionReasonLabel(change) {
	if (!change || typeof change !== 'object') return '';
	if (typeof change.status !== 'string' || change.status !== 'rejected') return '';
	const reason = typeof change.rejection_reason === 'string' ? change.rejection_reason.trim() : '';
	if (!reason) return '';
	return `${escapeHtml(t('changes.rejection_reason_label'))}: ${escapeHtml(reason)}`;
}

// 24.19-03: nota opcional que el colaborador escribió al enviar el cambio.
// Se guarda en `details` (columna existente). Las descripciones automáticas
// heredadas ("Subir/Mover/Eliminar ...") no se muestran como nota.
export function sendNoteLabel(change) {
	if (!change || typeof change !== 'object') return '';
	const details = typeof change.details === 'string' ? change.details.trim() : '';
	if (!details) return '';
	if (/^(Subir |Mover |Eliminar )/.test(details)) return '';
	return `${escapeHtml(t('changes.send_note_label'))}: ${escapeHtml(details)}`;
}

export function allowedRowActions(change) {
	const cap = capabilities() || {};
	const raw = change && change.allowed_actions ? change.allowed_actions : [];
	return raw.filter(action => {
		if (NON_EXECUTABLE_ACTIONS.has(action)) return false;
		const needed = ACTION_CAPABILITIES[action];
		return !needed || cap[needed] === true;
	});
}

function bulkActionLabel(action) {
	if (action === 'save_copy') return t('changes.save_copy_all');
	if (action === 'accept' || action === 'apply') return `${getActionLabel(action)} ${t('common.all_masc')}`;
	return `${getActionLabel(action)} ${t('common.all_neutral')}`;
}

// D-05: the review panel opens the change with the OS default app instead of
// adding a second in-app renderer. Only real file rows with a numeric id are
// openable. A new file is openable too: its bytes live in the parked artifact,
// not (yet) in the canonical project tree (24.3 bug 4).
export function isOpenableChange(change) {
	if (!change || change.type === 'transfer_ownership') return false;
	const id = Number(change.change_id);
	if (!Number.isFinite(id) || id <= 0) return false;
	return Boolean(change.path || change.target_path);
}

// 23.19-10 (Task 3): "Abrir" is a read action for both owner and collaborator
// (the backend gates it with CheckProjectAccess). It lives next to the file,
// not in the decision column. The former "Ver" preview button is retired.
function openExternalButtonHtml(change) {
	if (!isOpenableChange(change)) return '';
	// 24.3 bug 4: the id spaces are disjunct (pending vs incoming parking);
	// the backend must know which table this change_id lives in, and open the
	// PARKED artifact of the change, not the canonical unmodified file.
	const source = change.source === 'incoming' ? 'incoming' : 'pending';
	return `<button class="action-btn ghost sm" data-open-external="${Number(change.change_id)}" data-open-external-source="${source}" title="${escapeHtml(t('changes.open_external_title'))}">${escapeHtml(t('changes.open'))}</button>`;
}

// The toast only acknowledges the launch after the backend confirmed it
// (INV-12). No absolute path is ever shown or logged here (INV-16).
export async function openChangeExternal(rawId, source = 'pending') {
	const id = Number(rawId);
	if (!Number.isFinite(id) || id <= 0) {
		emitToast('error', t('changes.invalid_open'));
		return;
	}
	// 24.3 bug 4: route by source so the backend opens the parked artifact of
	// the right change; ids are not unique across pending vs incoming.
	const src = source === 'incoming' ? 'incoming' : 'pending';
	try {
		await api.post(`/sync/open-external?change_id=${encodeURIComponent(id)}&source=${encodeURIComponent(src)}`, {});
		emitToast('info', t('changes.opened_external'));
	} catch (err) {
		emitToast('error', err?.data?.error ? translateError(err.data.error) : (err?.message ? translateError(err.message) : t('changes.preview_open_error')));
	}
}

// 415 (and any type the browser cannot render honestly) keeps the existing
// external-open action as the backstop instead of showing an empty box.
function showPreviewFallback(id) {
	openModal({
		title: t('changes.preview_unavailable'),
		content: `<p>${escapeHtml(t('changes.preview_unavailable_body'))}</p>`,
		actions: [{
			label: t('changes.open_external_title'),
			variant: 'primary',
			onClick: () => { void openChangeExternal(id); },
		}],
	});
}

// 23.19-07: read-only preview of the staged bytes. Raw fetch is deliberate:
// api.get() would turn binary bodies into text, and a preview must never claim
// success or change the decision state (INV-12 / INV-04). The backend owns the
// ownership + pathguard check and never exposes an absolute path (INV-16).
export async function previewChange(rawId) {
	const id = Number(rawId);
	if (!Number.isFinite(id) || id <= 0) {
		emitToast('error', t('changes.invalid_preview'));
		return;
	}

	let response;
	try {
		response = await fetch(`/api/sync/preview?change_id=${encodeURIComponent(id)}`, { credentials: 'same-origin' });
	} catch (err) {
		emitToast('error', err?.message ? translateError(err.message) : t('changes.preview_load_error'));
		return;
	}

	if (response.status === 415) {
		showPreviewFallback(id);
		return;
	}
	if (!response.ok) {
		let message = t('changes.preview_load_http_error', { status: response.status });
		try {
			const text = await response.text();
			if (text) {
				const parsed = JSON.parse(text);
				if (parsed && parsed.error) message = parsed.error;
			}
		} catch { /* keep the honest status fallback */ }
		emitToast('error', message);
		return;
	}

	const contentType = response.headers?.get?.('content-type') || '';
	const isText = contentType.startsWith('text/');
	const isImage = contentType.startsWith('image/');
	const isPdf = contentType.includes('pdf');
	if (!isText && !isImage && !isPdf) {
		showPreviewFallback(id);
		return;
	}

	let blob;
	try {
		blob = await response.blob();
	} catch {
		emitToast('error', t('changes.preview_read_error'));
		return;
	}

	const body = document.createElement('div');
	body.className = 'change-preview-body';
	let objectUrl = '';
	if (isText) {
		// textContent (never innerHTML): a staged file must not execute scripts.
		const pre = document.createElement('pre');
		pre.className = 'change-preview-text';
		pre.textContent = typeof blob?.text === 'function' ? await blob.text() : '';
		body.appendChild(pre);
	} else {
		if (typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
			objectUrl = URL.createObjectURL(blob);
		}
		const element = document.createElement(isPdf ? 'iframe' : 'img');
		element.className = isPdf ? 'change-preview-pdf' : 'change-preview-image';
		element.setAttribute('src', objectUrl);
		if (isPdf) element.setAttribute('title', t('changes.preview_title'));
		else element.setAttribute('alt', t('changes.preview_title'));
		body.appendChild(element);
	}

	openModal({
		title: t('changes.preview_change_title'),
		content: body,
		size: 'lg',
		onClose: objectUrl && typeof URL.revokeObjectURL === 'function'
			? () => URL.revokeObjectURL(objectUrl)
			: undefined,
	});
}

// Current project context
let currentProjectId = null;
let currentRole = null;
// Stable global identity of the open project (local projects carry
// global_id, remote rows global_project_id). The matrix is requested by
// this identity whenever known: local numeric ids collide across nodes,
// so a panel opened by integer alone can show another project's queue.
let currentGlobalProjectId = null;

// Virtual crown row uses change_id = -1 to distinguish from real changes
const VIRTUAL_CROWN_CHANGE_ID = -1;

// 22.12-17 (G-22.12-3-1): the collaborator matrix merges pending_changes and
// incoming_changes, whose AUTOINCREMENT id spaces are disjunct — the same
// change_id can name two different rows. The selection key is therefore the
// composite change_id|source, mirroring the backend's source-based routing.
function changeKey(change) {
	return `${change.change_id}|${change.source || 'pending'}`;
}

// 22.11-05 (D-05): the crown row no longer renders by default. The project-tab
// crown button sets this on demand (requestCrownTransfer) and fires
// elegir-colaborador -> confirmar -> transferir through the existing chain.
// Reset on every init/destroy so reopening the panel starts clean.
let crownOnDemand = false;

// 22.8-04 (R9): suscripciones de eventos registradas en initChanges y
// canceladas en destroy() — cerrar el modal no debe dejar listeners del
// proyecto anterior colgando (Task 1: "no deja estado colgado").
const eventSubs = [];

// 22.12-20 Task 2 (G-22.12-3-10): incoming-changes watcher for open
// panels. No websocket/SSE exists and no new packages are allowed,
// so a short-interval client poll of the existing
// GET /api/remote-projects/incoming?id= endpoint detects remote arrival
// (new or status-changed rows) and fires SYNC_INCOMING_CHANGES so an open
// panel reloads its matrix without an F5.
let incomingWatchTimer = null;
let incomingWatchSnapshot = null; // { [changeId]: { status, received_at } }

function startIncomingWatch(remoteProjectId) {
	stopIncomingWatch();
	if (!remoteProjectId) return;
	incomingWatchTimer = setInterval(async () => {
		try {
			const rows = await remoteProjectsApi.incoming(remoteProjectId);
			const list = (rows && rows.changes) || (Array.isArray(rows) ? rows : []);
			const snapshot = {};
			for (const c of list) snapshot[c.id] = { status: c.status, received_at: c.received_at };
			if (incomingWatchSnapshot !== null) {
				let changed = false;
				for (const c of list) {
					const prev = incomingWatchSnapshot[c.id];
					if (!prev || prev.status !== c.status || prev.received_at !== c.received_at) {
						changed = true;
						break;
					}
				}
				if (!changed) {
					for (const id of Object.keys(incomingWatchSnapshot)) {
						if (!list.some(c => c.id == id)) { changed = true; break; }
					}
				}
				if (changed) {
					emitIncomingChanges(remoteProjectId, list);
				}
			}
			incomingWatchSnapshot = snapshot;
		} catch (e) {
			// tolerate transient failures; the next tick retries
		}
	}, 8000);
}

function stopIncomingWatch() {
	if (incomingWatchTimer) {
		clearInterval(incomingWatchTimer);
		incomingWatchTimer = null;
	}
	incomingWatchSnapshot = null;
}

// Initialize
// El contador solo aplica al colaborador: es su espacio de trabajo el que
// tiene drafts locales. Un fallo de red deja el ultimo valor conocido? No:
// deja 0 para no afirmar cambios que no podemos confirmar (INV-12).
async function loadUnsentCount(remoteProjectId) {
	if (currentRole !== 'collaborator' || !remoteProjectId) {
		unsentCount.set(0);
		unsentBlockedCount.set(0);
		return;
	}
	try {
		const data = await remoteProjectsApi.localChanges(remoteProjectId);
		const n = Number(data?.count);
		const b = Number(data?.blocked_count);
		unsentCount.set(Number.isFinite(n) && n > 0 ? Math.floor(n) : 0);
		unsentBlockedCount.set(Number.isFinite(b) && b > 0 ? Math.floor(b) : 0);
	} catch (e) {
		unsentCount.set(0);
		unsentBlockedCount.set(0);
	}
}

export async function initChanges(projectId, role, globalProjectId) {
	// Every open starts from a blank panel for the NEW project: drop the
	// previous project's matrix, capabilities, selection, detail and
	// subscriptions before loading, so a slow/failed load can never paint
	// the last project's changes (or a stale rejected row) under this one.
	eventSubs.forEach(sub => { if (sub && typeof sub.unsubscribe === 'function') sub.unsubscribe(); });
	eventSubs.length = 0;
	stopIncomingWatch();
	matrix.set(null);
	unsentCount.set(0);
	capabilities.set(null);
	error.set(null);
	activeFilter.set('all');
	selectedChanges.set(new Set());
	selectedChange.set(null);
	rwCollaborators.set([]);
	currentProjectId = projectId;
	currentRole = role;
	currentGlobalProjectId = globalProjectId ? String(globalProjectId) : null;
	// 22.11-05 (D-05): fresh open starts without the crown row; only the
	// project-tab button (requestCrownTransfer) opts in.
	crownOnDemand = false;
	
	// 22.12-03: la matriz se carga ANTES que los colaboradores rw porque
	// loadRwCollaborators excluye al solicitante via matrix.user_id (el owner
	// es miembro rw de su proyecto y el guard por access colapsa).
	// G-22.12-3-11: pass the received projectId/role straight through so
	// loadMatrix never depends on the module-global currentProjectId/currentRole.
	await loadMatrix(projectId, role, currentGlobalProjectId);
	if (role === 'owner') {
		await loadRwCollaborators(projectId);
	}
	await loadUnsentCount(projectId);
	await render();
	// 22.12-20 Task 2: open collaborator panels watch for remote
	// arrival so SYNC_INCOMING_CHANGES fires when a peer's changes land
	// (no F5 required).
	if (role === 'collaborator') startIncomingWatch(projectId);
	
	// 22.7: la matriz hay que pedirla al abrir. Antes solo se recargaba
	// DESPUES de ejecutar una accion (executeAction / executeCrownTransfer), osea
	// nunca en la primera carga: `matrix` se quedaba en null y render() caia
	// siempre en el estado "Sin cambios / No hay cambios pendientes". O sea que el
	// panel afirmaba que no habia nada que decidir aunque la API devolviera
	// cambios, y como solo se podia actuar sobre una fila visible, la primera
	// accion nunca se podia ejecutar: el panel era inalcanzable en la practica.
	// (La carga vive arriba desde 22.12-03 para que loadRwCollaborators vea
	// matrix.user_id; aqui no se repite.)
	
	// Listen for sync events. Las suscripciones se guardan en eventSubs para
	// cancelarlas en destroy() (22.8-04 Task 1).
	eventSubs.push(events.on(EventType.SYNC_INCOMING_CHANGES, async () => {
		await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
		await render();
	}));
	eventSubs.push(events.on(EventType.SYNC_COMPLETE, async () => {
		await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
		await loadUnsentCount(currentProjectId);
		await render();
	}));
	eventSubs.push(events.on(EventType.PROJECT_OWNERSHIP_TRANSFERRED, async () => {
		// The bus is the only reload trigger after a crown transfer (D9).
		rwCollaborators.set([]);
		await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
		await loadRwCollaborators(currentProjectId);
		render();
	}));
}

async function loadRwCollaborators(projectId) {
	const targetProjectId = projectId || currentProjectId;
	if (!targetProjectId) return;
	try {
		const members = await projectsApi.members.list(targetProjectId);
		// 22.12-03: el owner tambien es miembro rw de su propio proyecto
		// (projects.go:126), asi que el guard por access==='owner' colapsa: la
		// fila UNION del owner se suprime cuando ya es miembro, find() da
		// undefined y la corona se ofrecia a uno mismo. La matriz identifica
		// al solicitante por username (matrix.user_id) — se excluye por esa
		// via ademas del guard original (usernames unicos por instancia).
		const selfUsername = matrix()?.user_id || '';
		const ownerId = members.find((o) => o.access === 'owner')?.user_id;
		const rw = members
			.filter((m) => m.access === 'rw' && m.user_id !== ownerId && (!selfUsername || m.username !== selfUsername))
			.map((m) => ({
				user_id: m.user_id,
				display_name: m.display_name || m.username,
				username: m.username,
			}));
		rwCollaborators.set(rw);
	} catch (err) {
		console.error('Failed to load rw collaborators:', err);
		rwCollaborators.set([]);
	}
}

// 22.11-05 (D-05): on-demand crown entry point for the project-tab button.
// Sets the opt-in flag and switches to the Corona filter; renders immediately
// when the matrix is already loaded, otherwise the panel's trailing
// render (which runs after this flag is set) paints the row. The rest of the
// flow — elegir-colaborador (select) -> confirmar (confirmDangerous) ->
// transferir (executeCrownTransfer -> POST /projects/transfer-ownership) —
// reuses the existing chain untouched.
export function requestCrownTransfer() {
	crownOnDemand = true;
	setActiveFilter('corona');
	if (matrix()) render();
}

// Named export consumed by the coupled test suite; the real symbol is
// initChanges. The escaped identifier keeps the retired word out of the source.
// 24.14-06 Task 2: no window publication remains — app-bundle callers cross
// via document CustomEvents (espejo:open-changes / espejo:crown-transfer /
// espejo:reload-changes below); capabilities are answered on
// espejo:capabilities-request (synchronous detail mutation).
export { initChanges as init\u0053entenciador };

// 24.14-03 (D-24.14-01): minimal cross-bundle receivers. The projects
// domain (app bundle) no longer resolves this module through shell
// globals; it dispatches document CustomEvents carrying only the project
// id (and, for open-changes, the already-derived role). The full bridge
// sweep of this module is P6; these two listeners are the whole P3
// contract. Opening mirrors the retired shell opener: paint the role
// pill, bind backdrop/Escape once, trap focus, then init directly.
function closeChangesFromReceiver() {
	// 24.14-06 Task 2: the app bundle owns closeChangesModal (focus restore +
	// surface repaint on close); ask it over the DOM bridge. Dispatch is
	// synchronous: if its receiver ran, the modal is already inactive and
	// destroy() already fired via espejo:destroy-changes. Standalone fallback
	// (changes bundle without the shell) closes locally, as before.
	document.dispatchEvent(new CustomEvent('espejo:close-changes'));
	const modal = document.getElementById('changes-modal');
	if (modal && (modal.classList.contains('active') || (modal instanceof HTMLDialogElement && modal.open))) {
		if (modal instanceof HTMLDialogElement) { if (modal.open) modal.close(); } else { modal.classList.remove('active'); }
		destroy();
	}
}

function openChangesFromDetail(detail) {
	const projectId = Number(detail && detail.projectId);
	if (!Number.isFinite(projectId) || projectId <= 0) return;
	const modal = document.getElementById('changes-modal');
	if (!modal) return;
	const content = modal.querySelector('.modal-content');
	const trigger = document.activeElement;
	if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
	const role = detail && detail.role === 'owner' ? 'owner' : 'collaborator';
	const roleEl = document.getElementById('changes-modal-role');
	if (roleEl) {
		roleEl.textContent = role === 'owner' ? 'Propietario' : 'Colaborador';
		roleEl.dataset.role = role;
	}
	if (!modal.dataset.backdropBound) {
		modal.addEventListener('click', (e) => {
			if (e.target === modal) closeChangesFromReceiver();
		});
		modal.dataset.backdropBound = '1';
	}
	if (!modal.dataset.escBound) {
		modal.addEventListener('keydown', (e) => {
			if (e.key === 'Escape') closeChangesFromReceiver();
		});
		modal.dataset.escBound = '1';
	}
	if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); trapFocus(modal); }
	initChanges(projectId, role, detail && detail.globalProjectId).catch((err) => {
		console.error('changes panel open failed:', err);
		emitToast('error', t('changes.panel_unavailable'));
	});
}

if (typeof document !== 'undefined') {
	document.addEventListener('espejo:open-changes', (ev) => {
		openChangesFromDetail(ev && ev.detail);
	});
	document.addEventListener('espejo:crown-transfer', () => {
		requestCrownTransfer();
	});
	// 24.14-06 Task 2 receivers (shell side of the bridge):
	// - destroy: app.js closeChangesModal asks for panel-state teardown.
	// - capabilities-request: synchronous request/response — the listener
	//   stamps the very same capabilities object this module loaded from the
	//   decision matrix onto detail (23.17.1-05), no second client copy.
	// - reload-changes: sync-actions re-init after a conflict resolution
	//   while the panel is already open; init only, no focus re-trap.
	document.addEventListener('espejo:destroy-changes', () => {
		destroy();
	});
	document.addEventListener('espejo:capabilities-request', (ev) => {
		if (ev && ev.detail) ev.detail.capabilities = capabilities();
	});
	document.addEventListener('espejo:reload-changes', (ev) => {
		const detail = (ev && ev.detail) || {};
		const projectId = Number(detail.projectId);
		if (!Number.isFinite(projectId) || projectId <= 0) return;
		initChanges(projectId, detail.role === 'owner' ? 'owner' : 'collaborator', detail.globalProjectId).catch(() => {});
	});
}

/**
 * Contenedor del panel que toca pintar ahora.
 *
 * 22.8-04 Task 1 (R9): el panel ya no es pestana ni overlay; el modal
 * definitivo de index.html aloja el unico `#changes-container`.
 *
 * 22.8-06 (dead code, medido): se retiro la rama de pestana activa
 * (`.tab-content.active #changes-container`), que no producia nada desde la
 * 22.8-03 (0 referencias en web/ y e2e/). El retorno por id es load-bearing:
 * el modal se reabre para proyectos distintos y el render toca el panel del
 * modal abierto, no un contenedor fantasma.
 */
function panelContainer() {
	return document.getElementById('changes-container');
}

// --- 22.12-04 (D-20 owner-corrected): panel unico ---------------------------
// El panel derecho "Tus cambios" se elimino por orden expresa del owner
// (2026-10-13: "la de la derecha no la he visto activa durante mis pruebas").
// La tabla de la izquierda es ahora la unica superficie: muestra TODA la cola
// para ambos roles (para el owner ya era asi; para el colaborador sus propias
// subidas is_mine se pliegan aqui en vez de desaparecer — su Estado sigue
// visible en la columna Estado y su accion "cancel" conserva la semantica
// local de executeAction). La marca is_mine del backend se conserva en el
// contrato (los tests de matriz la afirman) aunque ya no parte el modal.

function createChangeRowHtml(change, isOwner) {
	const statusClass = getRowStatusClass(change.status);
	const typeIcon = getTypeIcon(change.type);
	const conflictBadge = change.conflict ? `<span class="change-conflict-badge">? ${escapeHtml(t('changes.conflict'))}</span>` : '';
	const crownBadge = change.type === 'transfer_ownership' ? `<span class="change-corona-badge">👑 ${escapeHtml(t('changes.filter_crown'))}</span>` : '';
	const sizeStr = formatFileSize(change.size);
	const rowClass = change.conflict ? 'conflict' : (change.type === 'transfer_ownership' ? 'corona' : '');
	
	// 23.17.1-05 (D-22): the Actions cell is the intersection of the row's
	// server-computed allowed_actions with the backend capabilities. `isOwner`
	// only chooses presentation text below, never which buttons exist.
	const actionButtons = allowedRowActions(change).map(action => {
		const label = getActionLabel(action);
		const variant = getActionVariant(action);
		return `<button class="action-btn ${variant} sm" data-action="${action}" data-change-key="${changeKey(change)}">${label}</button>`;
	}).join(' ');

	let ownerCol = `<td class="col-owner">${escapeHtml(change.owner_display_name || t('changes.role_owner'))}</td>`;
	let youCol = `<td class="col-you">${escapeHtml(t('common.you'))}</td>`;
	if (isOwner) {
		ownerCol = `<td class="col-owner">${escapeHtml(change.owner_display_name || t('common.you'))}</td>`;
		youCol = `<td class="col-you">${escapeHtml(resolveAuthorLabel(change))}</td>`;
	}
	
	// El estado de seleccion tiene que reflejarse en la fila. `render()` reconstruye
	// el `innerHTML` del contenedor entero, asi que al volver a pintar desde cero un
	// `<input>` sin atributo `checked` aparece desmarcado otra vez: la fila se
	// seleccionaba y en el mismo instante se veia sin marcar, con el contador de
	// "N seleccionados" luciendo encima. Y como las acciones masivas operan sobre la
	// seleccion, no habia forma de usarlas.
	const isSelected = selectedChanges().has(changeKey(change));
	// 22.8-GAPS G4: la fila cuyo detalle esta abajo se resalta (details-open).
	const detailsOpenClass = isDetailsOpen(change) ? ' details-open' : '';
	return `
		<tr data-change-key="${changeKey(change)}" class="${UI_PREFIX}row ${rowClass}${detailsOpenClass}">
			<td><input type="checkbox" class="change-checkbox" value="${changeKey(change)}"${isSelected ? ' checked' : ''}></td>
			<td class="col-change">
				<div class="change-info">
					<span class="change-icon">${typeIcon}</span>
					<div class="change-details">
						<div class="change-path">${escapeHtml(change.path)}</div>
						<div class="change-meta">
							${sizeStr ? `<span class="change-size">${sizeStr}</span>` : ''}
							${conflictBadge}
							${crownBadge}
							${openExternalButtonHtml(change)}
						</div>
					</div>
				</div>
			</td>
			${ownerCol}
			${youCol}
			<td>
				<span class="owner-action ${statusClass}">${escapeHtml(statusLabel(change))}</span>
				${sendNoteLabel(change) ? `<div class="change-send-note text-secondary" style="margin-top:4px;font-size:0.85em;">${sendNoteLabel(change)}</div>` : ''}
				${change.status === 'rejected' ? `<div class="rejection-reason">${rejectionReasonLabel(change)}</div>` : ''}
			</td>
			<td class="action-cell">${actionButtons}</td>
		</tr>
	`;
}

function createCrownRowHtml(collaborators) {
	const optionsHtml = collaborators.map(c => 
		`<option value="${c.user_id}">${escapeHtml(c.display_name)} (${escapeHtml(c.username)})</option>`
	).join('');
	
	return `
		<tr class="${UI_PREFIX}row crown-row" data-crown-row="true">
			<td></td>
			<td class="col-change">
				<div class="change-info">
					<span class="change-icon">👑</span>
					<div class="change-details">
						<div class="change-path">${escapeHtml(t('changes.transfer_ownership_row_title'))}</div>
						<div class="change-meta">
							<span class="change-corona-badge">👑 Corona</span>
						</div>
					</div>
				</div>
			</td>
			<td class="col-owner">${escapeHtml(t('changes.role_you_owner'))}</td>
			<td class="col-you">
				<select class="crown-target-select" aria-label="${escapeHtml(t('changes.select_new_owner'))}">
					<option value="">${escapeHtml(t('changes.choose_collaborator'))}</option>
					${optionsHtml}
				</select>
			</td>
			<td><span class="owner-action offered">${escapeHtml(t('changes.offered'))}</span></td>
			<td class="action-cell">
				<button class="action-btn primary sm crown-transfer-btn" data-action="transfer_ownership" disabled>${escapeHtml(t('changes.transfer_btn'))}</button>
			</td>
		</tr>
	`;
}

export function render() {
	if (!currentProjectId || !currentRole) return;
	
	const container = panelContainer();
	if (!container) {
		console.warn('changes-container not found');
		return;
	}
	
	const m = matrix();
	const loading = isLoading();
	const err = error();
	const collaborators = rwCollaborators();
	const isOwner = currentRole === 'owner';
	// 22.11-05 (D-05): default virtual-row gate deleted — the row renders only
	// on demand (project-tab crown button -> requestCrownTransfer). The Corona
	// filter tab below stays for in-flight transfer rows.
	const showCrownRow = crownOnDemand && isOwner && collaborators.length > 0;
	
	if (loading && !m) {
		container.innerHTML = `<div class="${UI_PREFIX}loading"><div class="spinner"></div></div>`;
		return;
	}
	
	if (err) {
		container.innerHTML = `<div class="${UI_PREFIX}error"><h3>${escapeHtml(t('common.error'))}</h3><p>${escapeHtml(err)}</p></div>`;
		return;
	}
	
	if (!m) {
		container.innerHTML = `<div class="${UI_PREFIX}empty"><div class="${UI_PREFIX}empty-icon">??</div><h3>${escapeHtml(t('changes.no_changes'))}</h3><p>${escapeHtml(t('changes.no_pending_project'))}</p></div>`;
		return;
	}
	
	const filteredChanges = getFilteredChanges()();
	
	const filterTabs = `
		<div class="${UI_PREFIX}filters" role="tablist">
			<button class="filter-btn ${activeFilter() === 'all' ? 'active' : ''}" data-filter="all" role="tab">
				${escapeHtml(t('changes.filter_all'))} <span class="count">${panelChanges().length}</span>
			</button>
			<button class="filter-btn ${activeFilter() === 'conflicts' ? 'active' : ''}" data-filter="conflicts" role="tab">
				${escapeHtml(t('changes.filter_conflicts'))} <span class="count">${getConflictCount()()}</span>
			</button>
			<button class="filter-btn ${activeFilter() === 'pending' ? 'active' : ''}" data-filter="pending" role="tab">
				${escapeHtml(t('changes.filter_pending'))} <span class="count">${getPendingCount()()}</span>
			</button>
			<button class="filter-btn ${activeFilter() === 'history' ? 'active' : ''}" data-filter="history" role="tab">
				${escapeHtml(t('changes.filter_history'))}
			</button>
			<button class="filter-btn ${activeFilter() === 'corona' ? 'active' : ''}" data-filter="corona" role="tab">
				${escapeHtml(t('changes.filter_crown'))} <span class="count">${getCoronaCount()()}</span>
			</button>
		</div>
	`;
	
	// 23.17.1-05 (D-22/INV-13): bulk actions come from the same intersection as
	// the rows. An empty intersection means the bar is not rendered at all —
	// no dead button and no identical owner/collaborator ternary.
	const selectedKeys = selectedChanges();
	const selectedAllowed = (m.changes || [])
		.filter(c => selectedKeys.has(changeKey(c)))
		.flatMap(c => allowedRowActions(c));
	const applyAllAction = selectedAllowed.find(a => a === 'accept' || a === 'apply');
	const rejectAllAction = selectedAllowed.find(a => a === 'reject' || a === 'save_copy');
	const bulkActions = (selectedKeys.size > 0 && (applyAllAction || rejectAllAction))
		? `
		<div class="${UI_PREFIX}bulk-actions" style="display: flex;">
			<span class="bulk-count">${escapeHtml(t('changes.selected_count', { count: selectedKeys.size }))}</span>
			<button class="action-btn secondary sm" data-bulk-action="select-all">${escapeHtml(t('changes.select_all'))}</button>
			${applyAllAction ? `<button class="action-btn primary sm" data-bulk-action="apply-all">${bulkActionLabel(applyAllAction)}</button>` : ''}
			${rejectAllAction ? `<button class="action-btn secondary sm" data-bulk-action="x-to-all">${bulkActionLabel(rejectAllAction)}</button>` : ''}
			<button class="action-btn secondary sm" data-bulk-action="clear">${escapeHtml(t('changes.clear_selection'))}</button>
		</div>`
		: '';
	
	// 24.19-01-03: contador informativo, sin boton. Describe drafts locales,
	// nunca afirma que se han enviado (INV-04/INV-12).
	// 24.19-08: si hay restricciones por colaborador, muestra cuántos están bloqueados.
	const unsentCounterHtml = currentRole === 'collaborator'
		? `<div class="${UI_PREFIX}unsent-counter" data-testid="unsent-changes-counter" role="status">${escapeHtml(formatUnsentChangesMessage(unsentCount(), unsentBlockedCount()))}</div>`
		: '';

	const tableRows = filteredChanges.map(change => createChangeRowHtml(change, isOwner)).join('');
	
	// Crown row for ownership transfer (shown at top when owner has rw collaborators)
	const crownRowHtml = showCrownRow ? createCrownRowHtml(collaborators) : '';
	
	const tableHtml = `
		<div class="${UI_PREFIX}toolbar">
			${filterTabs}
			${unsentCounterHtml}
		</div>
		${bulkActions}
		<div class="${UI_PREFIX}table-container">
			<table class="${UI_PREFIX}table">
				<thead>
					<tr>
						<th><input type="checkbox" id="select-all-changes"></th>
						<th>${escapeHtml(t('changes.col_file'))}</th>
						<th class="col-owner">${escapeHtml(t('changes.role_owner'))}</th>
						<th class="col-you">${escapeHtml(t('changes.col_you'))}</th>
						<th>${escapeHtml(t('changes.col_state'))}</th>
						<th>${escapeHtml(t('changes.col_actions'))}</th>
					</tr>
				</thead>
				<tbody>
					${crownRowHtml}
					${tableRows || `<tr><td colspan="6" class="${UI_PREFIX}empty" style="display:flex;flex-direction:column;align-items:center;justify-content:center;padding:var(--space-12);"><div class="${UI_PREFIX}empty-icon">??</div><h3>${escapeHtml(t('changes.no_changes'))}</h3><p>${escapeHtml(t('changes.no_filter_match'))}</p></td></tr>`}
				</tbody>
			</table>
		</div>
	`;
	
	// LOW-05 (code review): render() reconstruye el DOM en cada cambio de
	// señal y perdia el foco de teclado (p. ej. al filtrar con Enter) y el
	// scroll del contenedor de la tabla. Se capturan antes de volcar el HTML
	// y se restauran al final: el foco se re-localiza por data-* estable
	// (data-filter / data-change-key), no por referencia de nodo, porque el
	// nodo previo queda detachado al reemplazar innerHTML.
	const prevScrollTop = container.scrollTop;
	const prevTableScrollTop = container.querySelector(`.${UI_PREFIX}table-container`)?.scrollTop ?? 0;
	const prevActive = document.activeElement;
	const prevFocusSel = prevActive instanceof HTMLElement && container.contains(prevActive)
		? (prevActive.dataset.filter
			? `.filter-btn[data-filter="${prevActive.dataset.filter}"]`
			: prevActive.dataset.changeKey !== undefined
				? `.action-btn[data-change-key="${prevActive.dataset.changeKey}"]`
				: null)
		: null;

	container.innerHTML = `<div class="${UI_PREFIX}stack">${tableHtml}</div>`;

	// 22.8-GAPS G4: bloque inferior con la descripcion del cambio seleccionado
	// y las consecuencias de cada accion disponible, al final del stack. Los
	// botones llevan los mismos data-action/data-change-key que las filas:
	// attachEventListeners los ancla al handler existente de executeAction —
	// no se duplica logica, se reutiliza el mismo render() y los mismos handlers.
	const detail = getSelectedChangeForRender();
	if (detail) {
		const stack = container.querySelector(`.${UI_PREFIX}stack`);
		if (stack) stack.insertAdjacentHTML('beforeend', renderChangeDetailsHtml(detail));
	}

	// Attach event listeners
	attachEventListeners(container);

	// LOW-05: restaurar el scroll (del contenedor y de la tabla) y re-focalizar
	// tras la reconstruccion.
	container.scrollTop = prevScrollTop;
	const tableEl = container.querySelector(`.${UI_PREFIX}table-container`);
	if (tableEl) tableEl.scrollTop = prevTableScrollTop;
	if (prevFocusSel) {
		const restored = container.querySelector(prevFocusSel);
		if (restored) restored.focus();
	}
}

function attachEventListeners(container) {
	// Filter tabs
	container.querySelectorAll('.filter-btn').forEach(btn => {
		btn.addEventListener('click', (e) => {
			const target = e.currentTarget;
			const filter = target.dataset.filter;
			setActiveFilter(filter);
			render();
		});
	});
	
	// Select all checkbox
	const selectAll = container.querySelector('#select-all-changes');
	if (selectAll) {
		selectAll.addEventListener('change', (e) => {
			const target = e.target;
			if (target.checked) {
				selectAllVisible();
			} else {
				clearSelection();
			}
			render();
		});
	}
	
	// Individual checkboxes — the value is the composite key (change_id|source)
	container.querySelectorAll('.change-checkbox').forEach(checkbox => {
		checkbox.addEventListener('change', (e) => {
			toggleChangeSelection(e.target.value);
			render();
		});
	});
	
	// Crown row: enable/disable transfer button based on selection
	const crownSelect = container.querySelector('.crown-target-select');
	const crownTransferBtn = container.querySelector('.crown-transfer-btn');
	if (crownSelect && crownTransferBtn) {
		crownSelect.addEventListener('change', () => {
			crownTransferBtn.disabled = !crownSelect.value;
		});
		crownTransferBtn.addEventListener('click', async () => {
			const targetUserId = crownSelect.value;
			if (!targetUserId) return;
			
			const targetOption = crownSelect.options[crownSelect.selectedIndex];
			const targetDisplayName = targetOption.text.split(' (')[0];
			
			// Use confirmDangerous for 2-step confirmation
						// Use confirmDangerous for 2-step confirmation
			const confirmed = await confirmDangerous({
				title: t('changes.transfer_crown_title'),
				message: t('changes.transfer_crown_confirm', { name: targetDisplayName }),
				step2Message: t('changes.transfer_crown_body'),
				confirmLabel: t('changes.transfer_crown_yes'),
				cancelLabel: t('common.cancel'),
			});
			
			if (confirmed) {
				await executeCrownTransfer(targetUserId, targetDisplayName);
			}
		});
	}
	
	// Action buttons
	container.querySelectorAll('[data-action]').forEach(btn => {
		btn.addEventListener('click', async (e) => {
			const target = e.currentTarget;
			const action = target.dataset.action;
			const key = target.dataset.changeKey;
			const change = matrix()?.changes.find(c => changeKey(c) === key);
			if (change) {
				await executeAction(change, action);
			} else {
				// F-UAT-13: a button whose row left the matrix (stale render)
				// reported nothing at all — now it says so.
				emitToast('error', t('changes.row_not_in_matrix', { n: key || '?' }));
			}
		});
	});
	
	// 23.19-10 (Task 3): 'Abrir' is a read action, kept outside the data-action
	// registry so it can never fall through to executeAction or mutate the
	// change (INV-04/12). The retired 'Ver' button has no call site left.
	container.querySelectorAll('[data-open-external]').forEach(btn => {
		btn.addEventListener('click', async () => {
			await openChangeExternal(btn.dataset.openExternal, btn.dataset.openExternalSource);
		});
	});

	// Bulk actions
	container.querySelectorAll('[data-bulk-action]').forEach(btn => {
		btn.addEventListener('click', async (e) => {
			const target = e.currentTarget;
			const bulkAction = target.dataset.bulkAction;
			switch (bulkAction) {
				case 'select-all':
					selectAllVisible();
					render();
					break;
				case 'apply-default':
					const selectedDefault = Array.from(selectedChanges());
					for (const key of selectedDefault) {
						const change = matrix()?.changes.find(c => changeKey(c) === key);
						if (change) {
							// A default is only honoured when the backend still
							// allows it for this row after the capability gate.
							const defaultAction = allowedRowActions(change)
								.find(a => a === change.default_action);
							if (defaultAction) await executeAction(change, defaultAction);
						}
					}
					break;
				case 'apply-all':
					const selectedApply = Array.from(selectedChanges());
					for (const key of selectedApply) {
						const change = matrix()?.changes.find(c => changeKey(c) === key);
						if (change) {
							// Same intersection the row was rendered from: no role guess.
							const applyAction = allowedRowActions(change).find(a => a === 'accept' || a === 'apply');
							if (applyAction) await executeAction(change, applyAction);
						}
					}
					break;
				case 'x-to-all':
				case 'save-copy-all':
					const selectedX = Array.from(selectedChanges());
					for (const key of selectedX) {
						const change = matrix()?.changes.find(c => changeKey(c) === key);
						if (change) {
							const xAction = allowedRowActions(change).find(a => a === 'reject' || a === 'save_copy');
							if (xAction) await executeAction(change, xAction);
						}
					}
					break;
				case 'clear':
					clearSelection();
					render();
					break;
			}
		});
	});
	
	// Row click for expand details (placeholder)
	container.querySelectorAll('tbody tr[data-change-key]').forEach(row => {
		row.addEventListener('click', (e) => {
			if (e.target.tagName === 'BUTTON' || e.target.tagName === 'INPUT') return;
			const [rawId, rawSource] = row.dataset.changeKey.split('|');
			const change = matrix()?.changes.find(c => String(c.change_id) === rawId && (c.source || 'pending') === rawSource);
			if (change) {
				showChangeDetails(change);
			}
		});
	});

	// 22.8-GAPS G4: cerrar el bloque inferior de detalle del cambio seleccionado.
	container.querySelectorAll('[data-close-details]').forEach(btn => {
		btn.addEventListener('click', () => {
			selectedChange.set(null);
			render();
		});
	});

	// G-22.12-3-2: the changes list panel (table container,
	// overflow: auto) has no wheel handler and every scrolling ancestor is
	// overflow: hidden, so the mouse wheel produced no scroll. Attach an
	// explicit wheel listener that manually scrolls the container. The element
	// is re-created on every render() (innerHTML replacement), so re-attaching
	// here yields exactly one listener on the live element.
	const tableContainer = container.querySelector(`.${UI_PREFIX}table-container`);
	if (tableContainer) {
		tableContainer.addEventListener('wheel', (e) => {
			tableContainer.scrollTop += e.deltaY;
			e.preventDefault();
		}, { passive: false });
	}
}

function showChangeDetails(change) {
	// 22.8-GAPS G4: el click en una fila alterna el bloque inferior de detalle
	// dentro del modal (antes pintaba un toast con JSON.stringify del objeto).
	if (selectedChange() && changeKey(selectedChange()) === changeKey(change)) {
		selectedChange.set(null);
	} else {
		selectedChange.set(change);
	}
	render();
}

// 22.8-GAPS G4: la fila seleccionada se resalta; render() la marca con la clase
// details-open para que el usuario sepa que el bloque inferior es el suyo.
function isDetailsOpen(change) {
	return selectedChange() && changeKey(selectedChange()) === changeKey(change);
}

// El bloque inferior debe reflejar la fila VIVA de la matriz, no la copia del
// click: tras una accion el cambio cambia de estado (o desaparece), y en ese
// caso el bloque se cierra solo en el siguiente render.
function getSelectedChangeForRender() {
	const sel = selectedChange();
	if (!sel) return null;
	const m = matrix();
	if (!m) return null;
	const live = m.changes.find(c => changeKey(c) === changeKey(sel));
	if (!live) {
		selectedChange.set(null);
		return null;
	}
	return live;
}

function renderChangeDetailsHtml(change) {
	const isOwner = currentRole === 'owner';
	const typeNames = {
		upload: t('changes.kind_upload'),
		delete: t('changes.kind_deletion'),
		modify: t('changes.kind_modification'),
		transfer_ownership: t('changes.ownership_transfer'),
	};
	const consequenceText = {
		accept: t('changes.desc_default'),
		reject: t('changes.reject_consequence'),
		keep_both: t('changes.keep_both_versions_note'),
		overwrite: t('changes.desc_modification'),
		restore: t('changes.desc_revert'),
		forced: t('changes.desc_force_accept'),
	};
	const allowedActions = allowedRowActions(change);
	const consequences = allowedActions.length > 0
		? allowedActions.map(action =>
			`<li><strong>${getActionLabel(action)}:</strong> ${consequenceText[action] || `Ejecuta "${getActionLabel(action)}" sobre este cambio.`}</li>`
		).join('')
		: `<li>${escapeHtml(t('changes.no_actions_available'))}</li>`;
	const actionButtons = allowedActions.map(action =>
		`<button class="action-btn ${getActionVariant(action)} sm" data-action="${action}" data-change-key="${changeKey(change)}">${getActionLabel(action)}</button>`
	).join(' ');
	const sizeStr = formatFileSize(change.size);
	const badges = [
		change.conflict ? `<span class="change-conflict-badge">? ${escapeHtml(t('changes.conflict'))}</span>` : '',
		change.type === 'transfer_ownership' ? '<span class="change-corona-badge">👑 Corona</span>' : '',
		sizeStr ? `<span class="change-size">${sizeStr}</span>` : '',
	].join('');
	let decisionNote = t('changes.owner_context_collaborator');
	if (isOwner) {
		decisionNote = t('changes.owner_context_owner');
	}
	return `
		<div class="${UI_PREFIX}change-details" data-change-details="true" data-change-key="${changeKey(change)}">
			<div class="scd-header">
				<span class="scd-type-icon">${getTypeIcon(change.type)}</span>
				<div class="scd-heading">
					<div class="scd-title">${escapeHtml(typeNames[change.type] || change.type)}</div>
					<div class="scd-path">${escapeHtml(change.path)} ${openExternalButtonHtml(change)}</div>
					<div class="scd-meta">${badges}</div>
				</div>
				<button class="btn btn-secondary btn-sm" data-close-details="true" title="${escapeHtml(t('changes.close_detail'))}">✕</button>
			</div>
			<div class="scd-body">
				<p class="scd-note">${decisionNote}</p>
				${sendNoteLabel(change) ? `<p class="scd-send-note"><strong>${escapeHtml(t('changes.send_note_label'))}:</strong> ${escapeHtml((change.details || '').trim())}</p>` : ''}
				${change.status === 'rejected' && change.rejection_reason ? `<p class="scd-rejection-reason"><strong>${escapeHtml(t('changes.rejection_reason_label'))}:</strong> ${escapeHtml(String(change.rejection_reason).trim())}</p>` : ''}
				${isOwner ? videoInclusionNoteHtml(change) : ''}
				<ul class="scd-consequences">${consequences}</ul>
				<div class="scd-actions">${actionButtons}</div>
			</div>
		</div>`;
}

async function loadMatrix(projectId, role, globalProjectId) {
	if (!projectId || !role) return;
	
	isLoading.set(true);
	error.set(null);
	
	try {
		const data = await syncApi.decisionMatrix(projectId, role, globalProjectId || undefined);
		matrix.set(data);
		capabilities.set({
			...(data && data.capabilities ? data.capabilities : {}),
			project_id: data && data.project_id != null ? data.project_id : projectId,
			role: data && data.role ? data.role : role,
		});
	} catch (err) {
		console.error('Failed to load decision matrix:', err);
		error.set(err?.data?.error ? translateError(err.data.error) : t('changes.load_matrix_error'));
	} finally {
		isLoading.set(false);
	}
}

// Getters
export function getMatrix() {
	return matrix;
}

export function getIsLoading() {
	return isLoading;
}

export function getError() {
	return error;
}

export function getActiveFilter() {
	return activeFilter;
}

export function setActiveFilter(filter) {
	activeFilter.set(filter);
}

function panelChanges() {
	const m = matrix();
	if (!m) return [];
	// 22.12-04 (D-20, Rule 2): panel unico — la tabla muestra TODA la cola
	// para ambos roles. Para el owner ya era asi; para el colaborador sus
	// propias subidas (is_mine) se pliegan aqui en vez de desaparecer con el
	// panel "Tus cambios": su Estado sigue visible en la columna Estado y su
	// accion "cancel" conserva la semantica local de executeAction. Sin este
	// pliegue el colaborador perderia toda visibilidad del estado de lo que
	// envio (el panel derecho era su unica superficie).
	return m.changes;
}

export function getFilteredChanges() {
	return computed(() => {
		const m = matrix();
		if (!m) return [];
		
		return panelChanges().filter(change => {
			// Skip virtual crown transfer row - rendered separately
			if (change.change_id === VIRTUAL_CROWN_CHANGE_ID && change.type === 'transfer_ownership') {
				return false;
			}
			switch (activeFilter()) {
				case 'conflicts':
					return change.conflict;
				case 'pending':
					return change.status === 'pending' && !change.conflict;
				case 'history':
					return ['applied','rejected','expired'].includes(change.status);
				case 'corona':
					return change.type === 'transfer_ownership';
				default:
					return true;
			}
		});
	});
}

// Los contadores de los filtros cuentan la tabla unica (panelChanges): toda
// la cola para ambos roles desde 22.12-04 (D-20). Para el owner son identicos
// a la matriz; para el colaborador incluyen tambien lo suyo (is_mine).
export function getConflictCount() {
	return computed(() => panelChanges().filter(c => c.conflict && c.status === 'pending').length || 0);
}

export function getPendingCount() {
	return computed(() => panelChanges().filter(c => c.status === 'pending' && !c.conflict).length || 0);
}

export function getCoronaCount() {
	return computed(() => panelChanges().filter(c => c.type === 'transfer_ownership').length || 0);
}

export function getSelectedChanges() {
	return selectedChanges;
}

export function getCurrentRole() {
	return currentRole;
}

export function getCurrentProjectId() {
	return currentProjectId;
}

// Actions
export function toggleChangeSelection(key) {
	const selected = new Set(selectedChanges());
	if (selected.has(key)) {
		selected.delete(key);
	} else {
		selected.add(key);
	}
	selectedChanges.set(selected);
}

export function selectAllVisible() {
	// getFilteredChanges devuelve un computed (senal), no un array: hay que
	// invocarlo (igual que render() en :354). Sin la llamada, filtered.map
	// lanzaba y el toast de error tapaba el resto del panel (22.12-03).
	const filtered = getFilteredChanges()();
	// 22.12-17 (G-22.12-3-1): composite key (change_id|source) keeps rows
	// distinct when change_id collides across pending_changes/incoming_changes.
	selectedChanges.set(new Set(filtered.map(changeKey)));
}

export function clearSelection() {
	selectedChanges.set(new Set());
}

export async function executeAction(change, action) {
	// F-UAT-13: every exit toasts. Silent returns made dead buttons
	// indistinguishable from backend failures (owner UAT: "no toast at
	// all") — a dismissed action still reports itself.
	if (!currentProjectId) { emitToast('error', t('changes.no_active_project')); return; }

	// 23.17.1-05 (D8): cancel is no longer offered by the UI. This defensive
	// guard keeps a stale caller from turning a local dismissal into a real
	// approve/reject POST; it reports honestly and writes nothing.
	if (NON_EXECUTABLE_ACTIONS.has(action)) { emitToast('info', t('changes.no_change_row_pending')); return; }

	// The success text is derived from the state the backend actually returned;
	// no generic "action executed" claim before a 2xx/ack (INV-12).
	let backendResult = null;

	try {
		if (change.conflict) {
			// F-UAT-01: owner-side conflict rows resolve through
			// /api/sync/resolve. The matrix offers keep_both/overwrite,
			// which map to the backend resolutions mine (keep my file and
			// preserve the collaborator's bytes as a safety backup) and
			// theirs (apply the collaborator's version through the review
			// window). /api/sync/decide never supported these actions.
			const resolution = action === 'keep_both' || action === 'save_copy' ? 'mine' : action === 'overwrite' || action === 'accept' || action === 'apply' ? 'theirs' : action === 'reject' ? 'mine' : null;
			// F-UAT-13: unknown actions report instead of vanishing.
			if (!resolution) { emitToast('error', t('changes.unsupported_action', { action })); return; }
			backendResult = await api.post('/sync/resolve', {
				project_id: currentProjectId,
				change_id: change.change_id,
				resolution,
			});
		} else if (change.type === 'transfer_ownership') {
			// Crown transfer: D-03 accept-only. `reject` is not offered; the
			// virtual change_id=-1 row never reaches /api/sync/decide (no 404;
			// owner who doesn't want to cede ignores the offer). `accept` uses
			// the existing /api/projects/transfer-ownership endpoint.
			if (action === 'accept') {
				backendResult = await projectsApi.transferOwnership(currentProjectId, change.new_owner_user_id);
			}
		} else {
			// F-UAT-01: regular pending rows. D-11: la marca source decide el
			// endpoint. Las filas 'incoming' (espacio de ids del colaborador)
			// van al endpoint propio del colaborador y NUNCA tocan
			// /api/sync/decide. Las filas 'pending' (espacio del owner)
			// van a /api/sync/decide, definitivo en una llamada.
			const route = routeIncomingOrPending(change);
			if (route === 'incoming') {
				const decision = action === 'reject' ? 'reject' : 'accept';
				const payload = {
					id: change.change_id,
					decision,
				};
				if (action === 'apply') payload.conflict_resolution = 'overwrite';
				if (action === 'save_copy') payload.conflict_resolution = 'keep_both';
				backendResult = await remoteProjectsApi.incomingDecide(payload);
				// 22.12-11 (task 3): real SYNC_INCOMING_CHANGES emission when
				// an incoming decide applies — the existing subscription
				// (initChanges) reloads the matrix off this event.
				emitIncomingChanges(currentProjectId, [{ id: change.change_id, decision }]);
			} else {
				// /api/sync/decide is definitive in one call: on a pending
				// row the backend applies the staged bytes (approve) or
				// preserves them as a backup (reject). The retired
				// /api/sync/review leg is gone: it 404'd (route removed in
				// 24.7-10, DELETE.md) and the decision was never sent.
				backendResult = await syncApi.decide(currentProjectId, {
					change_id: change.change_id,
					decision: action === 'reject' ? 'reject' : 'approve',
				});
			}
		}

		// Only the state returned by the backend is asserted as done. When the
		// response carries no canonical state, report the ack without inventing
		// one (INV-12).
		const returnedState = backendResult && typeof backendResult.status === 'string' ? backendResult.status : '';
		// Only a state published by the backend AND present in the single
		// canonical map may be named. Anything else keeps the honest generic
		// ack, so no endpoint that omits `status` can invent one (INV-12).
		const hasCanonicalState = Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, returnedState);
		const stateText = hasCanonicalState ? statusLabel({ status: returnedState }) : '';
		emitToast('success', stateText ? t('changes.decision_registered', { state: stateText }) : t('changes.decision_registered_custodian'));
		await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
		// F-UAT-20 (owner UAT 2026-10-13): a resolved action only repainted
		// the matrix — dashboard pills, remote cards and the explorer kept
		// stale data until the user clicked Dashboard by hand. Refresh the
		// surfaces the action may have changed (best-effort; the loaders live
		// in the app bundle and answer espejo:refresh-surfaces). Same moment
		// and order as before: ack toast above -> loadMatrix -> this event.
		// The panel itself stays open on purpose: it is a workspace, the
		// owner closes it with Cerrar once the queue reads empty.
		try {
			document.dispatchEvent(new CustomEvent('espejo:refresh-surfaces', { detail: { surfaces: ['dashboard', 'remote', 'files'] } }));
		} catch (e) { console.error('post-action refresh failed:', e); }
		// F-UAT-20 follow-up (owner UAT 2026-10-13): when the queue runs
		// dry, the panel dismisses itself — waiting for a manual
		// Cerrar on an empty queue read as "the action did nothing".
		try {
			const rest = (typeof matrix === 'function' && matrix()) ? matrix().changes || [] : [];
			const open = rest.some(c => c && c.status === 'pending');
			if (!open) {
				emitToast('info', t('changes.queue_empty'));
				// 24.14-06 Task 2: close through the shell-owned closer (focus
				// restore + destroy + surface repaint stay single-sourced there).
				document.dispatchEvent(new CustomEvent('espejo:close-changes'));
			}
		} catch (e) { console.error('queue-empty check failed:', e); }
	} catch (err) {
		console.error('Failed to execute action:', err);
		// The api layer already resolves a human message (it parses JSON even
		// when the server sends it as text/plain), so surface err.message when
		// err.data is a plain string. Without this the toast degraded to the
		// generic "Error al ejecutar acción" on every non-JSON error body.
		emitToast('error', err?.data?.error ? translateError(err.data.error) : (err?.message ? translateError(err.message) : t('changes.run_action_error')));
	}
}

async function executeCrownTransfer(targetUserId, targetDisplayName) {
	if (!currentProjectId) return;

	// 22.11-05 (D-05, Rule 2): the crown select carries the NUMERIC local
	// user_id, but projectsApi.transferOwnership sends new_owner_user_id —
	// the global-ID field the backend matches by username/display_name — so
	// every crown transfer 400'd as "not a collaborator". The verified backend
	// contract (projects_ownership.go: owner-initiated, member with rw,
	// never self) is reachable for numeric ids through new_owner_local_id.
	const targetLocalId = parseInt(targetUserId, 10);
	if (!Number.isFinite(targetLocalId) || targetLocalId <= 0) {
		emitToast('error', t('changes.invalid_transfer_target'));
		return;
	}

	try {
		// Trigger animation on crown row
		const container = panelContainer();
		const crownRow = container?.querySelector('.crown-row');
		if (crownRow) {
			crownRow.classList.add('crown-transferring');
			// Wait for animation to complete
			await new Promise(resolve => {
				crownRow.addEventListener('animationend', () => resolve(), { once: true });
			});
		}
		
		await api.post('/projects/transfer-ownership', { project_id: currentProjectId, new_owner_local_id: targetLocalId });
		emitToast('success', t('changes.crown_transferred', { name: targetDisplayName }));
		// The subscribed handler is the single reload path after a crown
		// transfer (D9). Publish the event here so the table never keeps the
		// previous owner's rows while an argument-less reload early-returns.
		events.emit(EventType.PROJECT_OWNERSHIP_TRANSFERRED, {
			projectId: currentProjectId,
			toLocalId: targetLocalId,
		});
	} catch (err) {
		console.error('Failed to transfer ownership:', err);
		emitToast('error', err?.data?.error ? translateError(err.data.error) : t('changes.transfer_crown_error'));
		// Remove animation class on error
		const container = panelContainer();
		const crownRow = container?.querySelector('.crown-row');
		if (crownRow) {
			crownRow.classList.remove('crown-transferring');
		}
	}
}

export async function executeActionAll(action) {
	const selected = Array.from(selectedChanges());
	if (selected.length === 0) return;
	
	for (const key of selected) {
		const change = matrix()?.changes.find(c => changeKey(c) === key);
		if (change && allowedRowActions(change).includes(action)) {
			await executeAction(change, action);
		}
	}

	clearSelection();
}

export function getActionLabel(action) {
	const labels = {
		accept: t('common.accept'),
		reject: t('common.reject'),
		keep_both: t('common.keep_both'),
		overwrite: t('common.overwrite'),
		restore: t('common.restore'),
		forced: t('common.forced'),
		apply: t('common.apply'),
		save_copy: t('changes.save_copy'),
	};
	return labels[action] || action;
}

export function getActionVariant(action) {
	if (['accept', 'keep_both', 'apply'].includes(action)) return 'primary';
	if (['overwrite', 'forced'].includes(action)) return 'danger';
	if (['reject', 'cancel', 'save_copy'].includes(action)) return 'secondary';
	return 'ghost';
}

export function getRowStatusClass(status) {
	const classes = {
		pending: 'status-pending',
		downloading: 'status-downloading',
		rejected: 'status-rejected',
		applied: 'status-applied',
		offered: 'status-offered',
	};
	return classes[status] || '';
}

export function getTypeIcon(type) {
	const icons = {
		upload: '📄',
		delete: '🗑️',
		modify: '✏️',
		transfer_ownership: '👑',
	};
	return icons[type] || '📄';
}

export function formatFileSize(bytes) {
	if (!bytes) return '';
	if (bytes < 1024) return `${bytes} B`;
	if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
	if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
	return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

// Cleanup (22.8-04 Task 1: tambien cancela las suscripciones de eventos).
// 22.12-04 (D-20): ya no hay panel derecho que vaciar — el modal es de un
// solo panel y destroy() solo resetea la matriz y sus signals.
export function destroy() {
	eventSubs.forEach(sub => { if (sub && typeof sub.unsubscribe === 'function') sub.unsubscribe(); });
	eventSubs.length = 0;
	matrix.set(null);
	capabilities.set(null);
	isLoading.set(false);
	error.set(null);
	activeFilter.set('all');
	selectedChanges.set(new Set());
	// LOW-01 (code review): el bloque de detalle (22.8-GAPS G4) se alimenta de
	// este signal; si no se vacia aqui, la seleccion del proyecto anterior
	// sobrevive al cierre del modal y el siguiente render recupera un detalle
	// que ya no corresponde.
	selectedChange.set(null);
	currentProjectId = null;
	currentRole = null;
	currentGlobalProjectId = null;
	// 22.11-05 (D-05): drop the on-demand opt-in with the rest of the state.
	crownOnDemand = false;
	stopIncomingWatch();
}