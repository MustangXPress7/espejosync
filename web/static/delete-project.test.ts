import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { t, translateError, getLocale } from './lib/i18n.js';

const root = process.cwd();
// 24.14-03: deleteProject body moved to projects-dashboard.js; the slice
// now reads the owning module (identical assertions below).
const destSource = readFileSync(resolve(root, 'web/static/features/projects/projects-dashboard.js'), 'utf8');
// 24.11-03: revokeFromServer body moved to server-share.js; the slice now
// reads the owning module (identical assertions below).
const shareSource = readFileSync(resolve(root, 'web/static/features/server/server-share.js'), 'utf8');

function extractFunction(source: string, name: string): string {
	const startMarker = `function ${name}(`;
	const start = source.indexOf(startMarker);
	if (start === -1) throw new Error(`Missing function ${name}`);
	const asyncStart = source.lastIndexOf('async ', start);
	const actualStart = asyncStart === start - 6 ? asyncStart : start;
	const rest = source.slice(start);
	const close = rest.indexOf('\n}');
	if (close === -1) throw new Error(`Missing function-level close for ${name}`);
	return source.slice(actualStart, start + close + 2);
}

interface Call {
	path: string;
	options?: { method?: string; body?: string };
}

function makeDeleteProject(remoteRows: unknown[], revokeFn?: (...args: unknown[]) => Promise<unknown>) {
	const calls: Call[] = [];
	const toasts: string[] = [];
	const revokeCalls: Array<{ projectId: number; opts?: Record<string, unknown> }> = [];
	let closed = false;
	let revokeOrder = -1;
	let localDeleteOrder = -1;
	let eventOrder = 0;

	const deleteProject = new Function(
		'apiRaw',
		'currentProject',
		'ConfirmationModal',
		'showToast',
		'closeTab',
		'activeTabId',
		'revokeFromServer',
		't', 'translateError', 'getLocale',
		`${extractFunction(destSource, 'deleteProject')}; return deleteProject;`,
	)(
		async (path: string, options?: { method?: string }) => {
			calls.push({ path, options });
			eventOrder++;
			if (path === '/api/projects?id=7' && options?.method === 'DELETE') localDeleteOrder = eventOrder;
			if (path === '/api/remote-projects') return { ok: true, json: async () => remoteRows };
			return { ok: true, json: async () => ({}) };
		},
		{ id: 7, name: 'Doc' },
		{ show: async () => true },
		(message: string) => { toasts.push(message); },
		() => { closed = true; },
		'tab-7',
		revokeFn || (async (projectId: number, opts?: Record<string, unknown>) => {
			eventOrder++;
			revokeOrder = eventOrder;
			revokeCalls.push({ projectId, opts });
			return true;
		}),
		t, translateError, getLocale,
	) as () => Promise<void>;
	return { deleteProject, calls, toasts, revokeCalls, isClosed: () => closed, revokeOrder: () => revokeOrder, localDeleteOrder: () => localDeleteOrder };
}

