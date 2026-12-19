/**
 * Projects Feature - Detail module
 * Project detail view and settings
 */

import { api, projectsApi } from '../../core/api.js';
import { events, EventType } from '../../core/events.js';
import { signal, computed } from '../../core/store.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';

// State
const projectDetail = signal<any | null>(null);
const isLoading = signal(false);
const members = signal<any[]>([]);
const invites = signal<any[]>([]);
const persistent = signal<any[]>([]);
const extensionRules = signal<any[]>([]);
const scannedExtensions = signal<any[]>([]);

// Per-extension rules are a project policy (D-07/D-08), not feature settings
// (INV-15). These three values are the only accepted ones, mirrored from the
// database CHECK constraint. UI labels live here; rule values stay canonical.
export const EXTENSION_RULES = ['persistent', 'project', 'exclude'];
function extensionRuleLabel(value) {
	const labels = { persistent: t('projects.rule_persistent'), project: t('projects.rule_project'), exclude: t('projects.rule_exclude') };
	return labels[value] || value;
}
// El valor canÃ³nico de BD para Â«ProyectoÂ» es `include`; el menÃº global usa
// `project`. Ambos se muestran como Â«ProyectoÂ» y se escriben como `include`
// en una regla de proyecto, para que la push los clasifique como archivo de
// proyecto (antes `include` era un no-op y el botÃ³n parecÃ­a decorativo).
function ruleForDisplay(rule: string): string {
	return rule === 'include' || rule === 'project' ? 'project' : rule;
}
function ruleForWrite(rule: string): string {
	return rule === 'project' ? 'include' : rule;
}

// Initialize
export async function initProjectDetail(projectId: number) {
	await loadProjectDetail(projectId);
	await loadMembers(projectId);
	await loadInvites(projectId);
	await loadPersistent(projectId);
	await loadExtensionRules(projectId);
	
	// Listen for events
	events.on(EventType.PROJECT_UPDATED, async (data: any) => {
		if (data.projectId === projectId) await loadProjectDetail(projectId);
	});
	events.on(EventType.PROJECT_MEMBER_ADDED, async (data: any) => {
		if (data.projectId === projectId) await loadMembers(projectId);
	});
	events.on(EventType.PROJECT_MEMBER_REMOVED, async (data: any) => {
		if (data.projectId === projectId) await loadMembers(projectId);
	});
}

async function loadProjectDetail(projectId: number) {
	isLoading.set(true);
	try {
		const data = await projectsApi.get(projectId);
		projectDetail.set(data);
	} catch (error) {
		console.error('Failed to load project detail:', error);
	} finally {
		isLoading.set(false);
	}
}

async function loadMembers(projectId: number) {
	try {
		const data = await projectsApi.members.list(projectId);
		members.set(data || []);
	} catch (error) {
		console.error('Failed to load members:', error);
	}
}

async function loadInvites(projectId: number) {
	try {
		const data = await projectsApi.invites.list(projectId);
		invites.set(data || []);
	} catch (error) {
		console.error('Failed to load invites:', error);
	}
}

async function loadPersistent(projectId: number) {
	try {
		const data = await projectsApi.persistent(projectId);
		persistent.set(data || []);
	} catch (error) {
		console.error('Failed to load persistent resources:', error);
	}
}

// Rules reuse the already-mounted exclusions endpoint with ?view=rules: no new
// endpoint, queue or settings surface (INV-15/18).
async function loadExtensionRules(projectId: number) {
	try {
		const data = await api.get(`/projects/exclusions?project_id=${projectId}&view=rules`);
		extensionRules.set(data || []);
	} catch (error) {
		console.error('Failed to load extension rules:', error);
	}
}

// Escaneo de extensiones presentes en el proyecto (view=scan, mismo endpoint).
async function loadExtensionScan(projectId: number) {
	try {
		const data = await api.get(`/projects/exclusions?project_id=${projectId}&view=scan`);
		scannedExtensions.set(Array.isArray(data) ? data : []);
	} catch (error) {
		console.error('Failed to scan project extensions:', error);
		scannedExtensions.set([]);
	}
}

