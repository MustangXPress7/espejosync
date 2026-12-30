// 24.14-02 (D-24.14-06): the files domain registers its own delegated
// actions. initFilesActions() installs the domain map through the single
// core helper (delegateActions: one click + one change listener, checkbox
// guard verbatim, ev.target untouched) and is invoked from the shell at the
// former central-listener position. The domain bodies in files.js ARE the
// handlers — no thin wrapper stays in app.js.
//
// Template context travels in data-* attributes and is read from the
// dataset here (row path/name, breadcrumb target, bulk tab/action), never
// interpolated into handler code. act_102/103/104 keep their historical
// keys (bulk-edit kind select, modal cancel, modal submit); the actions
// the inline handlers used to cover get semantic keys.
//
// One binder sits outside click/change delegation because its event
// type is not covered by it: folder-row dblclick (single click on a row
// must stay a no-op, exactly as the former tr ondblclick). The bulk-search
// input/keydown pair rendered by app-tabs.js moved to the projects domain
// in 24.14-03 (initProjectsActions), beside the tab templates that own it.

import { delegateActions } from '../../core/actions.js';
import { closeModal } from '../../ui/modal-dropdown.js';
import { activeTabId } from '../ui/app-tabs.js';
import {
	filesApplyFilter,
	filesBulkAction,
	filesBulkEditKindChanged,
	filesDelete,
	filesDirActions,
	filesDownload,
	filesLoadDir,
	filesMkdir,
	filesNavigateTo,
	filesOpen,
	filesPersistDomOrder,
	filesSetSort,
	filesSetViewMode,
	filesToggleRow,
	filesToggleSelectAll,
	showBulkEditModal,
	submitBulkEdit,
} from './files.js';

let extraBindersStarted = false;

function actionEl(ev) {
	const t = ev && ev.target;
	return t && t.closest ? t.closest('[data-action]') : null;
}