describe('deleteProject purges the hosted copy (Bug 6)', () => {
	it('revokes a hosted project on server before deleting the local project', async () => {
		const ctx = makeDeleteProject([{ project_id: 7, server_url: 'http://server:9091', revoked_at: null }]);
		await ctx.deleteProject();

		expect(ctx.revokeCalls.length).toBe(1);
		expect(ctx.revokeCalls[0].projectId).toBe(7);
		expect(ctx.revokeCalls[0].opts).toMatchObject({ skipConfirmation: true, silent: true });
		expect(ctx.revokeOrder()).toBeGreaterThanOrEqual(0);
		expect(ctx.localDeleteOrder()).toBeGreaterThan(ctx.revokeOrder());
		expect(ctx.toasts.join(' ')).toContain(t('projects.deleted_hosted'));
		expect(ctx.isClosed()).toBe(true);
	});

	it('does not call revokeFromServer for a local-only project', async () => {
		const ctx = makeDeleteProject([{ project_id: 8, server_url: 'http://server:9091' }]);
		await ctx.deleteProject();

		expect(ctx.revokeCalls.length).toBe(0);
		expect(ctx.calls.some(c => c.path === '/api/projects?id=7')).toBe(true);
		expect(ctx.toasts).toEqual([t('projects.deleted')]);
	});

	it('does not delete locally when server revocation cannot run', async () => {
		const ctx = makeDeleteProject(
			[{ project_id: 7, server_url: 'http://server:9091' }],
			async () => { throw new Error('sin custodio'); },
		);
		await ctx.deleteProject();

		expect(ctx.toasts.join(' ')).toContain(t('projects.server_delete_failed_local_kept'));
		expect(ctx.toasts.join(' ')).not.toContain(t('projects.deleted'));
		expect(ctx.calls.some(c => c.path === '/api/projects?id=7' && c.options?.method === 'DELETE')).toBe(false);
	});

	it('does not delete locally when server revocation returns false', async () => {
		const ctx = makeDeleteProject(
			[{ project_id: 7, server_url: 'http://server:9091' }],
			async () => false,
		);
		await ctx.deleteProject();

		expect(ctx.toasts.join(' ')).toContain(t('projects.server_delete_failed_local_kept'));
		expect(ctx.calls.some(c => c.path === '/api/projects?id=7' && c.options?.method === 'DELETE')).toBe(false);
	});
});

describe('revokeFromServer existing server purge wiring (Bug 6)', () => {
	it('notifies every server `revoke` + existing `delete_hosted_copy`, preserving project scope + owner URL', async () => {
		const calls: Call[] = [];
		// 24.11-03 seams: the extracted body takes its deps bag as 3rd arg,
		// and its fail-fast helper is passed through as a factory param.
		const fakeApi = async (path: string, options?: { method?: string; body?: string }) => {
			calls.push({ path, options });
			if (path === '/api/remote-projects/revoke-local') {
				return { ok: true, json: async () => ({ server_urls: ['http://server:9091/'] }) };
			}
			if (path === '/api/network/status') return { ok: true, json: async () => ({}) };
			return { ok: true, json: async () => ({}) };
		};
		const deps = {
			api: fakeApi,
			ConfirmationModal: { show: async () => { throw new Error('must not re-confirm'); } },
			showToast: () => { throw new Error('must stay silent'); },
			loadDashboard: async () => {},
			loadContacts: async () => {},
			getOpenTabs: () => [],
		};
		// 24.14-06 (etapa 1b): the body now starts with the owner-import overlay
		// (resolveDeps) plus the inline WR-03 guard loop; the harness supplies
		// an identity overlay so the test's explicit bag flows through.
		const resolveDeps = (bag: unknown) => bag;
		const revokeFromServer = new Function(
			'window',
			'updateProjectServerToggle',
			'resolveDeps',
			't', 'translateError', 'getLocale',
			`${extractFunction(shareSource, 'revokeFromServer')}; return revokeFromServer;`,
		)(
			{ location: { origin: 'http://owner:9091', protocol: 'http:', port: '9091' } },
			() => {},
			resolveDeps,
			t, translateError, getLocale,
		) as (projectId: number, opts?: Record<string, unknown>, deps?: unknown) => Promise<void>;

		await revokeFromServer(7, { skipConfirmation: true, silent: true }, deps);

		const revokeLocal = calls.find(c => c.path === '/api/remote-projects/revoke-local');
		expect(revokeLocal?.options?.method).toBe('POST');
		expect(JSON.parse(revokeLocal?.options?.body || '{}')).toEqual({ project_id: 7 });

		const serverRevoke = calls.find(c => c.path === 'http://server:9091/api/remote-projects/revoke');
		expect(serverRevoke?.options?.method).toBe('POST');
		expect(JSON.parse(serverRevoke?.options?.body || '{}')).toEqual({ project_id: 7, owner_url: 'http://owner:9091' });

		const hosted = calls.find(c => c.path.includes('action=delete_hosted_copy'));
		expect(hosted?.path).toContain('id=7');
		expect(hosted?.options?.method).toBe('DELETE');
	});
});
