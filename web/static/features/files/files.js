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
import { escapeHtml } from '../../lib/escape.js';
import { showToast } from '../../ui/toast.js';
import { closeModal, trapFocus } from '../../ui/modal-dropdown.js';
import { renderEmptyState, renderSkeletonTable, formatBytes } from '../../ui/render-helpers.js';
import { ConfirmationModal, PromptModal } from '../../ui/dialogs.js';
import { activeTabId, tabStates } from '../ui/app-tabs.js';
import { currentProject, filesCurrentPath, setFilesCurrentPath } from '../shell/app-state.js';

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
    filesLoadDir();
}

export function filesLoadDir() {
    const tbody = getTabEl('file-list');
    if (!tbody || !currentProject) return;
    tbody.innerHTML = renderSkeletonTable(5, 6);
    apiRaw(`/api/files?action=list&project_id=${currentProject.id}&path=${encodeURIComponent(filesCurrentPath)}`)
        .then(r => r.json())
        .then(files => {
            if (!files || files.length === 0) { tbody.innerHTML = renderEmptyState({ message: 'Carpeta vacía', colspan: 6 }); return; }
            files.sort((a, b) => { if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1; return a.name.localeCompare(b.name); });
            // Ensure selectedFiles exists for this tab
            if (!tabStates[activeTabId]) tabStates[activeTabId] = { currentProject: null, filesCurrentPath: '/' };
            if (!tabStates[activeTabId].selectedFiles) tabStates[activeTabId].selectedFiles = new Set();
            const selectedFiles = tabStates[activeTabId].selectedFiles;
            tbody.innerHTML = files.map(f => {
                const icon = f.is_dir ? '\uD83D\uDCC1' : getFileIcon(f.name);
                const dblclick = f.is_dir ? ' data-file-dir="1"' : '';
                const date = new Date(f.modified).toLocaleDateString('es-ES', { day: '2-digit', month: 'short', year: 'numeric' });
                const isSelected = selectedFiles.has(f.path);
                return `<tr ${dblclick} data-file-path="${escapeHtml(f.path)}">
                    <td><input type="checkbox" class="file-row-checkbox" ${isSelected ? 'checked' : ''} data-action="files-toggle-row" data-path="${escapeHtml(f.path)}"></td>
                    <td><span class="file-name"><span class="file-icon">${icon}</span>${escapeHtml(f.name)}</span></td>
                    <td>${(() => { const kind = f.persistent_kind === 'project_file' ? 'Proyecto' : f.persistent_kind ? 'Persistente' : ''; return kind ? `${getFileType(f)} · ${kind}` : getFileType(f); })()}</td>
                    <!-- F-UAT-04 (owner 2026-10-12): a marked file keeps its
                         media type — the kind reads as a suffix ("Vídeo ·
                         Persistente") instead of eating it; unmarked files
                         keep the extension label (never blank — getFileType
                         falls back to "Archivo"). -->
                    <td>${f.is_dir ? '-' : formatBytes(f.size)}</td>
                    <td class="file-date">${date}</td>
                    <td>
                        ${!f.is_dir ? `<button class="btn btn-secondary btn-sm" data-action="files-download" data-path="${escapeHtml(f.path)}" data-name="${escapeHtml(f.name)}">Bajar</button>` : ''}
                        <button class="btn btn-danger btn-sm" data-action="files-delete" data-path="${escapeHtml(f.path)}" data-name="${escapeHtml(f.name)}">X</button>
                    </td>
                </tr>`;
            }).join('');
            filesUpdateBulkBar();
        })
        .catch(e => { console.error('filesLoadDir error:', e); tbody.innerHTML = renderEmptyState({ message: 'Error al cargar: ' + escapeHtml(e.message || e), action: { variant: 'outline', dataAction: 'files-retry', text: 'Reintentar' }, colspan: 6 }); });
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
    txt: 'Documento', md: 'Documento', rtf: 'Documento', tex: 'Documento',
    pdf: 'PDF',
    doc: 'Documento', docx: 'Documento', odt: 'Documento',
    // Hojas de cálculo
    xls: 'Hoja de cálculo', xlsx: 'Hoja de cálculo', ods: 'Hoja de cálculo', csv: 'Hoja de cálculo',
    // Imágenes
    jpg: 'Imagen', jpeg: 'Imagen', png: 'Imagen', gif: 'Imagen', svg: 'Imagen', webp: 'Imagen', bmp: 'Imagen', tiff: 'Imagen', ico: 'Imagen',
    // Vídeo
    mp4: 'Vídeo', mov: 'Vídeo', avi: 'Vídeo', mkv: 'Vídeo', webm: 'Vídeo', flv: 'Vídeo', wmv: 'Vídeo',
    // Audio
    mp3: 'Audio', wav: 'Audio', flac: 'Audio', ogg: 'Audio', m4a: 'Audio', aac: 'Audio',
    // Código
    js: 'Código', ts: 'Código', jsx: 'Código', tsx: 'Código',
    py: 'Código', rb: 'Código', php: 'Código', java: 'Código', cpp: 'Código', c: 'Código', h: 'Código', hpp: 'Código',
    cs: 'Código', go: 'Código', rs: 'Código', swift: 'Código', kt: 'Código',
    html: 'Código', htm: 'Código', css: 'Código', scss: 'Código', sass: 'Código', less: 'Código',
    json: 'Código', xml: 'Código', yaml: 'Código', yml: 'Código', toml: 'Código',
    sql: 'Código', sh: 'Código', bat: 'Código', ps1: 'Código',
    // Archivos comprimidos
    zip: 'Archivo', rar: 'Archivo', '7z': 'Archivo', tar: 'Archivo', gz: 'Archivo', bz2: 'Archivo', xz: 'Archivo',
    // Otros
    psd: 'Diseño', ai: 'Diseño', fig: 'Diseño', sketch: 'Diseño', xd: 'Diseño',
    prproj: 'Proyecto', aep: 'Proyecto', fcp: 'Proyecto',
    exe: 'Ejecutable', dll: 'Ejecutable', so: 'Ejecutable', dylib: 'Ejecutable', app: 'Ejecutable',
    apk: 'Ejecutable', ipa: 'Ejecutable',
    db: 'Base de datos', sqlite: 'Base de datos', sqlitedb: 'Base de datos',
    log: 'Log',
    font: 'Fuente', ttf: 'Fuente', otf: 'Fuente', woff: 'Fuente', woff2: 'Fuente',
};

