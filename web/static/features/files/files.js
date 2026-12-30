// 24.14-02 (D-24.14-06): file explorer bodies + templates, transplanted
// verbatim from app.js (same endpoints/payloads via apiRaw, same toasts after
// ack, same buttons). Inline on*= handlers became data-action + data-*
// context read from the dataset by features/files/files-actions.js; row
// context (path/name) travels escaped in data-* attributes, never as code.
// currentProject/filesCurrentPath are imported live bindings from
// features/shell/app-state.js — no module imports app.js, no deps bag.
//
// Manual transfers: the global transfer panel/store stay in the shell until
// P5, so register/progress/finish cross via the document CustomEvent
// 'espejo:manual-transfer' (same-bundle bridge, PATTERNS cross-bundle mold).

import { apiRaw } from '../../core/api.js';
import { t, getLocale, translateError } from '../../lib/i18n.js';
import { escapeHtml } from '../../lib/escape.js';
import { showToast } from '../../ui/toast.js';
import { closeModal, trapFocus } from '../../ui/modal-dropdown.js';
import { openModal } from '../../ui/modal.js';
import { closeModal as closeTopModal } from '../../ui/modal.js';
import { renderEmptyState, renderSkeletonTable, renderSkeletonGrid, formatBytes } from '../../ui/render-helpers.js';
import { ConfirmationModal, PromptModal } from '../../ui/dialogs.js';
import { activeTabId, tabStates } from '../ui/app-tabs.js';
import { currentProject, filesCurrentPath, setFilesCurrentPath } from '../shell/app-state.js';
import {
    filesApplyCustomOrder,
    filesEntryVisible,
    filesHasSiblingCollision,
    filesIsValidEntryName,
    filesParentPathCore,
} from './files-core.js';

export function setupFileExplorer() {
    // Per-tab drag-drop is set up in openProjectTab flow
}

export function getTabEl(suffix) {
    if (activeTabId && activeTabId.startsWith('project-')) {
        // F-UAT-05: el elemento del breadcrumb es `pd-breadcrumb-<tabId>`
        // (createProjectTabContent), no `pd-<suffix>-<tabId>` — el mapeo
        // genérico devolvía null y el breadcrumb nunca se pintaba, con lo
        // que dentro de una carpeta no había forma de volver a la raíz.
        if (suffix === 'file-breadcrumb') {
            return document.getElementById(`pd-breadcrumb-${activeTabId}`);
        }
        return document.getElementById(`pd-${suffix}-${activeTabId}`);
    }
    return document.getElementById(suffix === 'file-list' ? 'file-list' : suffix === 'file-breadcrumb' ? 'file-breadcrumb' : suffix);
}

export function filesNavigateTo(path) {
    setFilesCurrentPath(path);
    if (activeTabId && tabStates[activeTabId]) {
        tabStates[activeTabId].filesCurrentPath = path;
        tabStates[activeTabId].selectedFiles = new Set();
        // The query is scoped to the selection we just dropped, so it must not
        // survive into the next folder.
        filesResetBulkSearch(activeTabId);
    }
    filesResetFilter(activeTabId);
    filesLoadDir();
}

// filesApplyFilter updates the per-tab name filter and recomputes visibility
// through the shared combined predicate (name filter AND bulk search), so the
// two filters never overwrite each other's style.display. It never touches
// selection or server state and works for list rows and grid cards alike.
export function filesApplyFilter(tabId, value) {
    const targetTab = tabId || activeTabId;
    if (!targetTab) return;
    if (!tabStates[targetTab]) tabStates[targetTab] = { currentProject: null, filesCurrentPath: '/' };
    tabStates[targetTab].nameFilter = String(value || '');
    filesApplyVisibility(targetTab);
}

export function filesResetFilter(tabId) {
    const targetTab = tabId || activeTabId;
    const input = document.getElementById(`pd-files-filter-${targetTab}`);
    if (input) input.value = '';
    if (targetTab && tabStates[targetTab]) tabStates[targetTab].nameFilter = '';
}

const FILES_VIEW_STORAGE_KEY = 'espejosync.files.viewMode';
const FILES_SORT_STORAGE_KEY = 'espejosync.files.sort';

function filesStorageGet(key, fallback) {
    try {
        const v = typeof localStorage !== 'undefined' ? localStorage.getItem(key) : null;
        return v || fallback;
    } catch { return fallback; }
}

function filesStorageSet(key, value) {
    try {
        if (typeof localStorage !== 'undefined') localStorage.setItem(key, value);
    } catch { /* storage unavailable: session-only */ }
}

export function getFilesViewMode() {
    return filesStorageGet(FILES_VIEW_STORAGE_KEY, 'list') === 'grid' ? 'grid' : 'list';
}

export function getFilesSort() {
    const v = filesStorageGet(FILES_SORT_STORAGE_KEY, 'name-asc');
    const allowed = ['name-asc', 'name-desc', 'size-asc', 'size-desc', 'date-asc', 'date-desc'];
    return allowed.includes(v) ? v : 'name-asc';
}

export function filesSetViewMode(mode) {
    filesStorageSet(FILES_VIEW_STORAGE_KEY, mode === 'grid' ? 'grid' : 'list');
    filesLoadDir();
}

export function filesSetSort(value) {
    filesStorageSet(FILES_SORT_STORAGE_KEY, value);
    // An explicit sort choice overrides any manual drag order for this folder.
    if (currentProject) filesClearCustomOrder(currentProject.id, filesCurrentPath);
    filesLoadDir();
}

function filesOrderKey(projectId, path) {
    return `espejosync.files.order.${projectId}:${path}`;
}

export function getFilesCustomOrder(projectId, path) {
    if (!projectId) return null;
    const raw = filesStorageGet(filesOrderKey(projectId, path), '');
    if (!raw) return null;
    try {
        const arr = JSON.parse(raw);
        return Array.isArray(arr) && arr.length ? arr : null;
    } catch { return null; }
}

export function filesSaveCustomOrder(projectId, path, order) {
    if (!projectId) return;
    filesStorageSet(filesOrderKey(projectId, path), JSON.stringify(Array.isArray(order) ? order : []));
}

export function filesClearCustomOrder(projectId, path) {
    try {
        if (typeof localStorage !== 'undefined') localStorage.removeItem(filesOrderKey(projectId, path));
    } catch { /* ignore */ }
}

export function applyCustomOrder(files, order) {
    return filesApplyCustomOrder(files, order);
}

// filesPersistDomOrder saves the current DOM order of the active folder as a
// local (visual) custom order. Nothing is written to the server: reordering
// is a per-node view preference, not a change to the canonical tree.
export function filesPersistDomOrder() {
    if (!currentProject) return false;
    const tbody = getTabEl('file-list');
    if (!tbody) return false;
    const order = Array.from(tbody.querySelectorAll('[data-file-path]')).map(el => el.dataset.filePath);
    if (order.length === 0) return false;
    filesSaveCustomOrder(currentProject.id, filesCurrentPath, order);
    return true;
}

export function sortFileEntries(files, sort = getFilesSort()) {
    const [field, dir] = String(sort || 'name-asc').split('-');
    const mul = dir === 'desc' ? -1 : 1;
    return files.slice().sort((a, b) => {
        // Directories always stay above files regardless of the sort field.
        if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1;
        let cmp = 0;
        if (field === 'size') {
            cmp = (Number(a.size) || 0) - (Number(b.size) || 0);
        } else if (field === 'date') {
            cmp = (Date.parse(a.modified) || 0) - (Date.parse(b.modified) || 0);
        } else {
            cmp = String(a.name || '').localeCompare(String(b.name || ''));
        }
        return cmp * mul;
    });
}

