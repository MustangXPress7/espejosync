/**
 * 24.14-02 (D-24.14-06): source-reading gate for the migrated files domain.
 *
 * The explorer bodies/templates moved from app.js to features/files/ with no
 * residual wrapper: this gate pins (a) the bodies live in the destination
 * module with the same endpoints/payloads/toasts, (b) templates carry no
 * inline on*= handlers â€” context travels in data-* read from the dataset,
 * (c) act_102/103/104 left the central registry and resolve in
 * files-actions, (d) no module imports app.js and the window.* files slice
 * is gone, and (e) manual transfers cross the espejo:manual-transfer bridge
 * instead of touching transferStore from the domain module.
 */
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const read = (rel: string) => readFileSync(resolve(root, rel), 'utf8');
const files = read('web/static/features/files/files.js');
const filesActions = read('web/static/features/files/files-actions.js');
const app = read('web/static/app.js');
// 24.14-05: the manual-transfer listener lives in transfer-panel-actions.js.
const panelActions = read('web/static/features/sync/transfer-panel-actions.js');
const appTabs = read('web/static/features/ui/app-tabs.js');
const appState = read('web/static/features/shell/app-state.js');
// 24.14-03: the bulk-search input/keydown delegation moved with the
// projects domain into projects-actions.js (it owns the project-tab toolbar).
const projectsActions = read('web/static/features/projects/projects-actions.js');

const onStar = (src: string) => (src.match(/\son(click|input|change|keydown|keyup|submit|focus|blur)\s*=/g) || []).length;