export function initFilesActions() {
	delegateActions(new Map([
		['act_102', () => filesBulkEditKindChanged()],
		['act_103', () => closeModal('bulk-edit-modal')],
		['act_104', () => { submitBulkEdit(); }],
		['files-retry', () => filesLoadDir()],
		['files-mkdir', () => filesMkdir()],
		['files-view-mode', (ev) => {
			const el = actionEl(ev);
			if (el) filesSetViewMode(el.dataset.viewMode || 'list');
		}],
		['files-sort-change', (ev) => {
			if (ev.type !== 'change') return;
			const el = actionEl(ev);
			if (el) filesSetSort(el.value || 'name-asc');
		}],
		['files-nav', (ev) => {
			const el = actionEl(ev);
			if (el) filesNavigateTo(el.dataset.path || '/');
		}],
		['files-open', (ev) => {
			const el = actionEl(ev);
			if (el) filesOpen(el.dataset.path || '', el.dataset.name || '', el.dataset.size || '0', el.dataset.typeLabel || '');
		}],
		['files-download', (ev) => {
			const el = actionEl(ev);
			if (el) filesDownload(el.dataset.path || '', el.dataset.name || '');
		}],
		['files-delete', (ev) => {
			const el = actionEl(ev);
			if (el) filesDelete(el.dataset.path || '', el.dataset.name || '');
		}],
		['files-dir-actions', (ev) => {
			const el = actionEl(ev);
			if (el) filesDirActions(el.dataset.path || '', el.dataset.name || '');
		}],
		['files-toggle-row', (ev) => {
			const el = actionEl(ev);
			const checkbox = ev && ev.target;
			if (!el || !checkbox) return;
			// The row belongs to one tab's tbody; derive its id from the DOM
			// (same derivation the former interpolated activeTabId encoded).
			const list = checkbox.closest ? checkbox.closest('tbody[id^="pd-file-list-"]') : null;
			const tabId = list ? list.id.slice('pd-file-list-'.length) : activeTabId;
			filesToggleRow(tabId, el.dataset.path || '', checkbox);
		}],
		['files-toggle-select-all', (ev) => {
			const el = actionEl(ev);
			if (el) filesToggleSelectAll(el.dataset.tabId || activeTabId, el);
		}],
		['files-bulk-edit', (ev) => {
			const el = actionEl(ev);
			if (el) showBulkEditModal(el.dataset.tabId || activeTabId);
		}],
		['files-bulk-action', (ev) => {
			const el = actionEl(ev);
			if (el) filesBulkAction(el.dataset.tabId || activeTabId, el.dataset.bulkAction || '');
		}],
	]));

	if (extraBindersStarted) return;
	extraBindersStarted = true;

	// Folder rows open on double-click only (former tr dblclick handler):
	// the row carries data-file-dir + data-file-path, no data-action, so a
	// single click keeps doing nothing.
	document.addEventListener('dblclick', (ev) => {
		const t = ev && ev.target;
		if (t && t.closest && t.closest('[data-action], button, input, a, label, summary, details')) return;
		const row = t && t.closest
			? (t.closest('tr[data-file-dir]') || t.closest('.file-grid-card[data-file-dir]'))
			: null;
		if (row) filesNavigateTo(row.dataset.filePath || '/');
	});

	// 25.8-3: client-side name filter for the current folder (view only).
	document.addEventListener('input', (ev) => {
		const target = ev && ev.target;
		if (!target || !target.matches || !target.matches('[data-files-filter]')) return;
		const tabId = target.dataset.tabId || activeTabId;
		filesApplyFilter(tabId, target.value || '');
	});

	// 25.8-2: local drag & drop reordering (visual order only, persisted in
	// localStorage per folder; nothing is written to the server).
	let dragSourcePath = null;
	document.addEventListener('dragstart', (ev) => {
		const t = ev && ev.target;
		const item = t && t.closest ? t.closest('[data-file-path][draggable="true"]') : null;
		if (!item) return;
		dragSourcePath = item.dataset.filePath || '';
		if (ev.dataTransfer) {
			ev.dataTransfer.effectAllowed = 'move';
			try { ev.dataTransfer.setData('text/plain', dragSourcePath); } catch (_) { /* ignore */ }
		}
		item.classList.add('dragging');
	});
	document.addEventListener('dragend', () => {
		dragSourcePath = null;
		document.querySelectorAll('.dragging').forEach(el => el.classList.remove('dragging'));
		document.querySelectorAll('.drag-over').forEach(el => el.classList.remove('drag-over'));
	});
	document.addEventListener('dragover', (ev) => {
		const t = ev && ev.target;
		const item = t && t.closest ? t.closest('[data-file-path][draggable="true"]') : null;
		if (!item || !dragSourcePath) return;
		if (item.dataset.filePath === dragSourcePath) return;
		ev.preventDefault();
		if (ev.dataTransfer) ev.dataTransfer.dropEffect = 'move';
		item.classList.add('drag-over');
	});
	document.addEventListener('dragleave', (ev) => {
		const t = ev && ev.target;
		const item = t && t.closest ? t.closest('[data-file-path][draggable="true"]') : null;
		if (item) item.classList.remove('drag-over');
	});
	document.addEventListener('drop', (ev) => {
		const t = ev && ev.target;
		const item = t && t.closest ? t.closest('[data-file-path][draggable="true"]') : null;
		if (!item || !dragSourcePath) return;
		ev.preventDefault();
		const targetPath = item.dataset.filePath || '';
		const sourcePath = dragSourcePath;
		dragSourcePath = null;
		document.querySelectorAll('.dragging').forEach(el => el.classList.remove('dragging'));
		document.querySelectorAll('.drag-over').forEach(el => el.classList.remove('drag-over'));
		if (!targetPath || targetPath === sourcePath) return;
		const list = item.closest('tbody[id^="pd-file-list-"]') || item.closest('#file-list');
		if (!list) return;
		const items = Array.from(list.querySelectorAll('[data-file-path]'));
		const moved = items.find(el => el.dataset.filePath === sourcePath);
		if (!moved) return;
		const fromIdx = items.indexOf(moved);
		const toIdx = items.indexOf(item);
		if (fromIdx < 0 || toIdx < 0) return;
		if (fromIdx < toIdx) item.after(moved); else item.before(moved);
		normalizeDirsFirst(list);
		filesPersistDomOrder();
	});

	// MN-05: directories always stay above files in the visual order.
	function normalizeDirsFirst(list) {
		const all = Array.from(list.querySelectorAll('[data-file-path]'));
		if (all.length === 0) return;
		const parent = all[0].parentNode;
		if (!parent) return;
		const ordered = all.filter(el => el.hasAttribute('data-file-dir'))
			.concat(all.filter(el => !el.hasAttribute('data-file-dir')));
		ordered.forEach(el => parent.appendChild(el));
	}

	// MN-06: keyboard alternative to pointer drag reordering. Alt+ArrowUp /
	// Alt+ArrowDown moves the focused entry one step within its type group
	// (directories and files each keep their relative order) and persists it.
	document.addEventListener('keydown', (ev) => {
		if (!ev || !ev.altKey || (ev.key !== 'ArrowUp' && ev.key !== 'ArrowDown')) return;
		const t = ev.target;
		const item = t && t.closest ? t.closest('[data-file-path][draggable="true"]') : null;
		if (!item) return;
		const list = item.closest('tbody[id^="pd-file-list-"]') || item.closest('#file-list');
		if (!list) return;
		const isDir = item.hasAttribute('data-file-dir');
		const siblings = Array.from(list.querySelectorAll('[data-file-path]'))
			.filter(el => el.hasAttribute('data-file-dir') === isDir);
		const idx = siblings.indexOf(item);
		if (idx < 0) return;
		const nextIdx = ev.key === 'ArrowUp' ? idx - 1 : idx + 1;
		if (nextIdx < 0 || nextIdx >= siblings.length) return;
		ev.preventDefault();
		const other = siblings[nextIdx];
		if (nextIdx > idx) other.after(item); else other.before(item);
		normalizeDirsFirst(list);
		filesPersistDomOrder();
		if (typeof item.querySelector === 'function') {
			const focusable = item.querySelector('button, input');
			if (focusable && typeof focusable.focus === 'function') focusable.focus();
		}
	});
}