function filesCleanFileData(f) {
    const icon = f.is_dir ? '\uD83D\uDCC1' : getFileIcon(f.name);
    const date = new Date(f.modified).toLocaleDateString(getLocale(), { day: '2-digit', month: 'short', year: 'numeric' });
    const kindLabel = f.persistent_kind === 'project_file' ? t('server.rule_project') : f.persistent_kind ? t('server.rule_persistent') : '';
    const typeLabel = kindLabel ? `${getFileType(f)} · ${kindLabel}` : getFileType(f);
    const typeCategory = getFileTypeCategory(f);
    // D-25.6-13/INV-12: "Sobreescrito" only with real per-path evidence.
    // /api/files?action=list payload (FileEntry in internal/server/files.go)
    // exposes no overwritten/backup flag and this view loads no backup
    // records, so no honest mark can be rendered here.
    const overwritten = f.overwritten === true || f.has_backup === true;
    const typeHtml = `<span class="file-type-wrap">${renderFileTypeBadge(typeLabel, typeCategory, kindLabel)}${overwritten ? `<span class="file-type-badge file-type-badge--overwritten">${escapeHtml(t('files.overwritten'))}</span>` : ''}</span>`;
    const openAttrs = `data-action="files-open" data-path="${escapeHtml(f.path)}" data-name="${escapeHtml(f.name)}" data-size="${f.is_dir ? 0 : (f.size || 0)}" data-type-label="${escapeHtml(typeLabel)}"`;
    const canThumb = !f.is_dir && filesCanThumbnail(f.name);
    const thumbHtml = canThumb
        ? `<img class="file-thumb" loading="lazy" alt="" src="/api/files?action=thumbnail&project_id=${encodeURIComponent(String(currentProject.id))}&path=${encodeURIComponent(f.path)}">`
        : `<span class="file-icon">${icon}</span>`;
    const dblclick = f.is_dir ? ' data-file-dir="1"' : '';
    const moreBtn = `<button type="button" class="btn btn-secondary btn-sm file-row-action" data-action="files-dir-actions" data-path="${escapeHtml(f.path)}" data-name="${escapeHtml(f.name)}" aria-label="${escapeHtml(t('common.more_actions'))}" title="${escapeHtml(t('common.more_actions'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="12" r="1"></circle><circle cx="12" cy="12" r="1"></circle><circle cx="19" cy="12" r="1"></circle></svg></button>`;
    return { icon, date, typeLabel, typeHtml, openAttrs, thumbHtml, dblclick, moreBtn };
}

function filesListRowHtml(f, selectedFiles) {
    const c = filesCleanFileData(f);
    const isSelected = selectedFiles.has(f.path);
    return `<tr draggable="true" ${c.dblclick} data-file-path="${escapeHtml(f.path)}">
        <td><input type="checkbox" class="file-row-checkbox" ${isSelected ? 'checked' : ''} data-action="files-toggle-row" data-path="${escapeHtml(f.path)}" aria-label="${escapeHtml(t('files.select_row', { name: f.name }))}"></td>
        <td>${f.is_dir
            ? `<button type="button" class="file-name file-open-trigger" data-action="files-nav" data-path="${escapeHtml(f.path)}" title="${escapeHtml(t('files.open'))}"><span class="file-icon">${c.icon}</span>${escapeHtml(f.name)}</button>${c.moreBtn}`
            : `<button type="button" class="file-name file-open-trigger" ${c.openAttrs} title="${escapeHtml(t('files.open'))}">${c.thumbHtml}${escapeHtml(f.name)}</button>`}</td>
        <td>${c.typeHtml}</td>
        <td>${f.is_dir ? '-' : formatBytes(f.size)}</td>
        <td class="file-date">${c.date}</td>
    </tr>`;
}

function filesGridCardHtml(f, selectedFiles) {
    const c = filesCleanFileData(f);
    const isSelected = selectedFiles.has(f.path);
    const titleAttr = escapeHtml(f.name);
    const openBtn = f.is_dir
        ? `<button type="button" class="file-grid-open file-open-trigger" data-action="files-nav" data-path="${escapeHtml(f.path)}" title="${escapeHtml(t('files.open'))}" aria-label="${titleAttr}">${c.thumbHtml}<span class="file-grid-name">${escapeHtml(f.name)}</span></button>`
        : `<button type="button" class="file-grid-open file-open-trigger" ${c.openAttrs} title="${escapeHtml(t('files.open'))}" aria-label="${titleAttr}">${c.thumbHtml}<span class="file-grid-name">${escapeHtml(f.name)}</span></button>`;
    return `<div class="file-grid-card${isSelected ? ' selected' : ''}" draggable="true" ${c.dblclick} data-file-path="${escapeHtml(f.path)}">
        <div class="file-grid-head">
            <input type="checkbox" class="file-row-checkbox" ${isSelected ? 'checked' : ''} data-action="files-toggle-row" data-path="${escapeHtml(f.path)}" aria-label="${escapeHtml(t('files.select_row', { name: f.name }))}">
            ${f.is_dir ? c.moreBtn : ''}
        </div>
        ${openBtn}
        <div class="file-grid-meta">${f.is_dir ? '-' : formatBytes(f.size)} · ${c.date}</div>
        <div class="file-grid-type">${c.typeHtml}</div>
    </div>`;
}

function filesSyncToolbarControls() {
    const mode = getFilesViewMode();
    const sort = getFilesSort();
    const select = getTabEl('files-sort');
    if (select) select.value = sort;
    document.querySelectorAll('.file-view-toggle').forEach(btn => {
        const active = btn.dataset.viewMode === mode;
        btn.classList.toggle('active', active);
        btn.setAttribute('aria-pressed', active ? 'true' : 'false');
    });
    const gridSelectWrap = document.getElementById(`pd-check-all-grid-wrap-${activeTabId}`);
    if (gridSelectWrap) gridSelectWrap.classList.toggle('hidden', mode !== 'grid');
}

export function filesRenderEntries(files, tbody) {
    const mode = getFilesViewMode();
    const table = tbody.closest ? tbody.closest('table') : null;
    if (table) table.classList.toggle('files-grid-mode', mode === 'grid');
    if (!files || files.length === 0) {
        tbody.innerHTML = renderEmptyState({
            message: t('files.empty_folder'),
            hint: t('files.empty_folder_hint'),
            action: { variant: 'primary', dataAction: 'files-mkdir', text: t('files.new_folder') },
            colspan: 5,
        });
        return;
    }
    if (!tabStates[activeTabId]) tabStates[activeTabId] = { currentProject: null, filesCurrentPath: '/' };
    if (!tabStates[activeTabId].selectedFiles) tabStates[activeTabId].selectedFiles = new Set();
    const selectedFiles = tabStates[activeTabId].selectedFiles;
    let sorted = sortFileEntries(files);
    const customOrder = currentProject ? getFilesCustomOrder(currentProject.id, filesCurrentPath) : null;
    if (customOrder) sorted = applyCustomOrder(sorted, customOrder);
    if (mode === 'grid') {
        tbody.innerHTML = `<tr class="file-grid-row"><td colspan="5"><div class="file-grid">${sorted.map(f => filesGridCardHtml(f, selectedFiles)).join('')}</div></td></tr>`;
    } else {
        tbody.innerHTML = sorted.map(f => filesListRowHtml(f, selectedFiles)).join('');
    }
    filesBindThumbFallbacks(tbody);
    filesUpdateBulkBar();
}

