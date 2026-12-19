/**
 * Core API module - fetch wrapper with auth, retry, and error handling
 */

import { t, translateError, getLang } from '../lib/i18n.js';

const API_BASE = '/api';

interface FetchOptions extends RequestInit {
	timeout?: number;
	retry?: number | boolean;
	skipAuth?: boolean;
}

interface ApiError extends Error {
	status?: number;
	response?: Response;
	data?: any;
}

function isApiError(error: any): error is ApiError {
	return error && typeof error.status === 'number';
}

async function fetchWithTimeout(url: string, options: RequestInit, timeout: number): Promise<Response> {
	const controller = new AbortController();
	const hasTimeout = Number.isFinite(timeout) && timeout > 0;
	const id = hasTimeout ? setTimeout(() => controller.abort(), timeout) : null;
	// Chain a caller-supplied AbortSignal onto our internal controller so
	// superseded flights still cancel (transplanted from the former app.js
	// local api, 24.14-01).
	if (options.signal) {
		if (options.signal.aborted) controller.abort();
		else options.signal.addEventListener('abort', () => controller.abort(), { once: true });
	}

	try {
		const response = await fetch(url, {
			...options,
			signal: controller.signal,
		});
		return response;
	} finally {
		if (id !== null) clearTimeout(id);
	}
}

// Raw-Response facade (24.14-01): verbatim transplant of the former local
// `api()` in app.js — no URL prefix, no JSON parsing, no throwing on HTTP
// errors except 401 (redirect to /gate + throw). `timeout <= 0` disables
// the timer (hours-long transfers); default 30 s. Callers keep doing
// resp.ok / resp.json() exactly as before.
export async function apiRaw(url: string, options: FetchOptions = {}): Promise<Response> {
	const { signal: externalSignal, timeout, ...rest } = options;
	const timeoutMs = typeof timeout === 'number' ? timeout : 30000;
	const controller = new AbortController();
	let timer: ReturnType<typeof setTimeout> | null = null;
	if (timeoutMs > 0) {
		timer = setTimeout(() => controller.abort(), timeoutMs);
	}
	if (externalSignal) {
		if (externalSignal.aborted) controller.abort();
		else externalSignal.addEventListener('abort', () => controller.abort(), { once: true });
	}
	try {
		// qt5 (INV-12/13): a POST must never silently degrade to a GET via a
		// 301 (ServeMux canonicalization). Non-GET/HEAD defaults to manual
		// redirect handling, placed before ...rest so an explicit caller
		// redirect option still wins; GET/HEAD keep follow so legitimate
		// redirects and the 401 -> /gate flow below survive untouched.
		const method = (options.method || 'GET').toUpperCase();
		const redirectDefault: RequestRedirect | undefined = (method === 'GET' || method === 'HEAD') ? undefined : 'manual';
		const response = await fetch(url, {
			credentials: 'same-origin',
			...(redirectDefault ? { redirect: redirectDefault } : {}),
			...rest,
			signal: controller.signal,
			headers: { 'Content-Type': 'application/json', ...(options.headers as Record<string, string> | undefined) },
		});
		if (response.type === 'opaqueredirect') {
			throw new Error(t('api.redirect_rejected'));
		}
		if (response.status === 401) {
			window.location.href = '/gate';
			throw new Error(t('api.session_expired'));
		}
		return response;
	} finally {
		if (timer !== null) clearTimeout(timer);
	}
}

async function handleResponse(response: Response): Promise<any> {
	const contentType = response.headers.get('content-type');
	const isJson = contentType && contentType.includes('application/json');

	let data = isJson ? await response.json() : await response.text();

	if (!response.ok) {
		// F-UAT-13 follow-up: Go http.Error writes '{"error":"…"}' with a
		// text/plain content-type, so the JSON branch above never parses it
		// and every backend message degraded to a bare status code.
		// Best-effort parse: a text body that IS JSON still surfaces .error.
		if (!isJson && typeof data === 'string') {
			const trimmed = data.trim();
			if (trimmed.startsWith('{')) {
				try {
					const parsed = JSON.parse(trimmed);
					if (parsed && typeof parsed === 'object') data = parsed;
				} catch { /* stays text — the status fallback below applies */ }
			}
		}
		const rawMsg = (data as any)?.error || (typeof data === 'string' && data.trim() ? data.trim() : '') || `HTTP ${response.status}`;
		const error = new Error(translateError(rawMsg, getLang())) as ApiError;
		error.status = response.status;
		error.response = response;
		error.data = data;
		throw error;
	}

	return data;
}

