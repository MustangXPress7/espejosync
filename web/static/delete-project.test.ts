import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const appSource = readFileSync(resolve(root, 'web/static/app.js'), 'utf8');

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
	options?: { method?: string };
}

function makeDeleteProject(remoteRows: unknown[]) {
	const calls: Call[] = [];
	const toasts: string[] = [];
	let closed = false;
	const deleteProject = new Function(
		'api',
		'currentProject',
		'ConfirmationModal',
		'showToast',
		'closeTab',
		'activeTabId',
		`${extractFunction(appSource, 'deleteProject')}; return deleteProject;`,
	)(
		async (path: string, options?: { method?: string }) => {
			calls.push({ path, options });
			if (path === '/api/remote-projects') return { ok: true, json: async () => remoteRows };
			return { ok: true, json: async () => ({}) };
		},
		{ id: 7, name: 'Doc' },
		{ show: async () => true },
		(message: string) => { toasts.push(message); },
		() => { closed = true; },
		'tab-7',
	) as () => Promise<void>;
	return { deleteProject, calls, toasts, isClosed: () => closed };
}

describe('deleteProject purges the hosted copy (Bug 6)', () => {
	it('enqueues delete_hosted_copy before deleting a hosted project', async () => {
		const ctx = makeDeleteProject([{ project_id: 7, server_url: 'http://server:9091', revoked_at: null }]);
		await ctx.deleteProject();

		const hosted = ctx.calls.findIndex(c => c.path.includes('action=delete_hosted_copy'));
		const local = ctx.calls.findIndex(c => c.path === '/api/projects?id=7');
		expect(hosted).toBeGreaterThanOrEqual(0);
		expect(local).toBeGreaterThan(hosted);
		expect(ctx.toasts.join(' ')).toContain('borrado en servidor solicitado');
		expect(ctx.isClosed()).toBe(true);
	});

	it('does not enqueue a hosted delete for a local-only project', async () => {
		const ctx = makeDeleteProject([{ project_id: 8, server_url: 'http://server:9091' }]);
		await ctx.deleteProject();

		expect(ctx.calls.some(c => c.path.includes('delete_hosted_copy'))).toBe(false);
		expect(ctx.calls.some(c => c.path === '/api/projects?id=7')).toBe(true);
		expect(ctx.toasts).toEqual(['Proyecto eliminado']);
	});

	it('does not delete locally when the hosted command cannot be parked', async () => {
		const ctx = makeDeleteProject([{ project_id: 7, server_url: 'http://server:9091' }]);
		// Same real function body, but the hosted command is refused.
		const failing = new Function(
			'api', 'currentProject', 'ConfirmationModal', 'showToast', 'closeTab', 'activeTabId',
			`${extractFunction(appSource, 'deleteProject')}; return deleteProject;`,
		)(
			async (path: string) => {
				if (path === '/api/remote-projects') return { ok: true, json: async () => [{ project_id: 7, server_url: 'http://server:9091' }] };
				if (path.includes('delete_hosted_copy')) return { ok: false, json: async () => ({ error: 'sin custodio' }) };
				return { ok: true, json: async () => ({}) };
			},
			{ id: 7, name: 'Doc' },
			{ show: async () => true },
			(m: string) => ctx.toasts.push(m),
			() => {},
			'tab-7',
		) as () => Promise<void>;
		await failing();
		expect(ctx.toasts.join(' ')).toContain('sin custodio');
		expect(ctx.toasts.join(' ')).not.toContain('Proyecto eliminado');
	});
});