export function filesLoadDir() {
    const tbody = getTabEl('file-list');
    if (!tbody || !currentProject) return;
    const mode = getFilesViewMode();
    const table = tbody.closest ? tbody.closest('table') : null;
    if (table) table.classList.toggle('files-grid-mode', mode === 'grid');
    tbody.innerHTML = mode === 'grid'
        ? `<tr class="file-grid-row"><td colspan="5">${renderSkeletonGrid(6)}</td></tr>`
        : renderSkeletonTable(5, 6);
    apiRaw(`/api/files?action=list&project_id=${currentProject.id}&path=${encodeURIComponent(filesCurrentPath)}`)
        .then(r => r.json())
        .then(files => {
            filesRenderEntries(files, tbody);
            const filterInput = getTabEl('files-filter');
            if (filterInput && filterInput.value) filesApplyFilter(activeTabId, filterInput.value);
        })
        .catch(e => { console.error('filesLoadDir error:', e); tbody.innerHTML = renderEmptyState({ message: t('files.load_error', { message: (e.message || e) }), action: { variant: 'outline', dataAction: 'files-retry', text: t('common.retry') }, colspan: 5 }); });
    filesSyncToolbarControls();
    filesUpdateBreadcrumb();
}

export function getFileIcon(name) {
    const ext = name.split('.').pop().toLowerCase();
    const icons = {
        pdf: '\uD83D\uDCC4', doc: '\uD83D\uDCDD', docx: '\uD83D\uDCDD', txt: '\uD83D\uDCDD',
        xls: '\uD83D\uDCCA', xlsx: '\uD83D\uDCCA', csv: '\uD83D\uDCCA',
        jpg: '\uD83D\uDDBC', jpeg: '\uD83D\uDDBC', png: '\uD83D\uDDBC', gif: '\uD83D\uDDBC', svg: '\uD83D\uDDBC',
        mp4: '\uD83C\uDFAC', mov: '\uD83C\uDFAC', avi: '\uD83C\uDFAC',
        mp3: '\uD83C\uDFB5', wav: '\uD83C\uDFB5',
        zip: '\uD83D\uDCE6', rar: '\uD83D\uDCE6',
        psd: '\uD83C\uDFA8', ai: '\uD83C\uDFA8', prproj: '\uD83C\uDFA8',
    };
    return icons[ext] || '\uD83D\uDCC4';
}

// Extension to type label map for the "Tipo" column
// Derived from is_dir + extension; backend does not provide mime or per-file sync state
const FILE_TYPE_MAP = {
    // Documentos
    txt: 'files.type_document', md: 'files.type_document', rtf: 'files.type_document', tex: 'files.type_document',
    pdf: 'files.type_pdf',
    doc: 'files.type_document', docx: 'files.type_document', odt: 'files.type_document',
    // Hojas de cálculo
    xls: 'files.type_spreadsheet', xlsx: 'files.type_spreadsheet', ods: 'files.type_spreadsheet', csv: 'files.type_spreadsheet',
    // Imágenes
    jpg: 'files.type_image', jpeg: 'files.type_image', png: 'files.type_image', gif: 'files.type_image', svg: 'files.type_image', webp: 'files.type_image', bmp: 'files.type_image', tiff: 'files.type_image', ico: 'files.type_image',
    // Vídeo
    mp4: 'files.type_video', mov: 'files.type_video', avi: 'files.type_video', mkv: 'files.type_video', webm: 'files.type_video', flv: 'files.type_video', wmv: 'files.type_video',
    // Audio
    mp3: 'files.type_audio', wav: 'files.type_audio', flac: 'files.type_audio', ogg: 'files.type_audio', m4a: 'files.type_audio', aac: 'files.type_audio',
    // Código
    js: 'files.type_code', ts: 'files.type_code', jsx: 'files.type_code', tsx: 'files.type_code',
    py: 'files.type_code', rb: 'files.type_code', php: 'files.type_code', java: 'files.type_code', cpp: 'files.type_code', c: 'files.type_code', h: 'files.type_code', hpp: 'files.type_code',
    cs: 'files.type_code', go: 'files.type_code', rs: 'files.type_code', swift: 'files.type_code', kt: 'files.type_code',
    html: 'files.type_code', htm: 'files.type_code', css: 'files.type_code', scss: 'files.type_code', sass: 'files.type_code', less: 'files.type_code',
    json: 'files.type_code', xml: 'files.type_code', yaml: 'files.type_code', yml: 'files.type_code', toml: 'files.type_code',
    sql: 'files.type_code', sh: 'files.type_code', bat: 'files.type_code', ps1: 'files.type_code',
    // Archivos comprimidos
    zip: 'files.type_archive', rar: 'files.type_archive', '7z': 'files.type_archive', tar: 'files.type_archive', gz: 'files.type_archive', bz2: 'files.type_archive', xz: 'files.type_archive',
    // Otros
    psd: 'files.type_design', ai: 'files.type_design', fig: 'files.type_design', sketch: 'files.type_design', xd: 'files.type_design',
    prproj: 'files.type_project', aep: 'files.type_project', fcp: 'files.type_project',
    exe: 'files.type_executable', dll: 'files.type_executable', so: 'files.type_executable', dylib: 'files.type_executable', app: 'files.type_executable',
    apk: 'files.type_executable', ipa: 'files.type_executable',
    db: 'files.type_database', sqlite: 'files.type_database', sqlitedb: 'files.type_database',
    log: 'files.type_log',
    font: 'files.type_font', ttf: 'files.type_font', otf: 'files.type_font', woff: 'files.type_font', woff2: 'files.type_font',
};

export function getFileType(file) {
    if (file.is_dir) return t('files.type_folder');
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    const key = FILE_TYPE_MAP[ext];
    return key ? t(key) : t('files.type_file');
}

// D-25.6-13: category for visual badge treatment. Uses extension rules only
// (same source as getFileType / 24.21 classification). No new backend state.
export function getFileTypeCategory(file) {
    if (file.is_dir) return 'folder';
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    if (['jpg', 'jpeg', 'png', 'gif', 'svg', 'webp', 'bmp', 'tiff', 'ico', 'avif'].includes(ext)) return 'image';
    if (['mp4', 'mov', 'avi', 'mkv', 'webm', 'flv', 'wmv'].includes(ext)) return 'video';
    if (['mp3', 'wav', 'flac', 'ogg', 'm4a', 'aac'].includes(ext)) return 'audio';
    if (['pdf'].includes(ext)) return 'pdf';
    if (['txt', 'md', 'rtf', 'tex', 'doc', 'docx', 'odt'].includes(ext)) return 'document';
    if (['xls', 'xlsx', 'ods', 'csv'].includes(ext)) return 'spreadsheet';
    if (['js', 'ts', 'jsx', 'tsx', 'py', 'rb', 'php', 'java', 'cpp', 'c', 'h', 'hpp', 'cs', 'go', 'rs', 'swift', 'kt', 'html', 'htm', 'css', 'scss', 'sass', 'less', 'json', 'xml', 'yaml', 'yml', 'toml', 'sql', 'sh', 'bat', 'ps1'].includes(ext)) return 'code';
    if (['zip', 'rar', '7z', 'tar', 'gz', 'bz2', 'xz'].includes(ext)) return 'archive';
    if (['psd', 'ai', 'fig', 'sketch', 'xd', 'prproj', 'aep', 'fcp'].includes(ext)) return 'design';
    return 'file';
}

