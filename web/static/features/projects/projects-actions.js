// 24.14-03 (D-24.14-06): the projects/tabs/dashboard domain registers its
// own delegated actions. initProjectsActions() installs the domain map
// through the single core helper (delegateActions: one click + one change
// listener, checkbox guard verbatim, ev.target untouched) and is invoked
// from the shell beside initFilesActions(). The historical act_N keys of
// the domain keep their names; the handlers ARE the bodies in
// projects-dashboard.js — no thin wrapper stays in app.js.
//
// Template context travels in data-* attributes (project/tab/remote id,
// command, escaped project name) and is read from the dataset here, never
// interpolated into handler code. Changes/crown cross to the changes
// bundle only through the document CustomEvents dispatched by
// projects-dashboard (espejo:open-changes / espejo:crown-transfer); the
// remote sync/backup bodies moved to their feature modules (24.14-05),
// and relocate/remove are imported directly from sync-actions.js
// (CR-01 review fix: the deleted window.* shells left them dead).
//
// The bulk-search field (rendered by app-tabs.js) is not click/change
// delegation: its input/keydown pair is installed below as a bounded
// per-feature delegation filtered by the search control itself, keeping
// the real ev.target/value (former inline pair). Idempotent start.

import { delegateActions } from '../../core/actions.js';
import { apiRaw } from '../../core/api.js';
import { t } from '../../lib/i18n.js';
import { showToast } from '../../ui/toast.js';
import { trapFocus } from '../../ui/modal-dropdown.js';
import { showInviteToProjectModal as _showInviteToProjectModal, showCreateProjectModal } from '../ui/app-modals.js';
import { openExtensionRulesScanModal } from '../projects/extension-rules-settings.js';
import { currentProject } from '../shell/app-state.js';
import { activeTabId, switchTab, openProjectTab, loadProjectExtensionRules, openProjectRulesModal } from '../ui/app-tabs.js';
import { filesBulkSearch, filesBulkSearchKey } from '../files/files.js';
import { pushRemoteChanges, pullRemoteChanges } from '../sync/transfer-actions.js';
import { changeRemoteLocation, removeRemoteProject } from '../sync/sync-actions.js';
import { showBackupWindow } from '../sync/transfer-panel-actions.js';
import {
	createProject,
	cancelGeneralInvite,
	confirmGeneralInvite,
	inviteToProject,
	copyInviteLink,
	confirmRevokeMember,
	confirmMarkPersistent,
	lockProject,
	forceSyncProject,
	deleteProject,
	showExclusionsWindow,
	showTrashWindow,
	showPersistentPanel,
	unmarkPersistent,
	refreshProject,
	openProjectFolder,
	openRemoteProjectFolder,
	addPeerAsContact,
	toggleContactExtra,
	revertProjectExclusion,
	restoreTrashItem,
	purgeTrashItem,
	createSnapshot,
	restoreSnapshot,
	deleteSnapshot,
	resetInviteKnownMember,
	openRemoteChangesModal,
	dispatchOpenChanges,
	dispatchCrownTransfer,
	sendToServer,
	revokeFromServer,
	loadDashboard,
	openProjectSyncDetail,
} from './projects-dashboard.js';

let bulkSearchStarted = false;

function actionEl(ev) {
	const t = ev && ev.target;
	return t && t.closest ? t.closest('[data-action]') : null;
}

function intDataset(el, key) {
	const n = parseInt(el && el.dataset ? el.dataset[key] : '', 10);
	return Number.isInteger(n) && n > 0 ? n : undefined;
}

function remoteIdOf(el) {
	if (!el) return undefined;
	const own = intDataset(el, 'remoteId');
	if (own) return own;
	const card = el.closest ? el.closest('[data-remote-id]') : null;
	return card ? intDataset(card, 'remoteId') : undefined;
}

