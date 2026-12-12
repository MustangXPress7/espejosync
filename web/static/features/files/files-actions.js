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
// Two binders sit outside click/change delegation because their event
// types are not covered by it (generic input/keydown delegation is P3
// scope): folder-row dblclick (single click on a row must stay a no-op,
// exactly as the former tr ondblclick) and the bulk-search input/keydown
// pair rendered by app-tabs.js. Both read the same data-* contract and
// are installed once (module guard, inbox-parking pattern).

import { delegateActions } from '../../core/actions.js';
import { closeModal } from '../../ui/modal-dropdown.js';
import { activeTabId } from '../ui/app-tabs.js';
import {
	filesBulkAction,
	filesBulkEditKindChanged,
	filesBulkSearch,
	filesBulkSearchKey,
	filesDelete,
	filesDownload,
	filesLoadDir,
	filesNavigateTo,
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
		['files-nav', (ev) => {
			const el = actionEl(ev);
			if (el) filesNavigateTo(el.dataset.path || '/');
		}],
		['files-download', (ev) => {
			const el = actionEl(ev);
			if (el) filesDownload(el.dataset.path || '', el.dataset.name || '');
		}],
		['files-delete', (ev) => {
			const el = actionEl(ev);
			if (el) filesDelete(el.dataset.path || '', el.dataset.name || '');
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
			if (el) filesToggleSelectAll(el.dataset.tabId || activeTabId);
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
		const row = t && t.closest ? t.closest('tr[data-file-dir]') : null;
		if (row) filesNavigateTo(row.dataset.filePath || '/');
	});

	// Bulk-search field (rendered by app-tabs.js): typing narrows the
	// selection, Escape restores it — the former inline input/keydown pair.
	document.addEventListener('input', (ev) => {
		const t = ev && ev.target;
		const el = t && t.closest ? t.closest('[data-bulk-search]') : null;
		if (el) filesBulkSearch(el.dataset.tabId || activeTabId, el.value);
	});
	document.addEventListener('keydown', (ev) => {
		if (!ev || ev.key !== 'Escape') return;
		const t = ev.target;
		const el = t && t.closest ? t.closest('[data-bulk-search]') : null;
		if (el) filesBulkSearchKey(ev, el.dataset.tabId || activeTabId);
	});
}