export function renderFileTypeBadge(label, category, kindLabel = '') {
    const cat = category || 'file';
    const kindClass = kindLabel ? ' file-type-badge--marked' : '';
    return `<span class="file-type-badge file-type-badge--${escapeHtml(cat)}${kindClass}">${escapeHtml(label)}</span>`;
}

export function filesUpdateBreadcrumb() {
    const container = getTabEl('file-breadcrumb');
    if (!container) return;
    const parts = filesCurrentPath.split('/').filter(Boolean);
    let html = `<button class="btn btn-secondary btn-sm dash-icon-btn breadcrumb-home" data-action="files-nav" data-path="/" style="padding:2px 6px;" title="${escapeHtml(t('files.root'))}" aria-label="${escapeHtml(t('files.root'))}"><svg aria-hidden="true" focusable="false" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V21h14V9.5"/><path d="M9 21v-6h6v6"/></svg></button>`;
    let cumulative = '';
    let currentPath = '/';
    parts.forEach((part, idx) => {
        cumulative += '/' + part;
        currentPath = cumulative;
        const p = cumulative;
        const label = part.length > 24 ? part.slice(0, 22) + '…' : part;
        const isLast = idx === parts.length - 1;
        html += `<span class="breadcrumb-sep" style="margin:0 2px;" aria-hidden="true">&rsaquo;</span>`;
        html += `<button class="btn btn-secondary btn-sm breadcrumb-part" data-action="files-nav" data-path="${escapeHtml(p)}" title="${escapeHtml(p)}" aria-label="${escapeHtml(p)}"${isLast ? ' aria-current="page"' : ''} style="padding:2px 6px;max-width:200px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${escapeHtml(label)}</button>`;
    });
    // Add "Subir" button when not at root
    if (filesCurrentPath !== '/') {
        const parentPath = filesCurrentPath.substring(0, filesCurrentPath.lastIndexOf('/')) || '/';
        html = `<button class="btn btn-secondary btn-sm breadcrumb-up" data-action="files-nav" data-path="${escapeHtml(parentPath)}" title="${escapeHtml(t('files.up_parent_title'))}" aria-label="${escapeHtml(t('files.up'))}">↑ ${escapeHtml(t('files.up'))}</button>` + html;
    }
    container.innerHTML = html;
}

export function filesGetSelectedPaths() {
    if (!activeTabId || !tabStates[activeTabId] || !tabStates[activeTabId].selectedFiles) return [];
    return Array.from(tabStates[activeTabId].selectedFiles);
}

export function filesUpdateBulkBar() {
    if (!activeTabId) return;
    const bulkBar = document.getElementById(`pd-bulk-bar-${activeTabId}`);
    const countEl = document.getElementById(`pd-bulk-count-${activeTabId}`);
    const checkAll = document.getElementById(`pd-check-all-${activeTabId}`);
    const gridCheckAll = document.getElementById(`pd-check-all-grid-${activeTabId}`);
    if (!bulkBar || !countEl || !checkAll) return;
    const selected = filesGetSelectedPaths();
    const count = selected.length;
    if (count > 0) {
        bulkBar.classList.remove('hidden');
        countEl.textContent = t('files.selected_count', { count });
    } else {
        bulkBar.classList.add('hidden');
        countEl.textContent = t('files.selected_none');
        // Nothing selected means nothing to search: drop a stale query so it
        // does not reappear (and hide rows) on the next selection.
        filesResetBulkSearch(activeTabId);
    }
    filesApplyBulkSearch();
    // Update select-all checkbox state (both table header and grid toolbar
    // controls), counting only entries that are actually visible.
    const tbody = getTabEl('file-list');
    const checkboxes = tbody ? Array.from(tbody.querySelectorAll('.file-row-checkbox')) : [];
    const visibleCheckboxes = checkboxes.filter(cb => {
        if (cb.disabled) return false;
        const row = cb.closest('[data-file-path]');
        return !row || row.style.display !== 'none';
    });
    const allChecked = visibleCheckboxes.length > 0 && visibleCheckboxes.every(cb => cb.checked);
    const someChecked = visibleCheckboxes.length > 0 && !allChecked && visibleCheckboxes.some(cb => cb.checked);
    [checkAll, gridCheckAll].forEach(box => {
        if (!box) return;
        box.checked = allChecked;
        box.indeterminate = someChecked;
    });
}

// filesApplyVisibility is the single writer of row/card visibility. It ANDs
// the view-only name filter with the selection-scoped bulk search so neither
// overwrites the other's style.display.
export function filesApplyVisibility(tabId) {
    const targetTab = tabId || activeTabId;
    if (!targetTab) return { matched: 0, total: 0 };
    const state = tabStates[targetTab] || {};
    const filterQuery = state.nameFilter || '';
    const bulkQuery = (state.bulkSearch || '').trim();
    const selected = targetTab === activeTabId
        ? new Set(filesGetSelectedPaths())
        : new Set(Array.from(state.selectedFiles || []));
    const tbody = targetTab === activeTabId
        ? getTabEl('file-list')
        : document.getElementById(`pd-file-list-${targetTab}`);
    const rows = tbody ? tbody.querySelectorAll('[data-file-path]') : [];

    let matched = 0;
    rows.forEach(row => {
        const path = row.dataset.filePath || '';
        const name = path.split('/').pop() || path;
        const visible = filesEntryVisible({ name, path, filterQuery, bulkQuery, selected });
        if (bulkQuery && visible) matched++;
        if (!bulkQuery) row.classList.remove('u-js-hidden');
        row.style.display = visible ? '' : 'none';
    });

    const counter = document.getElementById(`pd-bulk-search-count-${targetTab}`);
    if (counter) {
        const total = selected.size;
        counter.textContent = bulkQuery
            ? t('files.search_match_count', { matched, total })
            : '';
    }
    return { matched, total: selected.size };
}

// filesApplyBulkSearch hides every row that the active query does not match
// (while still honoring the active name filter), so the visible table is
// exactly the selection the bulk actions will apply to. Matching is a
// case-insensitive substring test on the file name, not the full path: typing
// "pecka" finds "Peekaboo (Instrumental).m4a" wherever it sits in the tree.
// Returns the match count for the "x de y" readout.
export function filesApplyBulkSearch() {
    if (!activeTabId) return { matched: 0, total: 0 };
    return filesApplyVisibility(activeTabId);
}

// filesBulkSearch narrows the selection as the user types. The selection
// itself is never touched: filtering only decides what stays visible, so a
// name that matches a selected file keeps it selected.
export function filesBulkSearch(tabId, value) {
    if (!tabStates[tabId]) return;
    const state = tabStates[tabId];
    const query = value || '';
    if (query.trim() && !state.bulkSearchSnapshot) {
        // Snapshot once per search so Escape can put the selection back the
        // way it was before the query narrowed it.
        state.bulkSearchSnapshot = Array.from(state.selectedFiles || []);
    }
    state.bulkSearch = query;
    filesUpdateBulkBar();
}

export function filesBulkSearchKey(event, tabId) {
    if (event.key !== 'Escape') return;
    event.preventDefault();
    filesBulkSearchClose(tabId);
}

// Escape dismisses the search: query gone, counter gone, rows all visible
// again and the selection restored to the snapshot taken when the search
// started. The field stays in the bar (empty and blurred) so the next search
// does not require re-selecting first.
export function filesBulkSearchClose(tabId) {
    if (!tabStates[tabId]) return;
    const state = tabStates[tabId];
    const input = document.getElementById(`pd-bulk-search-${tabId}`);
    if (input) {
        input.value = '';
        input.blur();
    }
    state.bulkSearch = '';
    if (state.bulkSearchSnapshot) {
        // Only restore paths still on screen: a reload since the snapshot
        // would otherwise leave phantom entries in the count.
        const tbody = getTabEl('file-list');
        const present = new Set(tbody
            ? Array.from(tbody.querySelectorAll('[data-file-path]')).map(r => r.dataset.filePath)
            : []);
        state.selectedFiles = new Set(state.bulkSearchSnapshot.filter(p => present.has(p)));
        state.bulkSearchSnapshot = null;
        filesSyncSelectionUI();
    }
    filesUpdateBulkBar();
}