// Builds the chip descriptors for the project detail view. The extension list
// comes from the existing per-file persistent selection, so the chips replace
// that list instead of adding a parallel one; configured rules override the
// default (D-07/D-08/DELETE.md). Si hay recuentos escaneados, se incorporan
// para mostrar todas las extensiones presentes en el proyecto.
export function buildExtensionRuleChips(persistentResources: any[], rules: any[], scanned: any[] = []) {
	const byExt = new Map<string, string>();
	const counts = new Map<string, number>();
	for (const entry of scanned || []) {
		const ext = String(entry?.ext ?? '').toLowerCase();
		if (!ext && ext !== '') continue;
		// normalizar: sÃ³lo extensiones con punto (o vacÃ­a = sin extensiÃ³n)
		const key = ext === '' ? '' : (ext.startsWith('.') ? ext : '.' + ext);
		counts.set(key, Number(entry?.count) || 0);
		if (!byExt.has(key)) byExt.set(key, ruleForDisplay('include'));
	}
	for (const rule of rules || []) {
		const value = ruleForDisplay(rule.rule);
		if (EXTENSION_RULES.includes(value)) byExt.set(rule.ext, value);
	}
	for (const resource of persistentResources || []) {
		const path = resource.resource_path || resource.path || '';
		const dot = String(path).lastIndexOf('.');
		if (dot <= 0) continue;
		const ext = String(path).slice(dot).toLowerCase();
		if (!byExt.has(ext)) byExt.set(ext, ruleForDisplay('include'));
	}
	const rulesByExt = new Map<string, any>((rules || []).map((rule: any) => [rule.ext, rule]));
	return [...byExt.entries()]
		.sort(([a], [b]) => a.localeCompare(b))
		.map(([ext, rule]) => {
			const stored = rulesByExt.get(ext);
			const source = !stored ? 'derived' : (stored.source === 'global' ? 'global' : 'project');
			return {
				ext,
				rule,
				count: counts.has(ext) ? counts.get(ext) : null,
				configured: source === 'project',
				source,
				chips: EXTENSION_RULES.map(value => ({
					value,
					label: extensionRuleLabel(value),
					selected: value === rule,
				})),
			};
		});
}

// Getters
export function getProjectDetail() {
	return projectDetail;
}

export function getIsLoading() {
	return isLoading;
}

export function getMembers() {
	return members;
}

export function getInvites() {
	return invites;
}

export function getPersistent() {
	return persistent;
}

export function getExtensionRules() {
	return extensionRules;
}

// The chip surface lives inside the existing project-detail sidebar (INV-18):
// no new panel, tab or settings route. The extension is derived from the
// already-mounted persistent selection, so render never invents a second list.
let rulesProjectId: number | null = null;
let rulesContainer: HTMLElement | null = null;
const pendingRules = new Set<string>();
let pendingReset = false;
let rulesError = '';

function escapeChip(value: unknown): string {
	return String(value).replace(/[&<>"']/g, ch => ({
		'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
	}[ch] as string));
}

function repaintRules() {
	if (rulesContainer && rulesProjectId !== null) renderExtensionRuleChips(rulesProjectId, rulesContainer);
}

