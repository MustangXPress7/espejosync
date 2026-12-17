// 24.14-06 (D-24.14-06, etapa 1a): membership resolution (act_138/139)
// lives here with its own registration. _revokeTarget state already resides
// in projects-dashboard.js (24.14-03), verified; nothing stays loose in app.js.
import { delegateActions } from '../../core/actions.js';
import { apiRaw } from '../../core/api.js';
import { showToast } from '../../ui/toast.js';
import { loadMembersSidebar, dispatchOpenChanges } from '../projects/projects-dashboard.js';
import { activeTabId } from '../ui/app-tabs.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';

export function initMembersTrash(){
  delegateActions(new Map([
    ['act_138', async (ev) => { await resolveMembershipFromButton(ev, 'include'); }],
    ['act_139', async (ev) => { await resolveMembershipFromButton(ev, 'exclude'); }],
  ]));
}

export async function resolveMembershipFromButton(ev, decision) {
    const _this = ev && ev.target;
    const btn = _this && _this.closest ? _this.closest('[data-action="act_138"],[data-action="act_139"]') : null;
    if (!btn) return;
    const did = btn.dataset.did || '';
    const changeId = Number.parseInt(btn.dataset.changeId || '', 10);
    const projectId = Number.parseInt(btn.dataset.projectId || '', 10);
    if (!did || !Number.isInteger(changeId) || changeId <= 0 || !Number.isInteger(projectId) || projectId <= 0) return;

    let resp;
    try {
        resp = await apiRaw('/api/projects/members', {
            method: 'POST',
            body: JSON.stringify({ project_id: projectId, did, change_id: changeId, action: 'resolve_membership', decision }),
        });
    } catch (e) { showToast(t('sync.resolve_membership_error'), 'error'); return; }
    if (!resp.ok) {
        const err = await resp.json().catch(() => ({}));
        showToast(err.error ? translateError(err.error) : t('sync.resolve_membership_failed'), 'error');
        return;
    }
    showToast(decision === 'include'
        ? t('sync.member_included')
        : t('sync.member_excluded'), 'success');
    // Sidebar + changes reload only after a real 2xx ack (INV-12).
    const container = btn.closest ? btn.closest('[id^="pd-members-"]') : null;
    const tabId = container && container.id ? container.id.slice('pd-members-'.length) : activeTabId;
    try { await loadMembersSidebar(tabId); } catch (e) { /* render reload best effort */ }
    try { dispatchOpenChanges(projectId); } catch (e) { /* matrix reload best effort */ }
}