export function filesResetBulkSearch(tabId) {
    if (!tabStates[tabId]) return;
    const state = tabStates[tabId];
    if (!state.bulkSearch && !state.bulkSearchSnapshot) return;
    state.bulkSearch = '';
    state.bulkSearchSnapshot = null;
    const input = document.getElementById(`pd-bulk-search-${tabId}`);
    if (input) input.value = '';
}

// filesSyncSelectionUI mirrors selectedFiles onto the rendered checkboxes and
// row highlights, for the paths that changed without a checkbox event (search
// restore, clear).
export function filesSyncSelectionUI() {
    const tbody = getTabEl('file-list');
    if (!tbody) return;
    const selected = new Set(filesGetSelectedPaths());
    tbody.querySelectorAll('[data-file-path]').forEach(row => {
        const checkbox = row.querySelector('.file-row-checkbox');
        const isSelected = selected.has(row.dataset.filePath);
        if (checkbox) checkbox.checked = isSelected;
        row.classList.toggle('selected', isSelected);
    });
}

export function filesToggleRow(tabId, path, checkbox) {
    if (!tabStates[tabId]) tabStates[tabId] = { currentProject: null, filesCurrentPath: '/' };
    if (!tabStates[tabId].selectedFiles) tabStates[tabId].selectedFiles = new Set();
    const selectedFiles = tabStates[tabId].selectedFiles;
    if (checkbox.checked) {
        selectedFiles.add(path);
    } else {
        selectedFiles.delete(path);
    }
    // Update row/card visual state
    const row = checkbox.closest('[data-file-path]');
    if (row) row.classList.toggle('selected', checkbox.checked);
    filesUpdateBulkBar();
}

export function filesToggleSelectAll(tabId, sourceCheckbox) {
    if (!tabStates[tabId]) tabStates[tabId] = { currentProject: null, filesCurrentPath: '/' };
    if (!tabStates[tabId].selectedFiles) tabStates[tabId].selectedFiles = new Set();
    const selectedFiles = tabStates[tabId].selectedFiles;
    const checkAll = document.getElementById(`pd-check-all-${tabId}`);
    const gridCheckAll = document.getElementById(`pd-check-all-grid-${tabId}`);
    if (!checkAll) return;
    const checked = sourceCheckbox && typeof sourceCheckbox.checked === 'boolean'
        ? sourceCheckbox.checked
        : checkAll.checked;
    const tbody = tabId === activeTabId
        ? getTabEl('file-list')
        : document.getElementById(`pd-file-list-${tabId}`);
    const checkboxes = tbody ? tbody.querySelectorAll('.file-row-checkbox') : [];
    // Only act on entries the user can actually see: hidden rows (name filter
    // or bulk search) must never be swept into the selection by select-all.
    checkboxes.forEach(cb => {
        const row = cb.closest('[data-file-path]');
        if (row && row.style.display === 'none') return;
        const path = row ? row.dataset.filePath : null;
        if (path) {
            cb.checked = checked;
            if (checked) {
                selectedFiles.add(path);
            } else {
                selectedFiles.delete(path);
            }
            if (row) row.classList.toggle('selected', checked);
        }
    });
    [checkAll, gridCheckAll].forEach(box => { if (box) box.checked = checked; });
    filesUpdateBulkBar();
}

export function filesClearSelection() {
    if (!activeTabId || !tabStates[activeTabId]) return;
    tabStates[activeTabId].selectedFiles = new Set();
    filesResetBulkSearch(activeTabId);
    const checkAll = document.getElementById(`pd-check-all-${activeTabId}`);
    if (checkAll) checkAll.checked = false;
    const gridCheckAll = document.getElementById(`pd-check-all-grid-${activeTabId}`);
    if (gridCheckAll) gridCheckAll.checked = false;
    filesSyncSelectionUI();
    filesUpdateBulkBar();
}

export async function filesBulkAction(tabId, action) {
    const paths = filesGetSelectedPaths();
    if (paths.length === 0) {
        showToast(t('files.none_selected'), 'warning');
        return;
    }
    
    const actionLabels = {
        delete: t('files.action_delete'),
        persistent: t('files.action_mark_persistent'),
        project_file: t('files.action_mark_project_file')
    };
    
    const actionLabel = actionLabels[action] || action;
    const projectId = currentProject.id;
    
    // Show confirmation modal with file list
    const displayPaths = paths.slice(0, 5);
    const moreCount = paths.length - 5;
    let message = t('files.bulk_confirm_message', { action: actionLabel, count: paths.length }) + '\n\n';
    message += displayPaths.map(p => `• ${p}`).join('\n');
    if (moreCount > 0) {
        message += '\n' + t('files.bulk_more', { count: moreCount });
    }
    
    let confirmed = false;
    
    if (action === 'delete') {
        // For delete, require typing "ELIMINAR"
        confirmed = await ConfirmationModal.show(message, {
            title: t('files.bulk_delete_title'),
            confirmText: t('files.action_delete'),
            cancelText: t('common.cancel'),
            variant: 'danger',
            requireInput: t('files.bulk_delete_confirm_word'),
            inputPlaceholder: t('files.bulk_delete_placeholder')
        });
    } else {
        confirmed = await ConfirmationModal.show(message, {
            title: t('files.bulk_action_title', { action: actionLabel.toLowerCase() }),
            confirmText: actionLabel,
            cancelText: t('common.cancel'),
            variant: action === 'persistent' ? 'primary' : 'secondary'
        });
    }
    
    if (!confirmed) return;
    
    // Call the bulk API. project_id and action travel in the query string:
    // FilesHandler.ServeHTTP reads them from there, so a body-only POST is
    // refused with "project_id required" before it ever reaches the body.
    // The query action selects the handler ("bulk"); the operation itself
    // (delete / persistent / project_file / edit) travels in the body.
    try {
        const resp = await apiRaw(`/api/files/bulk?project_id=${projectId}&action=bulk`, {
            method: 'POST',
            body: JSON.stringify({ project_id: projectId, paths, action })
        });
        const result = await resp.json();
        
        if (!resp.ok) {
            showToast(translateError(result.error || result) || t('files.bulk_action_error'), 'error');
            return;
        }
        
        // Show results
        const succeeded = result.succeeded || [];
        const failed = result.failed || [];
        
        if (succeeded.length > 0) {
            showToast(t(action === 'delete' ? 'files.bulk_delete_success' : 'files.bulk_update_success', { count: succeeded.length }), 'success');
        }
        if (failed.length > 0) {
            const reasons = failed.map(f => `${f.path}: ${filesBulkFailureText(f.reason)}`).join('; ');
            showToast(t('files.bulk_failed', { count: failed.length, reasons }), 'error');
        }
        
        // Refresh the file list and clear selection
        filesClearSelection();
        filesLoadDir();
        
    } catch (e) {
        showToast(translateError(e) || t('error.connection'), 'error');
    }
}