export function renderExtensionRuleChips(projectId: number, container?: HTMLElement | null) {
	rulesProjectId = projectId;
	if (container) rulesContainer = container;
	const target = container || rulesContainer;
	if (!target) return;

	const entries = buildExtensionRuleChips(persistent(), extensionRules(), scannedExtensions());
	// Only a project-level override can be removed here. A global rule is shown
	// as Â«GeneralÂ» and a derived extension has no stored rule at all (D-07/D-08).
	const rows = entries.map(({ ext, chips, configured, source, count }) => {
		const safeExt = escapeChip(ext);
		const pending = pendingRules.has(ext) || pendingReset;
		const buttons = chips.map(option => {
			const pressed = option.selected ? 'true' : 'false';
			return `<button type="button" class="btn btn-secondary btn-sm ext-rule-chip${option.selected ? ' selected' : ''}" data-rule-action="set" data-ext="${safeExt}" data-rule="${escapeChip(option.value)}" aria-pressed="${pressed}"${pending ? ' disabled aria-disabled="true"' : ''}>${escapeChip(option.label)}</button>`;
		}).join('');
		const remove = configured
			? `<button type="button" class="btn btn-secondary btn-sm ext-rule-remove" data-rule-action="remove" data-ext="${safeExt}"${pending ? ' disabled aria-disabled="true"' : ''}>${escapeChip(t('projects.rule_remove'))}</button>`
			: '';
		const origin = source === 'global' ? `<span class="ext-rule-origin">${escapeChip(t('projects.rule_global'))}</span>` : '';
		const status = pendingRules.has(ext) ? `<span class="ext-rule-pending" role="status">${escapeChip(t('common.saving'))}</span>` : '';
		const countBadge = (count !== null && count !== undefined)
			? `<span class="ext-rule-count" title="${escapeChip(String(count))} ${escapeChip(t('projects.extension_files_count'))}">${escapeChip(String(count))}</span>`
			: '';
		const extLabel = ext === '' ? `<span class="ext-rule-ext ext-rule-ext-empty">${escapeChip(t('projects.extension_no_ext'))}</span>` : `<span class="ext-rule-ext">${safeExt}</span>`;
		return `<div class="ext-rule-row${pending ? ' pending' : ''}" data-ext="${safeExt}">${extLabel}${countBadge}${origin}<span class="ext-rule-chips">${buttons}${remove}</span>${status}</div>`;
	}).join('');

	const hasProjectRules = (extensionRules() || []).some((r: any) => r.source !== 'global');
	const reset = hasProjectRules
		? `<button type="button" class="btn btn-secondary btn-sm ext-rule-reset" data-rule-action="reset"${pendingReset ? ' disabled aria-disabled="true"' : ''}>${pendingReset ? escapeChip(t('projects.rules_resetting')) : escapeChip(t('projects.rules_reset'))}</button>`
		: '';

	// No success copy here: a durable selection is shown only after loadExtensionRules
	// reads the 2xx ack back (INV-12). Errors are reported in Spanish (INV-13).
	const error = rulesError ? `<p class="ext-rule-error" role="alert">${escapeChip(rulesError)}</p>` : '';

	const bulk = entries.length > 0
		? `<div class="ext-rule-bulk u-flex u-items-center u-gap-2 mt-2">
			<label class="text-secondary text-xs" for="ext-rule-bulk-value">${escapeChip(t('projects.extension_apply_all_label'))}</label>
			<select id="ext-rule-bulk-value" class="rounded border bg-bg text-sm u-p-2" aria-label="${escapeChip(t('projects.extension_apply_all_label'))}">
				${EXTENSION_RULES.map(v => `<option value="${escapeChip(v)}">${escapeChip(extensionRuleLabel(v))}</option>`).join('')}
			</select>
			<button type="button" class="btn btn-secondary btn-sm" data-rule-action="apply-all">${escapeChip(t('projects.extension_apply_all'))}</button>
		</div>`
		: '';

	const templates = `<div class="ext-rule-templates u-flex u-items-center u-gap-2 mt-2">
		<span class="text-secondary text-xs">${escapeChip(t('projects.extension_templates_label'))}</span>
		<button type="button" class="btn btn-secondary btn-sm" data-rule-action="apply-template" data-template="adobe">${escapeChip(t('projects.extension_template_adobe'))}</button>
	</div>`;

	target.innerHTML = `<div class="pd-sidebar-section ext-rules"><h4>${escapeChip(t('projects.extension_rules_title'))}</h4><p class="ext-rule-hint">${escapeChip(t('projects.extension_rules_hint'))}</p>${error}${bulk}${templates}${reset}<div class="ext-rule-list">${rows || `<p class="ext-rule-empty">${escapeChip(t('projects.no_extension_rules'))}</p>`}</div></div>`;

	target.querySelectorAll('[data-rule-action]').forEach(node => {
		node.addEventListener('click', () => {
			const button = node as HTMLElement;
			void applyRuleAction(button.dataset.ext || '', button.dataset.rule || '', button.dataset.ruleAction || '', button.dataset.template || '');
		});
	});
	void renderCollaboratorRestrictions(projectId, target);
}

