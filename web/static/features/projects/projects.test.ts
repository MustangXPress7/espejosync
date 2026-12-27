/**
 * 24.14-03 Task 2 (D-24.14-06): minimal source-reading gate for the
 * projects/tabs migration. Created minimal in Task 2 and EXTENDED in
 * Task 3; it pins only the Task 2 contracts here: app-tabs.js carries
 * zero inline on*= handlers, the detail-rules global read is gone, the
 * bulk-search input/keydown delegation lives in projects-actions with
 * the real event target, and changes.js receives the two document
 * CustomEvents that replace the shell-global openers.
 */
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const read = (rel: string) => readFileSync(resolve(root, rel), 'utf8');
const appTabs = read('web/static/features/ui/app-tabs.js');
const projectsActions = read('web/static/features/projects/projects-actions.js');
const changes = read('web/static/features/sync/changes.js');
// 24.14-03 Task 3: the domain gate extends over the destination module and
// the shell — same literals/endpoints/toasts the pre-migration gates
// pinned on app.js, now read where the bodies live.
const app = read('web/static/app.js');
const dest = read('web/static/features/projects/projects-dashboard.js');
const serverShare = read('web/static/features/server/server-share.js');
const appState = read('web/static/features/shell/app-state.js');
const apiTs = read('web/static/core/api.ts');
const indexHtml = read('web/index.html');

const onStar = (src: string) => (src.match(/\son(click|input|change|keydown|keyup|submit|focus|blur)\s*=/g) || []).length;

describe('projects domain gate — Task 2 minimum (24.14-03)', () => {
	it('app-tabs.js has zero inline on*= attributes', () => {
		expect(onStar(appTabs), 'app-tabs.js must carry no on*= handler strings').toBe(0);
	});

	it('detail rules resolve by direct import, never by the window global', () => {
		expect(appTabs).not.toContain('window.initProjectDetailRules');
		expect(appTabs).toContain("import { initProjectDetailRules } from '../projects/detail.js';");
		expect(appTabs).toContain('initProjectDetailRules(projectId, container);');
	});

	it('bulk search delegates input/keydown with the real event target in projects-actions', () => {
		expect(projectsActions).toContain("document.addEventListener('input'");
		expect(projectsActions).toContain("closest('[data-bulk-search]')");
		expect(projectsActions).toContain('filesBulkSearch(el.dataset.tabId || activeTabId, t.value)');
		expect(projectsActions).toContain("document.addEventListener('keydown'");
		expect(projectsActions).toContain("ev.key !== 'Escape'");
		expect(projectsActions).toContain('filesBulkSearchKey(ev, el.dataset.tabId || activeTabId)');
	});

	it('changes.js receives espejo:open-changes and espejo:crown-transfer on document', () => {
		expect(changes).toContain("document.addEventListener('espejo:open-changes'");
		expect(changes).toContain("document.addEventListener('espejo:crown-transfer'");
		expect(changes).toContain('initChanges(projectId, role, detail && detail.globalProjectId)');
		expect(changes).toContain('requestCrownTransfer();');
	});
});