// The two owner kinds the bulk edit modal can apply, with the label used in
// every user-facing string so the toast and the button always agree.
function getBulkEditKinds() {
    return {
        persistent: {
            label: t('files.kind_persistent'),
            action: t('files.kind_make_persistent'),
            hint: t('files.kind_persistent_hint')
        },
        project_file: {
            label: t('files.kind_project_file'),
            action: t('files.kind_make_project_file'),
            hint: t('files.kind_project_file_hint')
        }
    };
}

// Server reasons are English and logged server-side; the UI shows them in
// Spanish. An unknown reason falls through untouched rather than being hidden.
function getBulkFailureReasons() {
    return {
        'not found': t('files.reason_not_found'),
        'access denied': t('files.reason_access_denied'),
        'failed to mark': t('files.reason_failed_mark'),
        'failed to delete': t('files.reason_failed_delete'),
        'internal error': t('files.reason_internal_error')
    };
}

export function filesBulkFailureText(reason) {
    if (!reason) return t('files.reason_unknown');
    const reasons = getBulkFailureReasons();
    return reasons[reason] || reason;
}

// showBulkEditModal opens the kind picker for the current selection. The
// per-file checkboxes start on the rows the active search left visible, so
// 'search then edit' edits the matches rather than the whole selection.
export function showBulkEditModal(tabId) {
    if (!currentProject) return;
    const targetTabId = tabId || activeTabId;
    const selected = filesGetSelectedPaths();
    if (selected.length === 0) {
        showToast(t('files.none_selected'), 'warning');
        return;
    }

    const state = tabStates[targetTabId] || {};
    const query = (state.bulkSearch || '').trim().toLowerCase();
    const candidates = query
        ? selected.filter(p => (p.split('/').pop() || p).toLowerCase().includes(query))
        : selected;

    if (candidates.length === 0) {
        showToast(t('files.none_match_search'), 'warning');
        return;
    }

    const summary = document.getElementById('bulk-edit-summary');
    if (summary) {
        summary.textContent = query
            ? t('files.edit_summary_search', { candidates: candidates.length, selected: selected.length })
            : t('files.edit_summary', { count: selected.length });
    }

    const list = document.getElementById('bulk-edit-list');
    if (list) {
        list.innerHTML = candidates.map(p => {
            const name = p.split('/').pop() || p;
            const attrPath = escapeHtml(p);
            return `<label style="display:flex;align-items:center;gap:var(--space-2);cursor:pointer;">
                <input type="checkbox" class="bulk-edit-file" value="${attrPath}" checked style="width:auto;">
                <span>${escapeHtml(name)}</span>
                <span class="text-secondary text-xs">${escapeHtml(p)}</span>
            </label>`;
        }).join('');
    }

    const kindSelect = document.getElementById('bulk-edit-kind');
    if (kindSelect) kindSelect.value = 'persistent';
    filesBulkEditKindChanged();

    const modal = document.getElementById('bulk-edit-modal');
    if (!modal) return;
    modal.dataset.tabId = targetTabId;
    const trigger = document.activeElement;
    if (trigger && trigger.id) modal.querySelector('.modal-content').dataset.triggerId = trigger.id;
    if (modal instanceof HTMLDialogElement && typeof modal.showModal === 'function') { if (!modal.open) modal.showModal(); } else { modal.classList.add('active'); }
    trapFocus(modal);
}

// Keeps the submit button and the hint in step with the selected kind.
export function filesBulkEditKindChanged() {
    const kindSelect = document.getElementById('bulk-edit-kind');
    if (!kindSelect) return;
    const kinds = getBulkEditKinds();
    const kind = kinds[kindSelect.value] || kinds.persistent;
    const submit = document.getElementById('bulk-edit-submit');
    if (submit) submit.textContent = kind.action;
    const hint = document.getElementById('bulk-edit-kind-hint');
    if (hint) hint.textContent = kind.hint;
}

// submitBulkEdit applies the chosen kind to the ticked files via one
// action=edit request, then reports success and per-path failures separately:
// a batch that half-succeeded must not read as a plain success.
export async function submitBulkEdit() {
    const modal = document.getElementById('bulk-edit-modal');
    const list = document.getElementById('bulk-edit-list');
    const kindSelect = document.getElementById('bulk-edit-kind');
    if (!modal || !list || !kindSelect || !currentProject) return;

    const checked = Array.from(list.querySelectorAll('.bulk-edit-file:checked')).map(cb => cb.value);
    if (checked.length === 0) {
        showToast(t('files.select_one'), 'warning');
        return;
    }

    const kinds = getBulkEditKinds();
    const kind = kinds[kindSelect.value] ? kindSelect.value : 'persistent';
    const submitBtn = document.getElementById('bulk-edit-submit');
    if (submitBtn) submitBtn.disabled = true;

    try {
        // action=bulk picks the handler; "edit" is the operation and rides in
        // the body, the same shape every other bulk action uses.
        const resp = await apiRaw(`/api/files/bulk?project_id=${currentProject.id}&action=bulk`, {
            method: 'POST',
            body: JSON.stringify({ action: 'edit', kind, paths: checked })
        });
        const result = await resp.json();

        if (!resp.ok) {
            showToast(translateError(result.error || result) || t('files.bulk_edit_error'), 'error');
            return;
        }

        const succeeded = result.succeeded || [];
        const failed = result.failed || [];

        if (succeeded.length > 0) {
            const n = succeeded.length;
            showToast(t('files.bulk_marked_success', { count: n, kind: kinds[kind].label }), 'success');
        }
        if (failed.length > 0) {
            // Name the first few so the message stays readable; the count
            // still reports the true total.
            const MAX_SHOWN = 3;
            const shown = failed.slice(0, MAX_SHOWN)
                .map(f => t('files.bulk_edit_failed_item', { path: f.path, reason: filesBulkFailureText(f.reason) }))
                .join('; ');
            const rest = failed.length > MAX_SHOWN ? t('files.bulk_edit_more', { count: failed.length - MAX_SHOWN }) : '';
            showToast(t('files.bulk_edit_failed', { count: failed.length, details: shown + rest }), 'error');
        }

        closeModal('bulk-edit-modal');
        filesClearSelection();
        filesLoadDir();
    } catch (e) {
        showToast(translateError(e) || t('error.connection'), 'error');
    } finally {
        if (submitBtn) submitBtn.disabled = false;
    }
}

export function filesUpload() {
    const input = getTabEl('file-input');
    if (input) input.click();
}

// 24.5-GAP: registro de transferencias iniciadas desde el explorador de archivos
// para que aparezcan en el panel global de transferencias con progreso honesto.
export function registerManualTransfer(id, phase, name) {
    document.dispatchEvent(new CustomEvent('espejo:manual-transfer', { detail: { type: 'register', id, phase, name } }));
}

export function updateManualTransferProgress(id, bytes, total) {
    document.dispatchEvent(new CustomEvent('espejo:manual-transfer', { detail: { type: 'progress', id, bytes, total } }));
}