export const EXTENSION_TEMPLATES: Record<string, Record<string, string>> = {
	adobe: {
		'.pek': 'exclude',
		'.cfa': 'exclude',
		'.ims': 'exclude',
		'.mcdb': 'exclude',
		'.sav': 'exclude',
		'.autosave': 'exclude',
	},
};

export function getExtensionTemplate(name: string): Record<string, string> {
	return { ...(EXTENSION_TEMPLATES[name] || {}) };
}

async function applyRuleAction(ext: string, rule: string, action: string, templateName = '') {
	if (rulesProjectId === null) return;
	if (action === 'set' && !EXTENSION_RULES.includes(rule)) return;
	const valid = ['set', 'remove', 'reset', 'apply-all', 'apply-template'];
	if (!valid.includes(action)) return;

	if (action === 'reset') {
		pendingReset = true;
	} else if (action === 'apply-all' || action === 'apply-template') {
		pendingReset = true; // bloquea UI mientras se aplica en lote
	} else {
		pendingRules.add(ext);
	}
	rulesError = '';
	repaintRules();
	try {
		// Every writer reloads the durable rules after the 2xx ack; repaint only
		// afterwards so the UI never claims a write it cannot prove (INV-12).
		if (action === 'remove') {
			await deleteExtensionRule(rulesProjectId, ext);
		} else if (action === 'reset') {
			await resetExtensionRules(rulesProjectId);
		} else if (action === 'apply-all') {
			const select = rulesContainer?.querySelector('#ext-rule-bulk-value') as HTMLSelectElement | null;
			const chosen = (select?.value || 'exclude') as string;
			const value = EXTENSION_RULES.includes(chosen) ? chosen : 'exclude';
			const targets = buildExtensionRuleChips(persistent(), extensionRules(), scannedExtensions()).map((e: any) => e.ext).filter((e: string) => e !== '');
			for (const targetExt of targets) {
				await setExtensionRule(rulesProjectId, targetExt, ruleForWrite(value));
			}
			await loadExtensionRules(rulesProjectId);
		} else if (action === 'apply-template') {
			const tpl = getExtensionTemplate(templateName);
			for (const [tplExt, tplRule] of Object.entries(tpl)) {
				const value = EXTENSION_RULES.includes(tplRule) ? tplRule : 'exclude';
				await setExtensionRule(rulesProjectId, tplExt, ruleForWrite(value));
			}
			await loadExtensionRules(rulesProjectId);
		} else {
			await setExtensionRule(rulesProjectId, ext, ruleForWrite(rule));
		}
	} catch (error) {
		console.error('Failed to save extension rule:', error);
		// The failed writer never touched the rules signal: repaint restores the
		// previous durable selection and reports the problem in Spanish (INV-13).
		rulesError = action === 'reset'
			? t('projects.rules_reset_error')
			: t('projects.rule_save_error');
	} finally {
		pendingRules.delete(ext);
		pendingReset = false;
		repaintRules();
	}
}

// --- Restricciones de sincronización por colaborador (24.19-08) ---
let collabRules = [];
let collabSelectedUserId = 0;
let collabRulesError = '';

function collabRulesKindLabel(kind) {
  if (kind === 'deny_ext') return t('projects.collaborator_rule_deny_ext');
  if (kind === 'max_size_bytes') return t('projects.collaborator_rule_max_size');
  if (kind === 'deny_folder') return t('projects.collaborator_rule_deny_folder');
  return kind;
}