export function getFileType(file) {
    if (file.is_dir) return 'Carpeta';
    const ext = (file.name.split('.').pop() || '').toLowerCase();
    return FILE_TYPE_MAP[ext] || 'Archivo';
}

export function filesUpdateBreadcrumb() {
    const container = getTabEl('file-breadcrumb');
    if (!container) return;
    const parts = filesCurrentPath.split('/').filter(Boolean);
    let html = '<button class="btn btn-secondary btn-sm" data-action="files-nav" data-path="/" style="padding:2px 6px;" title="Raíz">🏠</button>';
    let cumulative = '';
    for (const part of parts) {
        cumulative += '/' + part;
        const p = cumulative;
        html += '<span class="breadcrumb-sep" style="margin:0 2px;">&rsaquo;</span>';
        html += `<button class="btn btn-secondary btn-sm" data-action="files-nav" data-path="${escapeHtml(p)}" style="padding:2px 6px;">${escapeHtml(part)}</button>`;
    }
    // Add "Subir" button when not at root
    if (filesCurrentPath !== '/') {
        const parentPath = filesCurrentPath.substring(0, filesCurrentPath.lastIndexOf('/')) || '/';
        html = `<button class="btn btn-secondary btn-sm breadcrumb-up" data-action="files-nav" data-path="${escapeHtml(parentPath)}" title="Subir a carpeta padre" aria-label="Subir">↑ Subir</button>` + html;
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
    if (!bulkBar || !countEl || !checkAll) return;
    const selected = filesGetSelectedPaths();
    const count = selected.length;
    if (count > 0) {
        bulkBar.classList.remove('hidden');
        countEl.textContent = `${count} seleccionado${count !== 1 ? 's' : ''}`;
    } else {
        bulkBar.classList.add('hidden');
        countEl.textContent = '0 seleccionados';
        // Nothing selected means nothing to search: drop a stale query so it
        // does not reappear (and hide rows) on the next selection.
        filesResetBulkSearch(activeTabId);
    }
    filesApplyBulkSearch();
    // Update select-all checkbox state
    const tbody = getTabEl('file-list');
    const checkboxes = tbody ? tbody.querySelectorAll('.file-row-checkbox') : [];
    const visibleCheckboxes = Array.from(checkboxes).filter(cb => !cb.disabled);
    checkAll.checked = visibleCheckboxes.length > 0 && visibleCheckboxes.every(cb => cb.checked);
    checkAll.indeterminate = visibleCheckboxes.length > 0 && !checkAll.checked && Array.from(checkboxes).some(cb => cb.checked);
}

// filesApplyBulkSearch hides every row that the active query does not match,
// so the visible table is exactly the selection the bulk actions will apply
// to. Matching is a case-insensitive substring test on the file name, not the
// full path: typing "pecka" finds "Peekaboo (Instrumental).m4a" wherever it
// sits in the tree. Returns the match count for the "x de y" readout.
export function filesApplyBulkSearch() {
    if (!activeTabId) return { matched: 0, total: 0 };
    const state = tabStates[activeTabId] || {};
    const query = (state.bulkSearch || '').trim().toLowerCase();
    const selected = new Set(filesGetSelectedPaths());
    const tbody = getTabEl('file-list');
    const rows = tbody ? tbody.querySelectorAll('tr[data-file-path]') : [];

    let matched = 0;
    rows.forEach(row => {
        if (!query) {
            row.classList.remove('u-js-hidden'); row.style.display = '';
            return;
        }
        const path = row.dataset.filePath;
        const name = path.split('/').pop() || path;
        const hit = selected.has(path) && name.toLowerCase().includes(query);
        if (hit) matched++;
        row.style.display = hit ? '' : 'none';
    });

    const counter = document.getElementById(`pd-bulk-search-count-${activeTabId}`);
    if (counter) {
        const total = selected.size;
        counter.textContent = query
            ? `${matched} de ${total} archivo${total !== 1 ? 's' : ''} coincide${matched !== 1 ? 'n' : ''}`
            : '';
    }
    return { matched, total: selected.size };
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
            ? Array.from(tbody.querySelectorAll('tr[data-file-path]')).map(r => r.dataset.filePath)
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
    tbody.querySelectorAll('tr[data-file-path]').forEach(row => {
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
    // Update row visual state
    const row = checkbox.closest('tr');
    if (row) row.classList.toggle('selected', checkbox.checked);
    filesUpdateBulkBar();
}

export function filesToggleSelectAll(tabId) {
    if (!tabStates[tabId]) tabStates[tabId] = { currentProject: null, filesCurrentPath: '/' };
    if (!tabStates[tabId].selectedFiles) tabStates[tabId].selectedFiles = new Set();
    const selectedFiles = tabStates[tabId].selectedFiles;
    const checkAll = document.getElementById(`pd-check-all-${tabId}`);
    if (!checkAll) return;
    const tbody = getTabEl('file-list');
    const checkboxes = tbody ? tbody.querySelectorAll('.file-row-checkbox') : [];
    checkboxes.forEach(cb => {
        const row = cb.closest('tr');
        const path = row ? row.dataset.filePath : null;
        if (path) {
            cb.checked = checkAll.checked;
            if (checkAll.checked) {
                selectedFiles.add(path);
            } else {
                selectedFiles.delete(path);
            }
            if (row) row.classList.toggle('selected', checkAll.checked);
        }
    });
    filesUpdateBulkBar();
}

export function filesClearSelection() {
    if (!activeTabId || !tabStates[activeTabId]) return;
    tabStates[activeTabId].selectedFiles = new Set();
    filesResetBulkSearch(activeTabId);
    const checkAll = document.getElementById(`pd-check-all-${activeTabId}`);
    if (checkAll) checkAll.checked = false;
    filesSyncSelectionUI();
    filesUpdateBulkBar();
}

export async function filesBulkAction(tabId, action) {
    const paths = filesGetSelectedPaths();
    if (paths.length === 0) {
        showToast('No hay archivos seleccionados', 'warning');
        return;
    }
    
    const actionLabels = {
        delete: 'Eliminar',
        persistent: 'Marcar como persistente',
        project_file: 'Marcar como archivo de proyecto'
    };
    
    const actionLabel = actionLabels[action] || action;
    const projectId = currentProject.id;
    
    // Show confirmation modal with file list
    const displayPaths = paths.slice(0, 5);
    const moreCount = paths.length - 5;
    let message = `¿${actionLabel} ${paths.length} elemento${paths.length !== 1 ? 's' : ''}?\n\n`;
    message += displayPaths.map(p => `• ${p}`).join('\n');
    if (moreCount > 0) {
        message += `\n• ... y ${moreCount} m\u00e1s`;
    }
    
    let confirmed = false;
    
    if (action === 'delete') {
        // For delete, require typing "ELIMINAR"
        confirmed = await ConfirmationModal.show(message, {
            title: 'Confirmar eliminaci\u00f3n en lote',
            confirmText: 'Eliminar',
            cancelText: 'Cancelar',
            variant: 'danger',
            requireInput: 'ELIMINAR',
            inputPlaceholder: 'Escribe ELIMINAR para confirmar'
        });
    } else {
        confirmed = await ConfirmationModal.show(message, {
            title: `Confirmar ${actionLabel.toLowerCase()} en lote`,
            confirmText: actionLabel,
            cancelText: 'Cancelar',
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
            showToast(result.error || 'Error en acci\u00f3n en lote', 'error');
            return;
        }
        
        // Show results
        const succeeded = result.succeeded || [];
        const failed = result.failed || [];
        
        if (succeeded.length > 0) {
            showToast(`${succeeded.length} elemento${succeeded.length !== 1 ? 's' : ''} ${action === 'delete' ? 'eliminado' : 'actualizado'}${succeeded.length !== 1 ? 's' : ''} correctamente`, 'success');
        }
        if (failed.length > 0) {
            const reasons = failed.map(f => `${f.path}: ${f.reason}`).join('; ');
            showToast(`${failed.length} fallaron: ${reasons}`, 'error');
        }
        
        // Refresh the file list and clear selection
        filesClearSelection();
        filesLoadDir();
        
    } catch (e) {
        showToast('Error de conexi\u00f3n', 'error');
    }
}

// The two owner kinds the bulk edit modal can apply, with the label used in
// every user-facing string so the toast and the button always agree.
const BULK_EDIT_KINDS = {
    persistent: {
        label: 'persistente',
        action: 'Convertir a persistente',
        hint: 'Un archivo persistente no se borra por error y se sincroniza siempre con el resto del proyecto.'
    },
    project_file: {
        label: 'archivo de proyecto',
        action: 'Marcar como archivo de proyecto',
        hint: 'El archivo queda etiquetado como material del proyecto, visible para el resto de miembros.'
    }
};

// Server reasons are English and logged server-side; the UI shows them in
// Spanish. An unknown reason falls through untouched rather than being hidden.
const BULK_FAILURE_REASONS = {
    'not found': 'no encontrado',
    'access denied': 'sin permiso',
    'failed to mark': 'no se pudo marcar',
    'failed to delete': 'no se pudo eliminar',
    'internal error': 'error interno'
};

export function filesBulkFailureText(reason) {
    if (!reason) return 'error desconocido';
    return BULK_FAILURE_REASONS[reason] || reason;
}

// showBulkEditModal opens the kind picker for the current selection. The
// per-file checkboxes start on the rows the active search left visible, so
// 'search then edit' edits the matches rather than the whole selection.
export function showBulkEditModal(tabId) {
    if (!currentProject) return;
    const targetTabId = tabId || activeTabId;
    const selected = filesGetSelectedPaths();
    if (selected.length === 0) {
        showToast('No hay archivos seleccionados', 'warning');
        return;
    }

    const state = tabStates[targetTabId] || {};
    const query = (state.bulkSearch || '').trim().toLowerCase();
    const candidates = query
        ? selected.filter(p => (p.split('/').pop() || p).toLowerCase().includes(query))
        : selected;

    if (candidates.length === 0) {
        showToast('Ningún archivo seleccionado coincide con la búsqueda', 'warning');
        return;
    }

    const summary = document.getElementById('bulk-edit-summary');
    if (summary) {
        summary.textContent = query
            ? `${candidates.length} de ${selected.length} archivo${selected.length !== 1 ? 's' : ''} seleccionado${selected.length !== 1 ? 's' : ''} coincide${candidates.length !== 1 ? 'n' : ''} con la búsqueda`
            : `${selected.length} archivo${selected.length !== 1 ? 's' : ''} seleccionado${selected.length !== 1 ? 's' : ''}`;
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
    modal.classList.add('active');
    trapFocus(modal);
}

// Keeps the submit button and the hint in step with the selected kind.
export function filesBulkEditKindChanged() {
    const kindSelect = document.getElementById('bulk-edit-kind');
    if (!kindSelect) return;
    const kind = BULK_EDIT_KINDS[kindSelect.value] || BULK_EDIT_KINDS.persistent;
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
        showToast('Selecciona al menos un archivo', 'warning');
        return;
    }

    const kind = BULK_EDIT_KINDS[kindSelect.value] ? kindSelect.value : 'persistent';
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
            showToast(result.error || 'Error al editar los archivos', 'error');
            return;
        }

        const succeeded = result.succeeded || [];
        const failed = result.failed || [];

        if (succeeded.length > 0) {
            const n = succeeded.length;
            showToast(`${n} archivo${n !== 1 ? 's' : ''} marcado${n !== 1 ? 's' : ''} como ${BULK_EDIT_KINDS[kind].label}`, 'success');
        }
        if (failed.length > 0) {
            // Name the first few so the message stays readable; the count
            // still reports the true total.
            const MAX_SHOWN = 3;
            const shown = failed.slice(0, MAX_SHOWN)
                .map(f => `${f.path}: ${filesBulkFailureText(f.reason)} — omitido`)
                .join('; ');
            const rest = failed.length > MAX_SHOWN ? `; y ${failed.length - MAX_SHOWN} más` : '';
            showToast(`${failed.length} sin editar: ${shown}${rest}`, 'error');
        }

        closeModal('bulk-edit-modal');
        filesClearSelection();
        filesLoadDir();
    } catch (e) {
        showToast('Error de conexi\u00f3n', 'error');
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

export function filesHandleUpload(fileList) {
    if (!currentProject) return;
    const formData = new FormData();
    formData.append('path', filesCurrentPath);
    for (let i = 0; i < fileList.length; i++) formData.append('files', fileList[i]);
    const xhr = new XMLHttpRequest();
    xhr.open('POST', `/api/files?action=upload&project_id=${currentProject.id}`);
    showToast('Subiendo archivo(s)...', 'info', 'Transferencia', 30000);
    registerManualTransfer(currentProject.id, 'push', currentProject.name || 'Proyecto ' + currentProject.id);
    xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable) updateManualTransferProgress(currentProject.id, ev.loaded, ev.total);
    };
    xhr.onload = () => {
        if (xhr.status === 200) {
            showToast('Archivo(s) subido(s)', 'success');
            document.dispatchEvent(new CustomEvent('espejo:manual-transfer', { detail: { type: 'finish', id: currentProject.id, status: 'completado' } }));
            filesLoadDir();
            return;
        }
        let msg = 'Error al subir';
        try { const data = JSON.parse(xhr.responseText || ''); if (data && data.error) msg = String(data.error); } catch (_) { /* keep generic */ }
        showToast(msg, 'error');
        document.dispatchEvent(new CustomEvent('espejo:manual-transfer', { detail: { type: 'finish', id: currentProject.id, status: 'fallido' } }));
    };
    xhr.onerror = () => {
        showToast('Error de conexión al subir', 'error');
        document.dispatchEvent(new CustomEvent('espejo:manual-transfer', { detail: { type: 'finish', id: currentProject.id, status: 'fallido' } }));
    };
    xhr.send(formData);
}

export function filesMkdir() {
    if (!currentProject) return;
    PromptModal.show('Nombre de la nueva carpeta:', { placeholder: 'Nueva carpeta' }).then(name => {
        if (!name) return;
        apiRaw(`/api/files?action=mkdir&project_id=${currentProject.id}`, {
            method: 'POST',
            body: JSON.stringify({ path: filesCurrentPath, name }),
        }).then(r => r.json()).then(() => filesLoadDir()).catch(() => showToast('Error al crear carpeta', 'error'));
    });
}

export async function filesDelete(path, name) {
    if (!currentProject) return;
    if (!await ConfirmationModal.show('Eliminar "' + name + '"?')) return;
    apiRaw(`/api/files?action=delete&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, { method: 'DELETE' })
        .then(r => r.json()).then(() => filesLoadDir()).catch(() => showToast('Error al eliminar', 'error'));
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