export async function apiFetch(path: string, options: FetchOptions = {}): Promise<any> {
	const {
		timeout = 30000,
		retry = false,
		skipAuth = false,
		headers = {},
		...fetchOptions
	} = options;

	const url = `${API_BASE}${path}`;
	
	const defaultHeaders: HeadersInit = {
		'Content-Type': 'application/json',
		...headers,
	};

	// Add auth cookie automatically (credentials: 'same-origin')
	const fetchOpts: RequestInit = {
		...fetchOptions,
		headers: defaultHeaders,
		credentials: 'same-origin',
	};

	let lastError: Error | null = null;
	const maxRetries = retry === true ? 3 : (typeof retry === 'number' ? retry : 0);
	
	for (let attempt = 0; attempt <= maxRetries; attempt++) {
		try {
			const response = await fetchWithTimeout(url, fetchOpts, timeout);
			return await handleResponse(response);
		} catch (error) {
			lastError = error as Error;
			
			// Don't retry on client errors (4xx) except 429
			if (isApiError(error) && error.status && error.status >= 400 && error.status < 500 && error.status !== 429) {
				throw error;
			}
			
			// Don't retry on abort
			if (error instanceof DOMException && error.name === 'AbortError') {
				throw error;
			}
			
			// Wait before retry (exponential backoff)
			if (attempt < maxRetries) {
				const delay = Math.min(1000 * Math.pow(2, attempt), 10000);
				await new Promise(resolve => setTimeout(resolve, delay));
			}
		}
	}
	
	throw lastError;
}

// Convenience methods
export const api = {
	get: (path: string, options?: FetchOptions) => apiFetch(path, { ...options, method: 'GET' }),
	post: (path: string, body: any, options?: FetchOptions) => apiFetch(path, { ...options, method: 'POST', body: JSON.stringify(body) }),
	put: (path: string, body: any, options?: FetchOptions) => apiFetch(path, { ...options, method: 'PUT', body: JSON.stringify(body) }),
	patch: (path: string, body: any, options?: FetchOptions) => apiFetch(path, { ...options, method: 'PATCH', body: JSON.stringify(body) }),
	delete: (path: string, options?: FetchOptions) => apiFetch(path, { ...options, method: 'DELETE' }),
	
	// Form data upload
	postForm: (path: string, formData: FormData, options?: FetchOptions) => apiFetch(path, {
		...options,
		method: 'POST',
		body: formData,
		headers: {}, // Let browser set Content-Type with boundary
	}),
};

// Specific API endpoints
export const identityApi = {
	get: () => api.get('/identity'),
	getPublicKey: (userId: string) => api.get(`/identity/public-key?user_id=${encodeURIComponent(userId)}`),
};

export const contactsApi = {
	list: () => api.get('/contacts/'),
	create: (remoteUserId: number, displayName: string, tailcatAddr?: string, did?: string, serverUrl?: string, tailcatPort?: string | number) =>
		api.post('/contacts/', {
			remote_user_id: remoteUserId,
			display_name: displayName,
			tailcat_addr: tailcatAddr,
			...(did ? { did } : {}),
			...(serverUrl ? { server_url: serverUrl } : {}),
			...(tailcatPort ? { tailcat_port: tailcatPort } : {}),
		}),
	update: (contactId: number, displayName: string) => 
		api.put(`/contacts/${contactId}/name`, { display_name: displayName }),
	delete: (contactId: number) => api.delete(`/contacts/?id=${contactId}`),
	getSharedProjects: (contactId: number) => api.get(`/contacts/${contactId}/shared-projects`),
};