// 25.6-08: opens the existing #project-rules-modal (real /projects/exclusions
// and persistent resources surfaces) focused on the requested section. No new
// endpoint, state or modal: the modal is populated by loadProjectExtensionRules
// and shown by openProjectRulesModal.
async function openProjectRulesSection(sectionId) {
	const tabId = activeTabId;
	if (!tabId || !tabId.startsWith('project-')) return;
	await loadProjectExtensionRules(tabId);
	openProjectRulesModal();
	const section = document.getElementById(sectionId);
	if (section) section.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

export function initProjectsActions() {
	delegateActions(new Map([
		['act_4', () => switchTab('dashboard')],
		['act_13', () => switchTab('conexion')],
		['act_79', () => createProject()],
		['projects-new-project', () => showCreateProjectModal()],
		['act_94', () => cancelGeneralInvite()],
		['act_95', () => confirmGeneralInvite()],
		['act_97', () => inviteToProject()],
		['act_99', () => copyInviteLink()],
		['act_101', () => confirmRevokeMember()],
		['act_105', () => confirmMarkPersistent()],
		['projects-open', (ev) => {
			const el = actionEl(ev);
			if (el) {
				const id = intDataset(el, 'projectId');
				if (id) openProjectTab(id, el.dataset.projectName || '');
			}
		}],
		['projects-lock', (ev) => {
			const el = actionEl(ev);
			if (el) lockProject(intDataset(el, 'projectId'), el);
		}],
		['projects-force-sync', (ev) => {
			const el = actionEl(ev);
			if (el) forceSyncProject(intDataset(el, 'projectId'));
		}],
		['projects-open-folder', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'projectId');
			if (el && id) openProjectFolder(id);
		}],
		['projects-open-remote-folder', (ev) => {
			const el = actionEl(ev);
			const id = remoteIdOf(el);
			if (el && id) openRemoteProjectFolder(id);
		}],
		['projects-delete', () => deleteProject()],
		['projects-exclusions', () => showExclusionsWindow()],
		['projects-trash', () => showTrashWindow()],
		['projects-persistent', (ev) => {
			const el = actionEl(ev);
			if (el) showPersistentPanel(el.dataset.showMark === '1');
		}],
		['projects-open-rules', () => {
			const modal = document.getElementById('project-rules-modal');
			if (modal && typeof modal.showModal === 'function') {
				modal.showModal();
			} else {
				const el = document.getElementById('rules-extension-content');
				if (el) { el.scrollIntoView({ behavior: 'smooth', block: 'start' }); }
			}
		}],
		// 25.6-08: reglas de extensión general = existing global scan modal
		// (/api/settings/extension-rules/scan + /api/settings/extension-rules).
		['projects-rules-global', async () => {
			await openExtensionRulesScanModal({
				api: apiRaw,
				onSaved: () => showToast(t('settings.extension_rules_saved'), 'success'),
				onError: (phase) => showToast(
					phase === 'none'
						? t('settings.extension_rule_scan_none')
						: t('settings.extension_rule_save_error'),
					'error'),
			});
		}],
		// 25.6-08: reglas selectivas y restricciones por colaborador comparten
		// la ventana «Reglas del proyecto» real, cada una enfocada en su sección.
				// Reglas selectivas: own window (extension rules modal), not obsolete rules window.
		['projects-rules-selective', async () => {
			await openExtensionRulesScanModal({
				api: apiRaw,
				onSaved: () => showToast(t('settings.extension_rules_saved'), 'success'),
				onError: (phase) => showToast(
					phase === 'none'
						? t('settings.extension_rule_scan_none')
						: t('settings.extension_rule_save_error'),
					'error'),
			});
		}],
		// Restricciones por colaborador: own modal.
		['projects-rules-collaborator', async () => {
			const tabId = activeTabId;
			if (!tabId || !tabId.startsWith('project-')) return;
			const projectId = parseInt(tabId.replace('project-', ''), 10);
			if (!Number.isFinite(projectId)) return;
			const fn = window.openCollaboratorRulesModalForProject;
			if (typeof fn === 'function') return fn(projectId);
			await openProjectRulesSection('rules-collab-title');
		}],
		['projects-unmark-persistent', (ev) => {
			const el = actionEl(ev);
			if (el) unmarkPersistent(el.dataset.attrPath || '');
		}],
		['projects-refresh', () => refreshProject()],
		['projects-invite', () => _showInviteToProjectModal({
			getCurrentProject: () => currentProject,
			resetInviteKnownMember,
			trapFocus,
		})],
		['projects-sync-detail', (ev) => {
			if (ev && typeof ev.stopPropagation === 'function') ev.stopPropagation();
			const el = actionEl(ev);
			if (!el) return;
			openProjectSyncDetail({
				role: el.dataset.role || '',
				projectId: intDataset(el, 'projectId'),
				remoteId: intDataset(el, 'remoteId'),
			});
		}],
		['projects-overflow', (ev) => {
			if (ev && typeof ev.stopPropagation === 'function') ev.stopPropagation();
			// Portal the menu to <body> while open so it overlays above any column/card
			// clipping or containing-block (backdrop-filter/transform). Restores on close.
			const details = ev && ev.target && ev.target.closest ? ev.target.closest('details.dash-card-overflow') : null;
			if (!details) return;
			const restoreMenu = (menu) => {
				if (!menu) return;
				menu.style.position = '';
				menu.style.top = '';
				menu.style.left = '';
				menu.style.right = '';
				menu.style.bottom = '';
				menu.style.zIndex = '';
				menu.style.minWidth = '';
				menu.style.display = '';
				const home = menu.__overflowHome;
				if (home && home.parent && home.parent.isConnected) {
					home.parent.insertBefore(menu, home.next);
				}
				delete menu.__overflowHome;
			};
			const positionMenu = (menu, summary) => {
				const r = summary.getBoundingClientRect();
				menu.style.position = 'fixed';
				menu.style.zIndex = '9999';
				menu.style.left = 'auto';
				menu.style.right = Math.max(8, window.innerWidth - r.right) + 'px';
				menu.style.bottom = 'auto';
				menu.style.top = (r.bottom + 4) + 'px';
				menu.style.minWidth = '200px';
				menu.style.display = 'flex';
				const mh = menu.offsetHeight || 140;
				if (r.bottom + 4 + mh > window.innerHeight - 8 && r.top - 4 - mh > 8) {
					menu.style.top = 'auto';
					menu.style.bottom = (window.innerHeight - r.top + 4) + 'px';
				}
			};
			if (!details.__overflowToggleBound) {
				details.__overflowToggleBound = true;
				details.addEventListener('toggle', () => {
					if (details.open) return;
					const m = document.body.querySelector('.dash-overflow-menu[data-overflow-owner="' + (details.dataset.overflowId || '') + '"]');
					if (m && m.__overflowHome) {
						const home = m.__overflowHome;
						m.style.position = ''; m.style.top = ''; m.style.left = ''; m.style.right = ''; m.style.bottom = ''; m.style.zIndex = ''; m.style.minWidth = ''; m.style.display = '';
						if (home.parent && home.parent.isConnected) home.parent.insertBefore(m, home.next);
						delete m.__overflowHome;
					}
					if (details.__overflowDocDown) { document.removeEventListener('mousedown', details.__overflowDocDown, true); details.__overflowDocDown = null; }
				});
			}
			requestAnimationFrame(() => {
				const menu = details.querySelector('.dash-overflow-menu') || document.body.querySelector('.dash-overflow-menu[data-overflow-owner="' + (details.dataset.overflowId || '') + '"]');
				const summary = details.querySelector('summary');
				if (!summary) return;
				// close any other open overflow menus
				document.querySelectorAll('details.dash-card-overflow[open]').forEach((d) => {
					if (d === details) return;
					const m = d.querySelector('.dash-overflow-menu') || document.body.querySelector('.dash-overflow-menu[data-overflow-owner="' + (d.dataset.overflowId || '') + '"]');
					if (m && m.__overflowHome) restoreMenu(m);
					d.open = false;
				});
				if (details.open) {
					let m = details.querySelector('.dash-overflow-menu');
					if (!m) return;
					if (!details.dataset.overflowId) details.dataset.overflowId = 'ov-' + Math.random().toString(36).slice(2);
					m.dataset.overflowOwner = details.dataset.overflowId;
					m.__overflowHome = { parent: details, next: m.nextSibling };
					document.body.appendChild(m);
					positionMenu(m, summary);
					// close after menu action click
					m.addEventListener('click', (ce) => {
						const action = ce.target && ce.target.closest ? ce.target.closest('[data-action]') : null;
						if (!action) return;
						setTimeout(() => {
							if (m.__overflowHome) restoreMenu(m);
							details.open = false;
							if (details.__overflowDocDown) { document.removeEventListener('mousedown', details.__overflowDocDown, true); details.__overflowDocDown = null; }
						}, 0);
					});
					// close on outside click
					const onDocDown = (e) => {
						const t = e.target;
						if (details.contains(t) || m.contains(t)) return;
						if (m.__overflowHome) restoreMenu(m);
						details.open = false;
						document.removeEventListener('mousedown', onDocDown, true);
						details.__overflowDocDown = null;
					};
					if (details.__overflowDocDown) document.removeEventListener('mousedown', details.__overflowDocDown, true);
					details.__overflowDocDown = onDocDown;
					document.addEventListener('mousedown', onDocDown, true);
				} else {
					// details was closed by the toggle click; restore portaled menu if any
					const m = document.body.querySelector('.dash-overflow-menu[data-overflow-owner="' + (details.dataset.overflowId || '') + '"]');
					if (m && m.__overflowHome) restoreMenu(m);
					if (details.__overflowDocDown) { document.removeEventListener('mousedown', details.__overflowDocDown, true); details.__overflowDocDown = null; }
				}
			});
		}],
		['projects-open-changes', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'projectId');
			if (el && id) dispatchOpenChanges(id, el.dataset.cambiosRole === 'owner' ? 'owner' : undefined);
		}],
		['projects-crown', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'projectId');
			if (el && id) dispatchCrownTransfer(id);
		}],
		['projects-remote-review', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'remoteId') || remoteIdOf(el);
			if (el && id) openRemoteChangesModal(id);
		}],
		['projects-remote-push', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'remoteId');
			if (el && id) pushRemoteChanges(id);
		}],
		['projects-remote-pull', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'remoteId');
			if (el && id) pullRemoteChanges(id);
		}],
		['projects-remote-backup', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'remoteId');
			if (el && id) showBackupWindow(id);
		}],
		['projects-remote-relocate', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'remoteId');
			if (el && id) void changeRemoteLocation(id);
		}],
		['projects-remote-remove', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'remoteId');
			if (el && id) void removeRemoteProject(id);
		}],
		['projects-send-server', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'projectId');
			if (el && id) sendToServer(id);
		}],
		['projects-revoke-server', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'projectId');
			if (el && id) revokeFromServer(id);
		}],
		['projects-add-peer', (ev) => {
			const el = actionEl(ev);
			if (el) addPeerAsContact(el);
		}],
		['projects-toggle-contact-extra', (ev) => {
			const el = actionEl(ev);
			if (el) toggleContactExtra(el.dataset.contactId || '', el);
		}],
		['projects-revert-exclusion', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'exclusionId');
			if (el && id) revertProjectExclusion(id);
		}],
		['projects-restore-trash', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'itemId');
			if (el && id) restoreTrashItem(id);
		}],
		['projects-purge-trash', (ev) => {
			const el = actionEl(ev);
			const id = intDataset(el, 'itemId');
			if (el && id) purgeTrashItem(id);
		}],
		['projects-create-snapshot', () => {
			createSnapshot();
		}],
		['projects-restore-snapshot', (ev) => {
			const el = actionEl(ev);
			if (el) restoreSnapshot(el.dataset.snapshotName || '');
		}],
		['projects-delete-snapshot', (ev) => {
			const el = actionEl(ev);
			if (el) deleteSnapshot(el.dataset.snapshotName || '');
		}],
	]));

	// 24.14-07: espejo:load-dashboard bridge moved verbatim from the shell
	// (users-contacts still asks for dashboard reloads by event).
	document.addEventListener('espejo:load-dashboard', () => { loadDashboard().catch(() => {}); });

	if (bulkSearchStarted) return;
	bulkSearchStarted = true;

	// Bulk-search field (rendered by app-tabs.js): typing narrows the
	// selection, Escape restores it — the former inline input/keydown
	// pair. The delegation filters by the search control itself and
	// keeps the real event target/value.
	document.addEventListener('input', (ev) => {
		const t = ev && ev.target;
		const el = t && t.closest ? t.closest('[data-bulk-search]') : null;
		if (el) filesBulkSearch(el.dataset.tabId || activeTabId, t.value);
	});
	document.addEventListener('keydown', (ev) => {
		if (!ev || ev.key !== 'Escape') return;
		const t = ev.target;
		const el = t && t.closest ? t.closest('[data-bulk-search]') : null;
		if (el) filesBulkSearchKey(ev, el.dataset.tabId || activeTabId);
	});
}