function formatCollabRuleValue(rule) {
  if (rule.kind === 'max_size_bytes') {
    const n = Number(rule.value || 0);
    if (Number.isFinite(n) && n > 0) return String(Math.round(n / (1024 * 1024))) + ' ' + t('projects.collaborator_rule_max_size_hint');
  }
  return String(rule.value || '');
}

async function loadCollaboratorRules(projectId) {
  try {
    const data = await api.get(`/projects/exclusions?project_id=${projectId}&view=collaborator_rules`);
    collabRules = Array.isArray(data) ? data : [];
  } catch (error) {
    console.error('Failed to load collaborator rules:', error);
    collabRules = [];
  }
}

async function renderCollaboratorRestrictions(projectId, container) {
  const target = container || rulesContainer;
  if (!target) return;
  let host = target.querySelector('[data-collab-rules]');
  if (!host) {
    host = document.createElement('div');
    host.setAttribute('data-collab-rules', '1');
    target.appendChild(host);
  }
  const memberList = (typeof getMembers === 'function' ? (getMembers()() || []) : [])
    .filter(m => m && !m.remote && Number(m.user_id) > 0);
  if (!collabSelectedUserId && memberList.length > 0) {
    collabSelectedUserId = Number(memberList[0].user_id);
  }
  if (collabSelectedUserId && !memberList.some(m => Number(m.user_id) === collabSelectedUserId)) {
    collabSelectedUserId = memberList.length > 0 ? Number(memberList[0].user_id) : 0;
  }
  const selectedRules = collabRules.filter(r => Number(r.user_id) === Number(collabSelectedUserId));
  const options = memberList.map(m => {
    const id = Number(m.user_id);
    const name = (m.display_name || m.username || ('#' + id));
    const sel = id===collabSelectedUserId ? ' selected' : '';
    return '<option value="' + id + '"' + sel + '>' + escapeChip(name) + '</option>';
  }).join('');
  const rulesHtml = selectedRules.length ? selectedRules.map(r =>
    '<div class="ext-rule-row" data-collab-rule-id="' + escapeChip(r.id) + '">' +
      '<span class="ext-rule-ext">' + escapeChip(collabRulesKindLabel(r.kind)) + '</span>' +
      '<span class="ext-rule-count">' + escapeChip(formatCollabRuleValue(r)) + '</span>' +
      '<span class="ext-rule-chips"><button type="button" class="btn btn-secondary btn-sm" data-collab-rule-delete="' + escapeChip(r.id) + '">' + escapeChip(t('projects.rule_remove')) + '</button></span>' +
    '</div>'
  ).join('') : '<p class="ext-rule-empty">' + escapeChip(memberList.length ? t('projects.collaborator_rules_none') : t('projects.collaborator_rules_empty')) + '</p>';
  const err = collabRulesError ? '<p class="ext-rule-error" role="alert">' + escapeChip(collabRulesError) + '</p>' : '';
  host.innerHTML = '<div class="pd-sidebar-section ext-rules mt-4" style="margin-top:16px">' +
    '<h4>' + escapeChip(t('projects.collaborator_rules_title')) + '</h4>' +
    '<p class="ext-rule-hint">' + escapeChip(t('projects.collaborator_rules_hint')) + '</p>' +
    err +
    '<div class="u-flex u-items-center u-gap-2 mt-2" style="gap:8px;display:flex;align-items:center;flex-wrap:wrap">' +
      '<label class="text-secondary text-xs">' + escapeChip(t('projects.collaborator_rules_select')) + '</label>' +
      '<select id="collab-rules-user" class="rounded border bg-bg text-sm u-p-2" ' + (memberList.length?'':'disabled') + '>' + (options || '<option value="0">' + escapeChip(t('projects.collaborator_rules_empty')) + '</option>') + '</select>' +
    '</div>' +
    '<div class="u-flex u-items-center u-gap-2 mt-2" style="gap:8px;display:flex;align-items:center;flex-wrap:wrap;margin-top:8px">' +
      '<label class="text-secondary text-xs">' + escapeChip(t('projects.collaborator_rules_kind')) + '</label>' +
      '<select id="collab-rules-kind" class="rounded border bg-bg text-sm u-p-2">' +
        '<option value="deny_ext">' + escapeChip(t('projects.collaborator_rule_deny_ext')) + '</option>' +
        '<option value="max_size_bytes">' + escapeChip(t('projects.collaborator_rule_max_size')) + '</option>' +
        '<option value="deny_folder">' + escapeChip(t('projects.collaborator_rule_deny_folder')) + '</option>' +
      '</select>' +
      '<input id="collab-rules-value" class="rounded border bg-bg text-sm u-p-2" placeholder="' + escapeChip(t('projects.collaborator_rule_value_ext_placeholder')) + '" style="min-width:140px" />' +
      '<button type="button" class="btn btn-secondary btn-sm" id="collab-rules-add" ' + (collabSelectedUserId? '':'disabled') + '>' + escapeChip(t('projects.collaborator_rules_add')) + '</button>' +
    '</div>' +
    '<div class="ext-rule-list" style="margin-top:8px">' + rulesHtml + '</div>' +
  '</div>';

  const sel = host.querySelector('#collab-rules-user');
  if (sel) sel.addEventListener('change', () => { collabSelectedUserId = Number(sel.value || 0); void renderCollaboratorRestrictions(projectId, target); });
  const kindSel = host.querySelector('#collab-rules-kind');
  const valInp = host.querySelector('#collab-rules-value');
  if (kindSel && valInp) kindSel.addEventListener('change', () => {
    const k = kindSel.value;
    valInp.placeholder = k === 'deny_ext' ? t('projects.collaborator_rule_value_ext_placeholder') : (k === 'max_size_bytes' ? t('projects.collaborator_rule_value_size_placeholder') : t('projects.collaborator_rule_value_folder_placeholder'));
  });
  const addBtn = host.querySelector('#collab-rules-add');
  if (addBtn) addBtn.addEventListener('click', async () => {
    collabRulesError = '';
    const kind = kindSel ? kindSel.value : 'deny_ext';
    let value = valInp ? String(valInp.value || '').trim() : '';
    if (kind === 'max_size_bytes') {
      const mb = Number(value);
      if (!Number.isFinite(mb) || mb <= 0) { collabRulesError = t('projects.collaborator_rule_saved_error'); await renderCollaboratorRestrictions(projectId, target); return; }
      value = String(Math.round(mb * 1024 * 1024));
    }
    try {
      await api.post('/projects/exclusions', { project_id: projectId, collaborator_user_id: collabSelectedUserId, collab_kind: kind, collab_value: value });
      if (valInp) valInp.value = '';
      await loadCollaboratorRules(projectId);
    } catch (e) {
      console.error('Failed to save collaborator rule:', e);
      collabRulesError = t('projects.collaborator_rule_saved_error');
    }
    await renderCollaboratorRestrictions(projectId, target);
  });
  host.querySelectorAll('[data-collab-rule-delete]').forEach(btn => {
    btn.addEventListener('click', async () => {
      collabRulesError = '';
      const ruleId = Number(btn.getAttribute('data-collab-rule-delete') || 0);
      try {
        await api.delete(`/projects/exclusions?project_id=${projectId}&collaborator_rule_id=${ruleId}`);
        await loadCollaboratorRules(projectId);
      } catch (e) {
        console.error('Failed to delete collaborator rule:', e);
        collabRulesError = t('projects.collaborator_rule_delete_error');
      }
      await renderCollaboratorRestrictions(projectId, target);
    });
  });
}
export async function initProjectDetailRules(projectId: number, container: HTMLElement | null) {
	rulesProjectId = projectId;
	rulesContainer = container;
	pendingRules.clear();
	pendingReset = false;
	rulesError = '';
	collabRulesError = '';
	await loadPersistent(projectId);
	await loadExtensionRules(projectId);
	await loadExtensionScan(projectId);
	await loadCollaboratorRules(projectId);
	renderExtensionRuleChips(projectId, container);
	await renderCollaboratorRestrictions(projectId, container);
}