describe('files domain gate (24.14-02)', () => {
	it('bodies live in features/files with the historical endpoints and copy intact', () => {
		expect(files).toContain('export function filesLoadDir()');
		expect(files).toContain('export function filesNavigateTo(path)');
		expect(files).toContain('export async function filesBulkAction(tabId, action)');
		expect(files).toContain('export async function submitBulkEdit()');
		expect(files).toContain("apiRaw(`/api/files?action=list&project_id=${currentProject.id}&path=${encodeURIComponent(filesCurrentPath)}`)");
		expect(files).toContain('`/api/files/bulk?project_id=${projectId}&action=bulk`');
		expect(files).toContain("body: JSON.stringify({ project_id: projectId, paths, action })");
		expect(files).toContain("body: JSON.stringify({ action: 'edit', kind, paths: checked })");
		expect(files).toContain("`/api/files?action=delete&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`");
		expect(files).toContain("`/api/files?action=mkdir&project_id=${currentProject.id}`");
		expect(files).toContain("t('files.empty_folder')");
		expect(files).toContain("t('files.uploading')");
	});

	it('templates carry data-action + data-* context, never inline handlers or interpolated code', () => {
		expect(onStar(files), 'files.js templates must have zero on*= attributes').toBe(0);
		expect(onStar(filesActions)).toBe(0);
		expect(files).toContain('data-action="files-toggle-row" data-path="${escapeHtml(f.path)}"');
		// D-25.6-14: row click/preview is the file action surface; download/delete actions live in preview (files-actions), not row markup.
		expect(files).toContain('data-action="files-open"');
		expect(files).not.toContain('data-action="files-download"');
		expect(files).not.toContain('data-action="files-delete"');
		expect(files).toContain('data-action="files-nav" data-path="${escapeHtml(p)}"');
		expect(files).toContain('data-file-dir="1"');
		// The load-error retry resolves through the registered action, not a handler string.
		expect(files).toContain("dataAction: 'files-retry'");
		expect(files).not.toContain("onclick: 'filesLoadDir()'");
		expect(filesActions).toContain("['files-retry', () => filesLoadDir()]");
		expect(filesActions).toContain('el.dataset.path');
		expect(filesActions).toContain('el.dataset.tabId');
		expect(filesActions).toContain('el.dataset.bulkAction');
	});

	it('act_102/103/104 left the central registry and resolve in files-actions', () => {
		for (const key of ['act_102', 'act_103', 'act_104']) {
			expect(app, `${key} must not stay in app.js`).not.toContain(`["${key}"`);
			expect(filesActions, `${key} must register in files-actions`).toContain(`['${key}'`);
		}
		expect(filesActions).toContain("['act_103', () => closeModal('bulk-edit-modal')]");
		expect(app).toContain('initFilesActions();');
	});

	it('no wrapper, no window.* slice, no import of app.js remains', () => {
		expect(app.match(/^function files\w*\(/gm) || [], 'app.js must declare no files* function').toEqual([]);
		expect(app.match(/^\s*window\.files\w*\s*=/gm) || []).toEqual([]);
		expect(app).not.toContain('window.submitBulkEdit');
		expect(app).not.toContain('window.showBulkEditModal');
		expect(files).not.toContain('window.');
		expect(filesActions).not.toContain('window.');
		expect(files).not.toMatch(/from\s+['"][^'"]*app\.js['"]/);
		expect(filesActions).not.toMatch(/from\s+['"][^'"]*app\.js['"]/);
		// State moved with the domain: app.js imports the live bindings.
		expect(app).not.toMatch(/^let filesCurrentPath/m);
		expect(app).not.toMatch(/^let currentProject/m);
		expect(app).toContain("from './features/shell/app-state.js'");
		expect(appState).toContain('export let filesCurrentPath');
		expect(appState).toContain('export let currentProject');
		expect(files).toContain("from '../shell/app-state.js'");
	});

	it('manual transfers cross the espejo:manual-transfer bridge (listener in panel-actions since 24.14-05)', () => {
		expect(files).toContain("new CustomEvent('espejo:manual-transfer'");
		expect(files).not.toContain('transferStore');
		expect(files).not.toContain('renderTransferPanelState');
		expect(panelActions).toContain("addEventListener('espejo:manual-transfer'");
		expect(panelActions).toContain('transferStore.tick()');
	});

	it('explorer toolbar in app-tabs resolves through files-actions data-* (no window.* files handlers)', () => {
		expect(appTabs).not.toContain('oninput="filesBulkSearch(');
		expect(appTabs).not.toContain('onkeydown="filesBulkSearchKey(');
		expect(appTabs).not.toContain('onclick="showBulkEditModal(');
		expect(appTabs).not.toContain('onclick="filesBulkAction(');
		expect(appTabs).not.toContain('onclick="filesToggleSelectAll(');
		expect(appTabs).toContain('data-bulk-search="1" data-tab-id="${tabId}"');
		expect(appTabs).toContain('data-action="files-bulk-edit" data-tab-id="${tabId}"');
		expect(appTabs).toContain('data-bulk-action="delete"');
		expect(appTabs).toContain('data-action="files-toggle-select-all" data-tab-id="${tabId}"');
		expect(projectsActions).toContain("closest('[data-bulk-search]')");
		expect(filesActions).toContain("closest('tr[data-file-dir]')");
	});
});

describe('files preview (24.19-06)', () => {
	it('fila de archivo expone acciÃ³n Abrir y el nombre abre la vista previa', () => {
		expect(files).toContain('data-action="files-open"');
		expect(files).toContain("t('files.open')");
		expect(files).toContain('file-open-trigger');
		expect(filesActions).toContain("['files-open'");
		expect(filesActions).toContain('filesOpen(');
	});

	it('la vista previa reutiliza el modal y soporta imagen/texto/PDF y vÃ­deo sin reproducciÃ³n', () => {
		expect(files).toContain("import { openModal } from '../../ui/modal.js'");
		expect(files).toContain('export async function filesOpen(');
		expect(files).toContain("action=download&project_id=");
		expect(files).toContain("className = 'change-preview-text'");
		expect(files).toContain("className = kind === 'pdf' ? 'change-preview-pdf' : 'change-preview-image'");
		expect(files).toContain("t('files.preview_video_note')");
		expect(files).toContain("t('files.download')");
		// sin reproductor de vÃ­deo embebido
		expect(files).not.toContain('<video');
		expect(files).not.toContain('createElement(\'video\')');
	});

	it('fila de archivo de imagen/vídeo muestra miniatura o placeholder', () => {
		expect(files).toContain('class="file-thumb"');
		expect(files).toContain('/api/files?action=thumbnail');
		expect(files).toContain('filesCanThumbnail(');
		expect(files).toContain('filesBindThumbFallbacks(');
		// fallback a icono genérico si la miniatura falla
		expect(files).toContain('img.replaceWith(fallback)');
	});

	it('vista previa de vídeo muestra metadatos y botón de descarga', () => {
		expect(files).toContain("kind === 'video'");
		expect(files).toContain("t('files.preview_meta_name')");
		expect(files).toContain("t('files.preview_meta_size')");
		expect(files).toContain("t('files.preview_meta_type')");
		expect(files).toContain("label: t('files.download')");
	});
});