async function uploadFileChunked(file) {
	const initResp = await fetch(`/api/files?action=upload_init&project_id=${currentProject.id}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json', ...(typeof getAuthHeaders === 'function' ? getAuthHeaders() : {}) },
		body: JSON.stringify({ path: filesCurrentPath, name: file.name, size: file.size })
	});
	const initData = await initResp.json().catch(() => ({}));
	if (!initResp.ok) throw new Error(initData.error || t('files.upload_error'));
	let uploadId = initData.upload_id;
	let offset = Number(initData.received || 0);
	try {
		const st = await fetch(`/api/files?action=upload_status&project_id=${currentProject.id}&upload_id=${encodeURIComponent(uploadId)}`, {
			headers: (typeof getAuthHeaders === 'function' ? getAuthHeaders() : {})
		});
		if (st.ok) {
			const sd = await st.json().catch(() => ({}));
			if (typeof sd.received === 'number') offset = sd.received;
		}
	} catch {}
	const chunkSize = 8 * 1024 * 1024;
	while (offset < file.size) {
		const end = Math.min(offset + chunkSize, file.size);
		const chunk = file.slice(offset, end);
		const resp = await fetch(`/api/files?action=upload_chunk&project_id=${currentProject.id}&upload_id=${encodeURIComponent(uploadId)}&offset=${offset}`, {
			method: 'PUT',
			headers: { 'Content-Type': 'application/octet-stream', ...(typeof getAuthHeaders === 'function' ? getAuthHeaders() : {}) },
			body: chunk
		});
		const data = await resp.json().catch(() => ({}));
		if (resp.status === 409 && typeof data.received === 'number') { offset = data.received; continue; }
		if (!resp.ok) throw new Error(data.error || t('files.upload_error'));
		offset = typeof data.received === 'number' ? data.received : end;
	}
	const completeResp = await fetch(`/api/files?action=upload_complete&project_id=${currentProject.id}`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json', ...(typeof getAuthHeaders === 'function' ? getAuthHeaders() : {}) },
		body: JSON.stringify({ upload_id: uploadId })
	});
	const completeData = await completeResp.json().catch(() => ({}));
	if (!completeResp.ok) throw new Error(completeData.error || t('files.upload_error'));
	return completeData;
}

export async function filesHandleUpload(fileList) {
	if (!fileList || fileList.length === 0) return;
	const files = Array.from(fileList);
	showToast(t('files.uploading'), 'info', t('files.transfer_title'), 30000);
	try {
		for (let i = 0; i < files.length; i++) {
			await uploadFileChunked(files[i]);
		}
		showToast(t('files.upload_success'), 'success');
		loadFiles(filesCurrentPath);
		loadPendingUploads();
		loadPendingSummary();
	} catch (e) {
		const msg = (e && e.message) ? e.message : t('files.upload_error');
		showToast(msg, 'error');
	}
}
export function filesMkdir() {
    if (!currentProject) return;
    PromptModal.show(t('files.mkdir_prompt'), { placeholder: t('files.mkdir_placeholder') }).then(name => {
        if (!name) return;
        apiRaw(`/api/files?action=mkdir&project_id=${currentProject.id}`, {
            method: 'POST',
            body: JSON.stringify({ path: filesCurrentPath, name }),
        }).then(r => r.json()).then(() => filesLoadDir()).catch((e) => showToast(translateError(e) || t('files.mkdir_error'), 'error'));
    });
}

export async function filesDelete(path, name) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show(t('files.delete_confirm', { name }))) return;
    apiRaw(`/api/files?action=delete&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, { method: 'DELETE' })
        .then(r => r.json()).then(() => filesLoadDir()).catch((e) => showToast(translateError(e) || t('files.delete_error'), 'error'));
}

export function filesParentPath(path) {
    return filesParentPathCore(path);
}

// filesRename renames/moves an entry via the existing /api/files?action=move
// endpoint (source -> sibling target). It never sends an absolute path: the
// target is the same server-relative folder plus the new leaf name.
export async function filesRename(path, currentName) {
    if (!currentProject) return;
    const name = currentName || path.split('/').pop() || path;
    const newName = await PromptModal.show(t('files.rename_prompt', { name }), {
        title: t('files.rename'),
        defaultValue: name,
        confirmText: t('files.rename'),
        cancelText: t('common.cancel'),
    });
    if (newName === null || newName === undefined) return;
    const trimmed = String(newName).trim();
    if (!trimmed || trimmed === name) return;
    if (!filesIsValidEntryName(trimmed)) {
        showToast(t('files.rename_invalid'), 'warning');
        return;
    }
    const parent = filesParentPath(path);
    const target = (parent === '/' ? '' : parent) + '/' + trimmed;
    // CR-01: never issue a move onto an existing sibling. Compare against the
    // currently rendered folder entries case-insensitively and exclude the
    // source itself so a case-only rename remains allowed. The backend also
    // rejects an existing destination with 409.
    const tbody = getTabEl('file-list');
    const siblingNames = tbody
        ? Array.from(tbody.querySelectorAll('[data-file-path]'))
            .map(el => el.dataset.filePath || '')
            .filter(p => p && p !== path)
            .map(p => p.split('/').pop() || '')
        : [];
    const caseOnlySelf = trimmed.toLowerCase() === name.toLowerCase();
    if (!caseOnlySelf && filesHasSiblingCollision(siblingNames, trimmed)) {
        showToast(t('files.rename_exists'), 'warning');
        return;
    }
    try {
        const resp = await apiRaw(`/api/files?action=move&project_id=${currentProject.id}`, {
            method: 'POST',
            body: JSON.stringify({ source: path, target }),
        });
        if (!resp.ok) {
            let msg = t('files.rename_error');
            try {
                const data = await resp.json();
                if (resp.status === 409 || (data && data.error === 'target already exists')) {
                    msg = t('files.rename_exists');
                } else if (data && data.error) {
                    msg = translateError(data.error) || msg;
                }
            } catch (_) { /* keep generic */ }
            showToast(msg, 'error');
            return;
        }
        // MJ-03: point any selection at the new path and remap the local
        // custom order so the renamed entry keeps its position.
        const state = activeTabId ? tabStates[activeTabId] : null;
        if (state && state.selectedFiles && state.selectedFiles.has(path)) {
            state.selectedFiles.delete(path);
            state.selectedFiles.add(target);
        }
        const order = getFilesCustomOrder(currentProject.id, filesCurrentPath);
        if (order) {
            filesSaveCustomOrder(
                currentProject.id,
                filesCurrentPath,
                order.map(p => (p === path ? target : p)),
            );
        }
        showToast(t('files.rename_success'), 'success');
        // MN-07: close the preview/folder modal that launched the rename so
        // its stale captured paths cannot be reused after the move.
        closeTopModal();
        filesLoadDir();
    } catch (e) {
        showToast(translateError(e) || t('files.rename_error'), 'error');
    }
}

async function filesCopyPath(path) {
	try {
		await navigator.clipboard.writeText(path);
		showToast(t('files.path_copied'), 'success');
	} catch {
		showToast(t('files.path_copy_error'), 'error');
	}
}

export function filesDirActions(path, name) {
    if (!currentProject) return;
    const safeName = name || path.split('/').pop() || path;
    openModal({
        title: safeName,
        content: `
            <div class="file-preview-meta">
                <dl class="file-preview-meta-list">
                    <dt>${escapeHtml(t('common.name'))}</dt><dd><code>${escapeHtml(path)}</code></dd>
                    <dt>${escapeHtml(t('common.type'))}</dt><dd>${escapeHtml(t('files.type_folder'))}</dd>
                </dl>
            </div>`,
        actions: [
            {
                label: t('files.rename'),
                variant: 'secondary',
                onClick: () => { filesRename(path, safeName); },
            },
            {
                label: t('common.delete'),
                variant: 'danger',
                onClick: () => { filesDelete(path, safeName); },
            },
        ],
    });
}