// Window bridge used by app.js exactly like changes.js uses initSentenciador:
// app.js invokes the bridge instead of importing another module copy.
if (typeof window !== 'undefined') {
	(window as any).initProjectDetailRules = initProjectDetailRules;
}

// Actions
export async function addMember(projectId: number, data: any) {
	try {
		await projectsApi.members.add(projectId, data);
		await loadMembers(projectId);
	} catch (error) {
		console.error('Failed to add member:', error);
		throw error;
	}
}

export async function updateMember(projectId: number, userId: number, data: any) {
	try {
		await projectsApi.members.update(projectId, userId, data);
		await loadMembers(projectId);
	} catch (error) {
		console.error('Failed to update member:', error);
		throw error;
	}
}

export async function removeMember(projectId: number, userId: number) {
	try {
		await projectsApi.members.remove(projectId, userId);
		await loadMembers(projectId);
	} catch (error) {
		console.error('Failed to remove member:', error);
		throw error;
	}
}

export async function createInvite(projectId: number, data: any) {
	try {
		await projectsApi.invites.create(projectId, data);
		await loadInvites(projectId);
	} catch (error) {
		console.error('Failed to create invite:', error);
		throw error;
	}
}

export async function deleteInvite(projectId: number, inviteId: number) {
	try {
		await projectsApi.invites.delete(projectId, inviteId);
		await loadInvites(projectId);
	} catch (error) {
		console.error('Failed to delete invite:', error);
		throw error;
	}
}