export const projectsApi = {
	list: () => api.get('/projects'),
	create: (data: any) => api.post('/projects', data),
	get: (id: number) => api.get(`/projects/${id}`),
	update: (id: number, data: any) => api.put(`/projects/${id}`, data),
	delete: (id: number) => api.delete(`/projects/${id}`),
	
	members: {
		// El servidor registra `/api/projects/members` y lee el proyecto del
		// query string (`project_id`). No se registran rutas con path param
		// (`/api/projects/{id}/members`); usar siempre query string.
		list: (projectId: number) => api.get(`/projects/members?project_id=${projectId}`),
	},
	
	invites: {
		list: (projectId: number) => api.get(`/projects/${projectId}/invites`),
		create: (projectId: number, data: any) => api.post(`/projects/${projectId}/invites`, data),
		delete: (projectId: number, inviteId: number) => api.delete(`/projects/${projectId}/invites/${inviteId}`),
	},
	
	pending: (projectId: number) => api.get(`/projects/${projectId}/pending`),
	persistent: (projectId: number) => api.get(`/projects/persistent?project_id=${projectId}`),
	
	transferOwnership: (projectId: number, newOwnerUserId: string) => 
		api.post('/projects/transfer-ownership', { project_id: projectId, new_owner_user_id: newOwnerUserId }),
	
	location: (projectId: number) => api.get(`/projects/location?project_id=${projectId}`),
	openFolder: (projectId: number) => api.post('/projects/open-folder', { project_id: projectId }),
	
	lock: (projectId: number) => api.post('/projects/lock', { project_id: projectId }),
	forceSync: (projectId: number) => api.post('/projects/force-sync', { project_id: projectId }),
	
	quota: (projectId: number) => api.get(`/projects/quota?project_id=${projectId}`),
	
	snapshots: {
		create: (projectId: number, name: string) => api.post('/projects/snapshot', { project_id: projectId, name }),
		list: (projectId: number) => api.get(`/projects/snapshots?project_id=${projectId}`),
		restore: (projectId: number, name: string) => api.post('/projects/snapshot/restore', { project_id: projectId, name }),
		delete: (projectId: number, name: string) => api.post('/projects/snapshot/delete', { project_id: projectId, name }),
	},
};

export const syncApi = {
	push: (projectId: number, data: any) => api.post('/sync/push', { project_id: projectId, ...data }),
	pull: (projectId: number, data: any) => api.post('/sync/pull', { project_id: projectId, ...data }),
	file: (projectId: number, path: string) => api.get(`/sync/file?project_id=${projectId}&path=${encodeURIComponent(path)}`),
	manifest: (projectId: number) => api.get(`/sync/manifest?project_id=${projectId}`),
	decide: (projectId: number, data: any) => api.post('/sync/decide', { project_id: projectId, ...data }),
	forcePush: (projectId: number) => api.post('/sync/force-push', { project_id: projectId }),
	pushToServer: (data: any) => api.post('/sync/push-to-server', data),
	
	decisionMatrix: (projectId: number, role: 'owner' | 'collaborator', globalProjectId?: string) =>
		api.get(`/sync/decision-matrix?project_id=${projectId}&role=${role}${globalProjectId ? `&global_project_id=${encodeURIComponent(globalProjectId)}` : ''}`),
	
	upload: {
		init: (data: any) => api.post('/sync/upload/init', data),
		chunk: (data: any) => api.post('/sync/upload/chunk', data),
		status: (sessionId: string) => api.get(`/sync/upload/status?session_id=${sessionId}`),
		complete: (sessionId: string) => api.post('/sync/upload/complete', { session_id: sessionId }),
	},
};

export const networkApi = {
	status: () => api.get('/network/status'),
	readiness: () => api.get('/network/readiness'),
	preferredMode: (mode?: string) => mode 
		? api.post('/network/preferred-mode', { mode })
		: api.get('/network/preferred-mode'),
	peers: () => api.get('/network/peers'),
	discovery: () => api.get('/network/discovery'),
	share: (data: any) => api.post('/network/share', data),
	shares: () => api.get('/network/shares'),
	acceptShare: (data: any) => api.post('/network/shares/accept', data),
	rejectShare: (data: any) => api.post('/network/shares/reject', data),
	pair: (data: any) => api.post('/network/pair', data),
	
	tls: {
		regenerate: () => api.post('/network/tls/regenerate', {}),
		custom: (cert: string, key: string) => api.post('/network/tls/custom', { cert, key }),
		ca: () => api.get('/cert/ca'),
	},
	
	firewall: {
		status: () => api.get('/network/firewall-status'),
		setup: () => api.post('/gate/setup', { action: 'firewall' }),
	},
};