export function filesDownload(path, name) {
    if (!currentProject) return;
    fetch(`/api/files?action=download&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, {
        credentials: 'same-origin'
    }).then(r => r.blob()).then(blob => {
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url; a.download = name; a.click();
        URL.revokeObjectURL(url);
    });
}

const FILE_PREVIEW_TEXT_EXTS = new Set(['txt', 'md', 'log', 'csv', 'json', 'xml', 'yaml', 'yml', 'toml', 'ini', 'conf', 'html', 'htm', 'css', 'js', 'ts', 'go', 'py', 'sh', 'sql', 'svg']);
const FILE_PREVIEW_IMAGE_EXTS = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'ico', 'avif']);
const FILE_PREVIEW_PDF_EXTS = new Set(['pdf']);
const FILE_PREVIEW_VIDEO_EXTS = new Set(['mp4', 'mov', 'avi', 'mkv', 'webm', 'flv', 'wmv']);
const FILE_THUMB_EXTS = new Set(['jpg', 'jpeg', 'png', 'gif', 'webp', 'bmp', 'mp4', 'mov', 'avi', 'mkv', 'webm', 'flv', 'wmv']);

export function filesCanThumbnail(name) {
    const ext = (name.split('.').pop() || '').toLowerCase();
    return FILE_THUMB_EXTS.has(ext);
}

export function filesBindThumbFallbacks(container) {
    if (!container) return;
    container.querySelectorAll('img.file-thumb').forEach((img) => {
        img.addEventListener('error', () => {
            const fallback = document.createElement('span');
            fallback.className = 'file-icon';
            const row = img.closest('[data-file-path]');
            const path = row ? (row.dataset.filePath || '') : '';
            const name = path.split('/').pop() || '';
            fallback.textContent = getFileIcon(name);
            img.replaceWith(fallback);
        }, { once: true });
    });
}

function filesPreviewKind(name) {
    const ext = (name.split('.').pop() || '').toLowerCase();
    if (FILE_PREVIEW_IMAGE_EXTS.has(ext)) return 'image';
    if (FILE_PREVIEW_PDF_EXTS.has(ext)) return 'pdf';
    if (FILE_PREVIEW_TEXT_EXTS.has(ext)) return 'text';
    if (FILE_PREVIEW_VIDEO_EXTS.has(ext)) return 'video';
    return 'other';
}

export async function filesOpen(path, name, size = 0, typeLabel = '') {
    if (!currentProject) return;
    const kind = filesPreviewKind(name);
    const safeName = name || path.split('/').pop() || path;
    const sizeLabel = Number(size) > 0 ? formatBytes(Number(size)) : '-';

    if (kind === 'video') {
		const body = document.createElement('div');
		body.className = 'change-preview-body file-preview-body';
		const src = `/api/files?action=download&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`;
		body.innerHTML = `
			<div class="file-preview-meta" style="width:100%;">
				<video controls preload="metadata" style="width:100%;max-height:70vh;border-radius:8px;background:#000;" src="${src}">
					${escapeHtml(t('files.preview_video_unsupported'))}
				</video>
				<dl class="file-preview-meta-list" style="margin-top:12px;">
					<dt>${escapeHtml(t('files.preview_meta_name'))}</dt><dd>${escapeHtml(safeName)}</dd>
					<dt>${escapeHtml(t('files.preview_meta_size'))}</dt><dd>${escapeHtml(sizeLabel)}</dd>
					<dt>${escapeHtml(t('files.preview_meta_type'))}</dt><dd>${escapeHtml(typeLabel || getFileType({ is_dir: false, name: safeName }))}</dd>
				</dl>
			</div>`;

		openModal({
			title: `${t('files.preview_title')}: ${safeName}`,
			content: body,
			size: 'lg',
			actions: [
				{
					label: t('files.copy_path'),
					variant: 'secondary',
					onClick: () => { filesCopyPath(path); },
				},
				{
					label: t('files.rename'),
					variant: 'secondary',
					onClick: () => { filesRename(path, safeName); },
				},
				{
					label: t('files.download'),
					variant: 'primary',
					onClick: () => { filesDownload(path, safeName); },
				},
				{
					label: t('files.delete_short'),
					variant: 'danger',
					onClick: () => { filesDelete(path, safeName); },
				},
			],
		});
		return;
	}

    if (kind === 'other') {
        const body = document.createElement('div');
        body.className = 'change-preview-body file-preview-body';
        body.innerHTML = `
            <div class="file-preview-meta file-preview-meta--compact">
                <div class="file-preview-video-icon" aria-hidden="true">${getFileIcon(safeName)}</div>
                <div style="flex:1;min-width:0;">
                    <dl class="file-preview-meta-list" style="margin-top:0;">
                        <dt>${escapeHtml(t('files.preview_meta_name'))}</dt><dd>${escapeHtml(safeName)}</dd>
                        <dt>${escapeHtml(t('files.preview_meta_size'))}</dt><dd>${escapeHtml(sizeLabel)}</dd>
                        <dt>${escapeHtml(t('files.preview_meta_type'))}</dt><dd>${escapeHtml(typeLabel || getFileType({ is_dir: false, name: safeName }))}</dd>
                    </dl>
                    <p class="text-secondary" style="margin-top:8px;">${escapeHtml(t('files.preview_unavailable'))}</p>
                </div>
            </div>`;
        openModal({
            title: `${t('files.preview_title')}: ${safeName}`,
            content: body,
            actions: [
                {
                    label: t('files.rename'),
                    variant: 'secondary',
                    onClick: () => { filesRename(path, safeName); },
                },
                {
                    label: t('files.download'),
                    variant: 'primary',
                    onClick: () => { filesDownload(path, safeName); },
                },
                {
                    label: t('files.delete_short'),
                    variant: 'danger',
                    onClick: () => { filesDelete(path, safeName); },
                },
            ],
        });
        return;
    }

    let response;
    try {
        response = await fetch(`/api/files?action=download&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, { credentials: 'same-origin' });
    } catch (err) {
        showToast(err?.message ? translateError(err.message) : t('files.preview_error'), 'error');
        return;
    }
    if (!response.ok) {
        showToast(t('files.preview_error'), 'error');
        return;
    }

    let blob;
    try {
        blob = await response.blob();
    } catch {
        showToast(t('files.preview_error'), 'error');
        return;
    }

    const body = document.createElement('div');
    body.className = 'change-preview-body file-preview-body';
    let objectUrl = '';
    if (kind === 'text') {
        // textContent (never innerHTML): a file must not execute scripts.
        const pre = document.createElement('pre');
        pre.className = 'change-preview-text';
        pre.textContent = typeof blob?.text === 'function' ? await blob.text() : '';
        body.appendChild(pre);
    } else {
        if (typeof URL !== 'undefined' && typeof URL.createObjectURL === 'function') {
            objectUrl = URL.createObjectURL(blob);
        }
        const element = document.createElement(kind === 'pdf' ? 'iframe' : 'img');
        element.className = kind === 'pdf' ? 'change-preview-pdf' : 'change-preview-image';
        element.setAttribute('src', objectUrl);
        if (kind === 'pdf') element.setAttribute('title', safeName);
        else element.setAttribute('alt', safeName);
        body.appendChild(element);
    }

    openModal({
        title: `${t('files.preview_title')}: ${safeName}`,
        content: body,
        size: 'lg',
        actions: [
            {
                label: t('files.rename'),
                variant: 'secondary',
                onClick: () => { filesRename(path, safeName); },
            },
            {
                label: t('files.download'),
                variant: 'primary',
                onClick: () => { filesDownload(path, safeName); },
            },
            {
                label: t('files.delete_short'),
                variant: 'danger',
                onClick: () => { filesDelete(path, safeName); },
            },
        ],
        onClose: objectUrl && typeof URL.revokeObjectURL === 'function'
            ? () => URL.revokeObjectURL(objectUrl)
            : undefined,
    });
}