export async function addPersistent(projectId: number, data: any) {
	try {
		await api.post('/projects/persistent', { project_id: projectId, resource_path: data.resource_path, kind: data.kind });
		await loadPersistent(projectId);
	} catch (error) {
		console.error('Failed to add persistent resource:', error);
		throw error;
	}
}

export async function setExtensionRule(projectId: number, ext: string, rule: string) {
	try {
		// `include` is the DB canonical value for the UI's Â«ProyectoÂ».
		if (rule !== 'include' && !EXTENSION_RULES.includes(rule)) throw new Error('invalid rule');
		await api.post('/projects/exclusions', { project_id: projectId, ext, rule });
		await loadExtensionRules(projectId);
	} catch (error) {
		console.error('Failed to save extension rule:', error);
		throw error;
	}
}

export async function deleteExtensionRule(projectId: number, ext: string) {
	try {
		await api.delete(`/projects/exclusions?project_id=${projectId}&ext=${encodeURIComponent(ext)}`);
		await loadExtensionRules(projectId);
	} catch (error) {
		console.error('Failed to delete extension rule:', error);
		throw error;
	}
}

// Â«RestablecerÂ» drops only this project's overrides through the existing
// exclusions DELETE endpoint (?reset=1), so the application-wide rules remain
// in force. No new route, table or settings surface (INV-18).
export async function resetExtensionRules(projectId: number) {
	try {
		await api.delete(`/projects/exclusions?project_id=${projectId}&reset=1`);
		await loadExtensionRules(projectId);
	} catch (error) {
		console.error('Failed to reset extension rules:', error);
		throw error;
	}
}

export async function updateProjectSettings(projectId: number, data: any) {
	try {
		await projectsApi.update(projectId, data);
		await loadProjectDetail(projectId);
	} catch (error) {
		console.error('Failed to update project:', error);
		throw error;
	}
}

export async function lockProject(projectId: number) {
	return projectsApi.lock(projectId);
}

export async function forceSyncProject(projectId: number) {
	return projectsApi.forceSync(projectId);
}

export async function transferOwnership(projectId: number, newOwnerUserId: string) {
	return projectsApi.transferOwnership(projectId, newOwnerUserId);
}

// Cleanup
export function destroy() {
	projectDetail.set(null);
	isLoading.set(false);
	members.set([]);
	invites.set([]);
	persistent.set([]);
	extensionRules.set([]);
	pendingRules.clear();
	pendingReset = false;
	rulesError = '';
	rulesContainer = null;
}