describe('projects domain gate — Task 3 extension (24.14-03)', () => {
	it('destination owns the dashboard/sidebar bodies; the shell keeps no wrapper', () => {
		expect(dest).toContain('export async function loadDashboard()');
		expect(dest).toContain('export async function loadMembersSidebar(tabId)');
		expect(dest).toContain('export async function createProject()');
		expect(dest).toContain('export async function deleteProject()');
		expect(app).not.toContain('async function loadDashboard(');
		expect(app).not.toContain('async function loadMembersSidebar(');
		expect(app).not.toContain('function switchTab(');
		expect(app).not.toContain('function tabsDeps()');
		expect(appTabs).not.toContain('tabsDeps');
	});

	it('initProjectsActions registers the domain and the shell invokes it once', () => {
		expect(projectsActions).toContain('export function initProjectsActions()');
		expect(projectsActions).toContain('delegateActions(');
		expect((app.match(/initProjectsActions\(\);/g) || []).length).toBe(1);
		expect(app).toContain('initProjectsActions();');
	});

	it('domain act_N keys left the central registry and resolve in projects-actions', () => {
		for (const key of ['act_4', 'act_13', 'act_79', 'act_94', 'act_95', 'act_97', 'act_99', 'act_101', 'act_105']) {
			expect(projectsActions).toContain(`['${key}'`);
			expect(app).not.toContain(`["${key}", function`);
		}
	});

	it('no projects/tabs window.* slice remains as domain contract in app.js', () => {
		for (const name of ['loadDashboard', 'lockProject', 'forceSyncProject', 'openProjectTab', 'deleteProject', 'createProject', 'switchTab', 'loadMembersSidebar', 'openChangesModal']) {
			expect(app).not.toContain(`window.${name} =`);
		}
	});

	it('destination crosses to changes only through the document CustomEvents', () => {
		expect(dest).toContain("new CustomEvent('espejo:open-changes'");
		expect(dest).toContain("new CustomEvent('espejo:crown-transfer'");
		expect(dest).not.toContain('window.openChangesModal');
		expect(dest).not.toContain('window.openCrownTransfer');
		expect(appTabs).not.toContain('window.openChangesModal');
		expect(appTabs).not.toContain('window.openCrownTransfer');
	});

	it('dashboard resolves migrated connection/pending callees by direct import (24.14 UAT regression)', () => {
		expect(dest).toContain("import { apiRaw, contactsApi } from '../../core/api.js';");
		expect(dest).toContain("buildConnectionCardModel, buildConnectionsViewModel, isServerContact } from '../server/connections-source.js'");
		expect(dest).toContain('buildLanCardAction,');
		expect(dest).toContain("import { submitDidContact } from '../users/did_dialog.js';");
		expect(dest).toContain('shortContactDID,');
		expect(dest).toContain("import { outgoingRequestForDid } from '../sync/pending-invites.js';");
		expect(dest).toContain("import { pendingSharesStore } from '../sync/shares-store.js';");
		expect(dest).toContain("renderPendingProjectShares, renderPendingSharesInConexiones } from '../sync/inbox-parking.js';");
		expect(dest).toContain("import { loadIncomingShares } from '../sync/sync-actions.js';");
		expect(app).not.toContain("from './features/server/connections-source.js'");
	});

	it('same endpoints, payloads and post-ack toasts as before the move', () => {
		expect(dest).toContain("apiRaw('/api/projects/force-sync'");
		expect(dest).toContain("t('projects.deleted_hosted')");
		expect(dest).toContain("t('projects.deleted')");
		expect(dest).toContain("'/api/projects/lock'");
		expect(dest).toContain("'/api/projects/unlock'");
		expect(dest).toContain("apiRaw('/api/contacts/' + c.id + '/shared-projects')");
	});

	it('state resides in app-state and no new module imports app.js', () => {
		expect(appState).toContain('export let currentUser = null;');
		expect(appState).toContain('export function setCurrentUser(v)');
		expect(dest).toContain("from '../shell/app-state.js'");
		expect(projectsActions).toContain("from '../shell/app-state.js'");
		for (const src of [dest, projectsActions, appTabs]) {
			expect(src).not.toMatch(/from ['"][^'"]*app\.js['"]/);
		}
	});

	it('template context travels in dataset, never interpolated handler code', () => {
		expect(dest).toContain('data-action="projects-force-sync" data-project-id="${p.id}"');
		// 25.6-17: custodian revoke/send moved out of dashboard card into project tab secondary row;
		// server-share.js toggles the real data-action dynamically (INV-13).
		expect(serverShare).toContain("action: 'projects-revoke-server'");
		expect(appTabs).toContain('data-action="projects-lock"');
		expect(appTabs).not.toMatch(/\son(click|input|change|keydown|keyup|submit|focus|blur)\s*=\s*["'][^"']*\$\{/);
	});
});

describe('snapshots contract (261215-u5o Task 1)', () => {
	it('api.ts speaks the real name-based backend contract and fixed persistent path', () => {
		expect(apiTs).toContain("api.post('/projects/snapshot/restore', { project_id: projectId, name })");
		expect(apiTs).toContain("api.post('/projects/snapshot/delete', { project_id: projectId, name })");
		expect(apiTs).toContain('`/projects/persistent?project_id=${projectId}`');
		expect(apiTs).not.toContain('snapshot_id');
	});

	it('dashboard loads snapshots authority-gated with the three endpoints', () => {
		expect(dest).toContain('loadProjectSnapshots();');
		expect(dest).toContain('hasMatrixAuthority(caps, currentProject.id)');
		expect(dest).toContain("apiRaw(`/api/projects/snapshots?project_id=${currentProject.id}`)");
		expect(dest).toContain("apiRaw('/api/projects/snapshot/restore'");
		expect(dest).toContain("apiRaw('/api/projects/snapshot/delete'");
		expect(dest).toContain('data-action="projects-restore-snapshot"');
		expect(dest).toContain('data-action="projects-delete-snapshot"');
	});

	it('projects-actions registers the three snapshot actions', () => {
		expect(projectsActions).toContain("['projects-create-snapshot'");
		expect(projectsActions).toContain("['projects-restore-snapshot'");
		expect(projectsActions).toContain("['projects-delete-snapshot'");
		expect(projectsActions).toContain('el.dataset.snapshotName');
	});

	it('index.html keeps a single trash modal with the snapshots section inside it', () => {
		expect((indexHtml.match(/id="trash-modal"/g) || []).length).toBe(1);
		const trashStart = indexHtml.indexOf('id="trash-modal"');
		const sectionStart = indexHtml.indexOf('id="snapshots-section"');
		const modalEnd = indexHtml.indexOf('id="copies-panel-modal"');
		expect(sectionStart).toBeGreaterThan(trashStart);
		expect(sectionStart).toBeLessThan(modalEnd);
		expect(indexHtml).not.toContain('id="snapshots-modal"');
	});
});

// qt8 (261215-wcz): the previously untracked projects modules now tracked
// from a fresh clone must not reference undefined namespaces.
const detailSrc = read('web/static/features/projects/detail.js');
const listSrc = read('web/static/features/projects/list.js');

// 261215-u5o Task 2: honest controls — no dead or misleading affordances.
describe('honest controls contract (261215-u5o Task 2)', () => {
	const syncActions = read('web/static/features/sync/sync-actions.js');
	const sliceFrom = (src: string, anchor: string, len: number) => {
		const i = src.indexOf(anchor);
		return i === -1 ? '' : src.slice(i, i + len);
	};

	it('Quitar solo se pinta para la autoridad y unmarkPersistent honra el error del servidor', () => {
		expect(dest).toContain('const quitarBtn = authorityPersistent');
		const unmark = sliceFrom(dest, 'export async function unmarkPersistent', 900);
		expect(unmark).toContain('if (!resp.ok)');
		expect(unmark).toMatch(/t\('projects\.|translateError\(err\.error\)/);
		// Sin recarga silenciosa tras un rechazo: el reload va tras el chequeo.
		expect(unmark.indexOf('!resp.ok')).toBeLessThan(unmark.indexOf('showPersistentPanel()'));
	});

	it('la rama fresh de loadProjectTabData no siembra el botón de carpeta ni deja el candado visible sin autoridad', () => {
		const fresh = sliceFrom(dest, 'export async function loadProjectTabData', 16000);
		const firstPaint = fresh.indexOf('storageEl.innerHTML');
		expect(firstPaint).toBeGreaterThan(-1);
		// 25.6-08 (INV-18): el botón inline 📁 se fusionó en la barra ampliada
		// de la pestaña; el primer pintado no inyecta ningún control duplicado.
		expect(fresh.slice(firstPaint, firstPaint + 500)).not.toContain('changeBtn');
		expect(fresh).not.toContain('if (storageEl && authorityLoaded)');
		expect(fresh).toContain('syncProjectTabBarAffordances(tabId, authorityLoaded');
		expect(fresh).toContain('btnLockLoaded');
		expect(fresh).toContain("matrixActionAllowed(capsLoaded, 'lock')");
	});

	it('rejectShare y abandonar proyecto no recargan en silencio tras un rechazo', () => {
		const reject = sliceFrom(syncActions, 'export async function rejectShare(id)', 700);
		expect(reject).toContain('if (!resp.ok)');
		expect(reject.indexOf('!resp.ok')).toBeLessThan(reject.indexOf('loadIncomingShares()'));

		const leave = sliceFrom(dest, "t('projects.leave_confirm')", 900);
		expect(leave).toContain('if (!resp.ok)');
		expect(leave).toMatch(/t\('projects\.leave_error/);
		expect(leave.indexOf('!resp.ok')).toBeLessThan(leave.indexOf('loadMembersSidebar(activeTabId)'));
	});
});

describe('qt8 release hygiene — tracked projects modules (261215-wcz Task 1)', () => {
	it('detail.js addPersistent posts the real persistent contract, no persistent.add', () => {
		expect(detailSrc).toContain("await api.post('/projects/persistent', { project_id: projectId, resource_path: data.resource_path, kind: data.kind });");
		expect(detailSrc).not.toContain('persistent.add');
		// The GET function shape loadPersistent relies on stays intact.
		expect(detailSrc).toContain('projectsApi.persistent(projectId)');
	});

	it('list.js uses the defined projectsApi facade, never api.projects', () => {
		expect(listSrc).toContain('projectsApi.');
		expect(listSrc).not.toContain('api.projects.');
	});

	it('api.ts persistent remains the GET function (no .add wrapper added)', () => {
		expect(apiTs).toContain('persistent: (projectId: number) => api.get(`/projects/persistent?project_id=${projectId}`)');
	});
});
