/**
 * Projects Feature - Detail module
 * Project detail view and settings
 */

import { api, apiRaw, projectsApi } from '../../core/api.js';
import { events, EventType } from '../../core/events.js';
import { openModal } from '../../ui/modal.js';
import { signal, computed } from '../../core/store.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
import { openExtensionRulesScanModal } from './extension-rules-settings.js';

// State
const projectDetail = signal<any | null>(null);
const isLoading = signal(false);
const members = signal<any[]>([]);
const invites = signal<any[]>([]);
const persistent = signal<any[]>([]);

// Initialize
export async function initProjectDetail(projectId: number) {
	await loadProjectDetail(projectId);
	await loadMembers(projectId);
	await loadInvites(projectId);
	await loadPersistent(projectId);
	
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

// Restricciones de sincronización por colaborador (24.19-08): se renderizan
// en el sidebar del proyecto junto a los archivos persistentes. No usa
// rulesContainer propio: el llamante pasa el contenedor destino.
let collabRules = [];
let collabSelectedUserId = 0;
let collabRulesError = '';

function escapeChip(value: unknown): string {
	return String(value).replace(/[&<>"']/g, ch => ({
		'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
	}[ch] as string));
}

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

async function loadPersistentResources(projectId) {
  try {
    const data = await projectsApi.persistent(projectId);
    return Array.isArray(data) ? data : [];
  } catch (error) {
    console.error('Failed to load persistent resources:', error);
    return [];
  }
}