export const remoteProjectsApi = {
	list: () => api.get('/remote-projects'),
	previewJoin: (data: any) => api.post('/remote-projects/preview-join', data),
	push: (data: any) => api.post('/remote-projects/push', data),
	pull: (data: any) => api.post('/remote-projects/pull', data),
	pushStatus: (remoteProjectId: number) => api.get(`/remote-projects/push/status?remote_project_id=${remoteProjectId}`),
	localChanges: (remoteProjectId: number) => api.get(`/remote-projects/${remoteProjectId}/local-changes`),
	incoming: (remoteProjectId: number) => api.get(`/remote-projects/incoming?remote_project_id=${remoteProjectId}`),
	incomingDecide: (data: any) => api.post('/remote-projects/incoming/decide', data),
	incomingDecideAll: (data: any) => api.post('/remote-projects/incoming/decide-all', data),
	incomingDiff: (remoteProjectId: number, changeId: number) => api.get(`/remote-projects/incoming/diff?remote_project_id=${remoteProjectId}&change_id=${changeId}`),
	registerBridge: (data: any) => api.post('/remote-projects/bridge-register', data),
	
	backups: {
		list: (remoteProjectId: number) => api.get(`/remote-projects/backups?remote_project_id=${remoteProjectId}`),
		restore: (remoteProjectId: number, backupId: number) => api.post('/remote-projects/backups/restore', { remote_project_id: remoteProjectId, backup_id: backupId }),
		download: (remoteProjectId: number, backupId: number) => api.get(`/remote-projects/backups/download?remote_project_id=${remoteProjectId}&backup_id=${backupId}`),
		delete: (remoteProjectId: number, backupId: number) => api.post('/remote-projects/backups/delete', { remote_project_id: remoteProjectId, backup_id: backupId }),
	},
	
	lock: (remoteProjectId: number) => api.post('/remote-projects/lock', { remote_project_id: remoteProjectId }),
	forceSync: (remoteProjectId: number) => api.post('/remote-projects/force-sync', { remote_project_id: remoteProjectId }),
};

export const joinApi = {
	join: (token: string) => api.post('/project/join', { token }, { skipAuth: true }),
	accept: (token: string, displayName?: string) => api.post('/project/join/accept', { token, display_name: displayName }, { skipAuth: true }),
};

export const activityApi = {
	list: (params?: { limit?: number; offset?: number; project_id?: number }) => {
		const query = new URLSearchParams();
		if (params?.limit) query.set('limit', params.limit.toString());
		if (params?.offset) query.set('offset', params.offset.toString());
		if (params?.project_id) query.set('project_id', params.project_id.toString());
		return api.get(`/activity?${query.toString()}`);
	},
	markSeen: (activityIds: number[]) => api.post('/activity/mark-seen', { activity_ids: activityIds }),
	markAllSeen: () => api.post('/activity/mark-all-seen', {}),
};

export const userApi = {
	profile: () => api.get('/user/profile'),
	updateProfile: (data: any) => api.post('/user/profile/update', data),
};

export const adminApi = {
	listUsers: () => api.get('/users'),
	createUser: (data: any) => api.post('/users/create', data),
	updateUser: (data: any) => api.post('/users/update', data),
	deleteUser: (userId: number) => api.post('/users/delete', { user_id: userId }),
};

export const healthApi = {
	check: () => apiFetch('/health', { skipAuth: true }),
	version: () => apiFetch('/version', { skipAuth: true }),
};

export const trashApi = {
	list: (projectId: number) => api.get(`/trash?project_id=${projectId}`),
	restore: (id: number) => api.post('/trash/restore', { id }),
	purge: (id: number) => api.post('/trash/purge', { id }),
};

export const exclusionsApi = {
	list: (projectId: number) => api.get(`/projects/exclusions?project_id=${projectId}`),
	add: (projectId: number, contentHash: string, resourcePath: string, reason: string) => 
		api.post('/projects/exclusions', { project_id: projectId, content_hash: contentHash, resource_path: resourcePath, reason }),
	delete: (projectId: number, exclusionId: number) => api.post('/projects/exclusions/delete', { project_id: projectId, exclusion_id: exclusionId }),
};

export const knownMembersApi = {
	list: (projectId: number) => api.get(`/projects/known-members?project_id=${projectId}`),
};

export const connectionsApi = {
	list: () => api.get('/projects/connections'),
};

export const gateApi = {
	status: () => apiFetch('/gate/status', { skipAuth: true }),
	setup: (data: any) => apiFetch('/gate/setup', { ...data, skipAuth: true }),
	validate: (data: any) => apiFetch('/gate/validate', { ...data, skipAuth: true }),
	lock: () => api.post('/gate/lock', {}),
};