async function renderCollaboratorRestrictions(projectId, container) {
  const target = container;
  if (!target) return;
  let host = target.querySelector('[data-collab-rules]');
  if (!host) {
    host = document.createElement('div');
    host.setAttribute('data-collab-rules', '1');
    target.appendChild(host);
  }
  const protectedResources = await loadPersistentResources(projectId);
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
  const protectedHtml = protectedResources.length ? protectedResources.map(r => {
    const kindLabel = r.kind === 'project_file' ? t('projects.project_file_kind') : t('server.rule_persistent');
    const attrPath = escapeChip(String(r.resource_path || '')).replace(/'/g, '&#39;');
    return '<div class="ext-rule-row" data-protected-path="' + escapeChip(r.resource_path) + '">' +
      '<span class="ext-rule-ext"><code>' + escapeChip(r.resource_path) + '</code></span>' +
      '<span class="ext-rule-count">' + escapeChip(kindLabel) + '</span>' +
      '<span class="ext-rule-chips"><button type="button" class="btn btn-secondary btn-sm" data-action="projects-unmark-persistent" data-attr-path="' + attrPath + '">' + escapeChip(t('common.remove')) + '</button></span>' +
    '</div>';
  }).join('') : '<p class="ext-rule-empty">' + escapeChip(t('settings.extension_rule_none_project_files')) + '</p>';

  host.innerHTML = '<div class="project-rules-window project-rules-window--split">' +
    '<p class="ext-rule-hint">' + escapeChip(t('projects.rules_per_file_hint')) + '</p>' +
    '<div class="project-rules-actions" style="display:flex;gap:8px;flex-wrap:wrap;margin-top:10px;">' +
      '<button type="button" class="btn btn-secondary btn-sm" data-action="open-collab-rules-modal">' + escapeChip(t('projects.collaborator_rules_title')) + '</button>' +
    '</div>' +
  '</div>';

  const openCollaboratorRulesModal = async () => {
      const content = document.createElement('div');
      const render = async () => {
        await loadCollaboratorRules(projectId);
        const memberList2 = (typeof getMembers === 'function' ? (getMembers()() || []) : []).filter(m => m && !m.remote && Number(m.user_id) > 0);
        if (!collabSelectedUserId && memberList2.length > 0) collabSelectedUserId = Number(memberList2[0].user_id);
        if (collabSelectedUserId && !memberList2.some(m => Number(m.user_id) === collabSelectedUserId)) collabSelectedUserId = memberList2.length > 0 ? Number(memberList2[0].user_id) : 0;
        const selectedRules = collabRules.filter(r => Number(r.user_id) === Number(collabSelectedUserId));
        const options2 = memberList2.map(m => {
          const id = Number(m.user_id);
          const name = (m.display_name || m.username || ('#' + id));
          const sel = id===collabSelectedUserId ? ' selected' : '';
          return '<option value="' + id + '"' + sel + '>' + escapeChip(name) + '</option>';
        }).join('');
        const rulesHtml2 = selectedRules.length ? selectedRules.map(r =>
          '<div class="ext-rule-row" data-collab-rule-id="' + escapeChip(r.id) + '">' +
            '<span class="ext-rule-ext">' + escapeChip(collabRulesKindLabel(r.kind)) + '</span>' +
            '<span class="ext-rule-count">' + escapeChip(formatCollabRuleValue(r)) + '</span>' +
            '<span class="ext-rule-chips"><button type="button" class="btn btn-secondary btn-sm" data-collab-rule-delete="' + escapeChip(r.id) + '">' + escapeChip(t('projects.rule_remove')) + '</button></span>' +
          '</div>'
        ).join('') : '<p class="ext-rule-empty">' + escapeChip(memberList2.length ? t('projects.collaborator_rules_none') : t('projects.collaborator_rules_empty')) + '</p>';
        const err = collabRulesError ? '<p class="ext-rule-error" role="alert">' + escapeChip(collabRulesError) + '</p>' : '';
        content.innerHTML = '<p class="ext-rule-hint">' + escapeChip(t('projects.collaborator_rules_hint')) + '</p>' + err +
          '<div class="u-flex u-items-center u-gap-2 mt-2" style="gap:8px;display:flex;align-items:center;flex-wrap:wrap">' +
            '<label class="text-secondary text-xs">' + escapeChip(t('projects.collaborator_rules_select')) + '</label>' +
            '<select id="collab-rules-user" class="rounded border bg-bg text-sm u-p-2" ' + (memberList2.length?'':'disabled') + '>' + (options2 || '<option value="0">' + escapeChip(t('projects.collaborator_rules_empty')) + '</option>') + '</select>' +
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
          '<div class="ext-rule-list" style="margin-top:8px">' + rulesHtml2 + '</div>';

        const sel = content.querySelector('#collab-rules-user');
        if (sel) sel.addEventListener('change', () => { collabSelectedUserId = Number(sel.value || 0); void render(); });
        const kindSel = content.querySelector('#collab-rules-kind');
        const valInp = content.querySelector('#collab-rules-value');
        if (kindSel && valInp) kindSel.addEventListener('change', () => {
          const k = kindSel.value;
          valInp.placeholder = k === 'deny_ext' ? t('projects.collaborator_rule_value_ext_placeholder') : (k === 'max_size_bytes' ? t('projects.collaborator_rule_value_size_placeholder') : t('projects.collaborator_rule_value_folder_placeholder'));
        });
        const addBtn = content.querySelector('#collab-rules-add');
        if (addBtn) addBtn.addEventListener('click', async () => {
          collabRulesError = '';
          const kind = kindSel ? kindSel.value : 'deny_ext';
          let value = valInp ? String(valInp.value || '').trim() : '';
          if (kind === 'max_size_bytes') {
            const mb = Number(value);
            if (!Number.isFinite(mb) || mb <= 0) { collabRulesError = t('projects.collaborator_rule_saved_error'); await render(); return; }
            value = String(Math.round(mb * 1024 * 1024));
          }
          try {
            await api.post('/projects/exclusions', { project_id: projectId, collaborator_user_id: collabSelectedUserId, collab_kind: kind, collab_value: value });
            if (valInp) valInp.value = '';
            await loadCollaboratorRules(projectId);
          } catch (e) { console.error('Failed to save collaborator rule:', e); collabRulesError = t('projects.collaborator_rule_saved_error'); }
          await render();
        });
        content.querySelectorAll('[data-collab-rule-delete]').forEach(btn => {
          btn.addEventListener('click', async () => {
            collabRulesError = '';
            const ruleId = Number(btn.getAttribute('data-collab-rule-delete') || 0);
            try { await api.delete(`/projects/exclusions?project_id=${projectId}&collaborator_rule_id=${ruleId}`); await loadCollaboratorRules(projectId); }
            catch (e) { console.error('Failed to delete collaborator rule:', e); collabRulesError = t('projects.collaborator_rule_delete_error'); }
            await render();
          });
        });
      };
      void render();
      openModal({ title: t('projects.collaborator_rules_title'), content, size: 'md' });
  };

  const openCollabBtn = host.querySelector('[data-action="open-collab-rules-modal"]');
  if (openCollabBtn) {
    openCollabBtn.addEventListener('click', () => { void openCollaboratorRulesModal(); });
  }
  host.__openCollaboratorRulesModal = openCollaboratorRulesModal;
  const globalBtn = host.querySelector('[data-action="ext-rules-global"]');
  if (globalBtn) {
    globalBtn.addEventListener('click', async () => {
      await openExtensionRulesScanModal({ api: apiRaw });
    });
  }
}
export async function initProjectDetailRules(projectId: number, container: HTMLElement | null) {
	collabRulesError = '';
	await loadPersistent(projectId);
	await loadCollaboratorRules(projectId);
	await renderCollaboratorRestrictions(projectId, container);
}

// Window bridge used by app.js exactly like changes.js uses initSentenciador:
// app.js invokes the bridge instead of importing another module copy.
export async function openCollaboratorRulesModalForProject(projectId) {
  // ensure rules loaded for this project
  collabRulesError = '';
  await loadCollaboratorRules(projectId);
  const memberList2 = (typeof getMembers === 'function' ? (getMembers()() || []) : []).filter(m => m && !m.remote && Number(m.user_id) > 0);
  if (!collabSelectedUserId && memberList2.length > 0) collabSelectedUserId = Number(memberList2[0].user_id);
  if (collabSelectedUserId && !memberList2.some(m => Number(m.user_id) === collabSelectedUserId)) collabSelectedUserId = memberList2.length > 0 ? Number(memberList2[0].user_id) : 0;
  const content = document.createElement('div');
  const render = async () => {
    await loadCollaboratorRules(projectId);
    const ml = (typeof getMembers === 'function' ? (getMembers()() || []) : []).filter(m => m && !m.remote && Number(m.user_id) > 0);
    if (!collabSelectedUserId && ml.length > 0) collabSelectedUserId = Number(ml[0].user_id);
    if (collabSelectedUserId && !ml.some(m => Number(m.user_id) === collabSelectedUserId)) collabSelectedUserId = ml.length > 0 ? Number(ml[0].user_id) : 0;
    const selectedRules = collabRules.filter(r => Number(r.user_id) === Number(collabSelectedUserId));
    const options2 = ml.map(m => { const id = Number(m.user_id); const name = (m.display_name || m.username || ('#' + id)); const sel = id===collabSelectedUserId ? ' selected' : ''; return '<option value="' + id + '"' + sel + '>' + escapeChip(name) + '</option>'; }).join('');
    const rulesHtml2 = selectedRules.length ? selectedRules.map(r => '<div class="ext-rule-row" data-collab-rule-id="' + escapeChip(r.id) + '">' + '<span class="ext-rule-ext">' + escapeChip(collabRulesKindLabel(r.kind)) + '</span>' + '<span class="ext-rule-count">' + escapeChip(formatCollabRuleValue(r)) + '</span>' + '<span class="ext-rule-chips"><button type="button" class="btn btn-secondary btn-sm" data-collab-rule-delete="' + escapeChip(r.id) + '">' + escapeChip(t('projects.rule_remove')) + '</button></span>' + '</div>').join('') : '<p class="ext-rule-empty">' + escapeChip(ml.length ? t('projects.collaborator_rules_none') : t('projects.collaborator_rules_empty')) + '</p>';
    const err = collabRulesError ? '<p class="ext-rule-error" role="alert">' + escapeChip(collabRulesError) + '</p>' : '';
    content.innerHTML = '<p class="ext-rule-hint">' + escapeChip(t('projects.collaborator_rules_hint')) + '</p>' + err +
      '<div class="u-flex u-items-center u-gap-2 mt-2" style="gap:8px;display:flex;align-items:center;flex-wrap:wrap">' +
        '<label class="text-secondary text-xs">' + escapeChip(t('projects.collaborator_rules_select')) + '</label>' +
        '<select id="collab-rules-user" class="rounded border bg-bg text-sm u-p-2" ' + (ml.length?'':'disabled') + '>' + (options2 || '<option value="0">' + escapeChip(t('projects.collaborator_rules_empty')) + '</option>') + '</select>' +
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
      '<div class="ext-rule-list" style="margin-top:8px">' + rulesHtml2 + '</div>';
    const sel = content.querySelector('#collab-rules-user');
    if (sel) sel.addEventListener('change', () => { collabSelectedUserId = Number(sel.value || 0); void render(); });
    const kindSel = content.querySelector('#collab-rules-kind');
    const valInp = content.querySelector('#collab-rules-value');
    if (kindSel && valInp) kindSel.addEventListener('change', () => { const k = kindSel.value; valInp.placeholder = k === 'deny_ext' ? t('projects.collaborator_rule_value_ext_placeholder') : (k === 'max_size_bytes' ? t('projects.collaborator_rule_value_size_placeholder') : t('projects.collaborator_rule_value_folder_placeholder')); });
    const addBtn = content.querySelector('#collab-rules-add');
    if (addBtn) addBtn.addEventListener('click', async () => { collabRulesError = ''; const kind = kindSel ? kindSel.value : 'deny_ext'; let value = valInp ? String(valInp.value || '').trim() : ''; if (kind === 'max_size_bytes') { const mb = Number(value); if (!Number.isFinite(mb) || mb <= 0) { collabRulesError = t('projects.collaborator_rule_saved_error'); await render(); return; } value = String(Math.round(mb * 1024 * 1024)); } try { await api.post('/projects/exclusions', { project_id: projectId, collaborator_user_id: collabSelectedUserId, collab_kind: kind, collab_value: value }); if (valInp) valInp.value = ''; await loadCollaboratorRules(projectId); } catch (e) { console.error('Failed to save collaborator rule:', e); collabRulesError = t('projects.collaborator_rule_saved_error'); } await render(); });
    content.querySelectorAll('[data-collab-rule-delete]').forEach(btn => { btn.addEventListener('click', async () => { collabRulesError = ''; const ruleId = Number(btn.getAttribute('data-collab-rule-delete') || 0); try { await api.delete(`/projects/exclusions?project_id=${projectId}&collaborator_rule_id=${ruleId}`); await loadCollaboratorRules(projectId); } catch (e) { console.error('Failed to delete collaborator rule:', e); collabRulesError = t('projects.collaborator_rule_delete_error'); } await render(); }); });
  };
  await render();
  openModal({ title: t('projects.collaborator_rules_title'), content, size: 'md' });
}

if (typeof window !== 'undefined') {
	(window as any).initProjectDetailRules = initProjectDetailRules;
	(window as any).openCollaboratorRulesModalForProject = openCollaboratorRulesModalForProject;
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
}