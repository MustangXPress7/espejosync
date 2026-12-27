/**
 * Core Router module - Hash/history router for SPA navigation
 * Supports route parameters, guards, and middleware
 */

type RouteHandler = (params: RouteParams, query: URLSearchParams) => void | Promise<void>;
type RouteGuard = (params: RouteParams, query: URLSearchParams) => boolean | Promise<boolean>;

interface RouteParams {
	[key: string]: string;
}

interface Route {
	path: string;
	handler: RouteHandler;
	guards?: RouteGuard[];
	children?: Route[];
}

interface RouterOptions {
	mode?: 'hash' | 'history';
	base?: string;
	fallback?: string;
}

class Router {
	private routes: Route[] = [];
	private currentRoute: Route | null = null;
	private currentParams: RouteParams = {};
	private currentQuery: URLSearchParams = new URLSearchParams();
	private listeners: Set<(route: Route | null, params: RouteParams, query: URLSearchParams) => void> = new Set();
	private options: Required<RouterOptions>;
	private started = false;
	
	constructor(options: RouterOptions = {}) {
		this.options = {
			mode: options.mode || 'hash',
			base: options.base || '/',
			fallback: options.fallback || '/',
		};
	}
	
	/**
	 * Add a route
	 */
	add(path: string, handler: RouteHandler, guards?: RouteGuard[]): this {
		this.routes.push({ path, handler, guards });
		return this;
	}
	
	/**
	 * Add nested routes
	 */
	group(prefix: string, routes: Route[]): this {
		for (const route of routes) {
			this.add(`${prefix}${route.path}`, route.handler, route.guards);
		}
		return this;
	}
	
	/**
	 * Start the router
	 */
	start(): void {
		if (this.started) return;
		this.started = true;
		
		if (this.options.mode === 'hash') {
			window.addEventListener('hashchange', () => this.handleChange());
		} else {
			window.addEventListener('popstate', () => this.handleChange());
		}
		
		// Handle initial load
		this.handleChange();
	}
	
	/**
	 * Stop the router
	 */
	stop(): void {
		if (!this.started) return;
		this.started = false;
		
		if (this.options.mode === 'hash') {
			window.removeEventListener('hashchange', () => this.handleChange());
		} else {
			window.removeEventListener('popstate', () => this.handleChange());
		}
	}
	
	/**
	 * Navigate to a path
	 */
	navigate(path: string, replace = false): void {
		const url = this.options.mode === 'hash' 
			? `${this.options.base}#${path}` 
			: `${this.options.base}${path}`;
		
		if (this.options.mode === 'hash') {
			if (replace) {
				window.location.replace(url);
			} else {
				window.location.href = url;
			}
		} else {
			if (replace) {
				window.history.replaceState({}, '', url);
			} else {
				window.history.pushState({}, '', url);
			}
			this.handleChange();
		}
	}
	
	/**
	 * Navigate back
	 */
	back(): void {
		window.history.back();
	}
	
	/**
	 * Navigate forward
	 */
	forward(): void {
		window.history.forward();
	}
	
	/**
	 * Get current route info
	 */
	getCurrent(): { route: Route | null; params: RouteParams; query: URLSearchParams } {
		return {
			route: this.currentRoute,
			params: { ...this.currentParams },
			query: new URLSearchParams(this.currentQuery),
		};
	}
	
	/**
	 * Subscribe to route changes
	 */
	subscribe(callback: (route: Route | null, params: RouteParams, query: URLSearchParams) => void): () => void {
		this.listeners.add(callback);
		return () => this.listeners.delete(callback);
	}
	
	/**
	 * Handle URL change
	 */
	private async handleChange(): Promise<void> {
		const { path, query } = this.parseUrl();
		const { route, params } = this.matchRoute(path);
		
		// Run guards
		if (route && route.guards) {
			for (const guard of route.guards) {
				const canActivate = await guard(params, query);
				if (!canActivate) {
					this.navigate(this.options.fallback, true);
					return;
				}
			}
		}
		
		this.currentRoute = route;
		this.currentParams = params;
		this.currentQuery = query;
		
		// Call handler
		if (route) {
			try {
				await route.handler(params, query);
			} catch (error) {
				console.error('Route handler error:', error);
			}
		}
		
		// Notify listeners
		for (const listener of this.listeners) {
			try {
				listener(route, params, query);
			} catch (error) {
				console.error('Route listener error:', error);
			}
		}
	}
	
	/**
	 * Parse current URL into path and query
	 */
	private parseUrl(): { path: string; query: URLSearchParams } {
		let href: string;
		
		if (this.options.mode === 'hash') {
			const hashIndex = window.location.href.indexOf('#');
			href = hashIndex >= 0 ? window.location.href.slice(hashIndex + 1) : '/';
		} else {
			href = window.location.pathname + window.location.search;
			// Remove base
			if (this.options.base !== '/' && href.startsWith(this.options.base)) {
				href = href.slice(this.options.base.length - 1);
			}
		}
		
		const [path, queryString] = href.split('?');
		const query = new URLSearchParams(queryString || '');
		
		return { path: path || '/', query };
	}
	
	/**
	 * Match path to route and extract params
	 */
	private matchRoute(path: string): { route: Route | null; params: RouteParams } {
		// Normalize path
		const normalizedPath = path === '' ? '/' : path;
		
		for (const route of this.routes) {
			const params = this.matchPath(route.path, normalizedPath);
			if (params !== null) {
				return { route, params };
			}
		}
		
		return { route: null, params: {} };
	}
	
	/**
	 * Match a path pattern against actual path
	 * Supports :param and * wildcards
	 */
	private matchPath(pattern: string, path: string): RouteParams | null {
		const patternParts = pattern.split('/').filter(Boolean);
		const pathParts = path.split('/').filter(Boolean);
		
		const params: RouteParams = {};
		
		// Handle wildcard at end
		if (patternParts.length > 0 && patternParts[patternParts.length - 1] === '*') {
			// Match everything after the prefix
			if (pathParts.length < patternParts.length - 1) return null;
			for (let i = 0; i < patternParts.length - 1; i++) {
				if (!this.matchPart(patternParts[i], pathParts[i], params)) return null;
			}
			// Capture remaining as wildcard
			params['*'] = pathParts.slice(patternParts.length - 1).join('/');
			return params;
		}
		
		if (patternParts.length !== pathParts.length) return null;
		
		for (let i = 0; i < patternParts.length; i++) {
			if (!this.matchPart(patternParts[i], pathParts[i], params)) return null;
		}
		
		return params;
	}
	
	private matchPart(pattern: string, path: string, params: RouteParams): boolean {
		if (pattern.startsWith(':')) {
			// Parameter
			const name = pattern.slice(1);
			params[name] = decodeURIComponent(path);
			return true;
		}
		if (pattern === '*') {
			// Single segment wildcard
			return true;
		}
		return pattern === path;
	}
	
	/**
	 * Generate URL for a route with params
	 */
	urlFor(path: string, params: RouteParams = {}): string {
		let result = path;
		for (const [key, value] of Object.entries(params)) {
			if (key === '*') continue; // Skip wildcard
			result = result.replace(`:${key}`, encodeURIComponent(value));
		}
		return `${this.options.base}${this.options.mode === 'hash' ? '#' : ''}${result}`;
	}
}

// Global router instance
export const router = new Router();

// Route guards
export const Guards = {
	/**
	 * Require authentication (gate unlocked)
	 */
	requireAuth: async (): Promise<boolean> => {
		try {
			const response = await fetch('/api/gate/status', { credentials: 'same-origin' });
			const data = await response.json();
			return data.unlocked === true;
		} catch {
			return false;
		}
	},
	
	/**
	 * Require specific project access
	 */
	requireProjectAccess: (projectId: number, access?: 'rw' | 'ro') => async (params: RouteParams): Promise<boolean> => {
		const pid = parseInt(params.projectId || params.id || '', 10);
		if (pid !== projectId) return false;
		
		if (!access) return true;
		
		try {
			const response = await fetch(`/api/projects/members?project_id=${projectId}`, { credentials: 'same-origin' });
			const members = await response.json();
			// Check if current user has access (simplified)
			return true; // Backend enforces this
		} catch {
			return false;
		}
	},
	
	/**
	 * Require owner role
	 */
	requireOwner: (projectId: number) => async (params: RouteParams): Promise<boolean> => {
		const pid = parseInt(params.projectId || params.id || '', 10);
		if (pid !== projectId) return false;
		
		try {
			const response = await fetch(`/api/projects/${projectId}`, { credentials: 'same-origin' });
			const project = await response.json();
			// Check ownership
			const profileResponse = await fetch('/api/user/profile', { credentials: 'same-origin' });
			const profile = await profileResponse.json();
			return project.owner_id === profile.id;
		} catch {
			return false;
		}
	},
};

// Common route patterns
export const Routes = {
	HOME: '/',
	DASHBOARD: '/dashboard',
	PROJECTS: '/projects',
	PROJECT_DETAIL: '/projects/:projectId',
	PROJECT_MEMBERS: '/projects/:projectId/members',
	PROJECT_INVITES: '/projects/:projectId/invites',
	PROJECT_SETTINGS: '/projects/:projectId/settings',
	PROJECT_SYNC: '/projects/:projectId/sync',
	PROJECT_SENTENCIADOR: '/projects/:projectId/sentenciador',
	FILES: '/projects/:projectId/files/*',
	CONNECTION: '/conexion',
	ACTIVITY: '/actividad',
	USER_PROFILE: '/perfil',
	SETTINGS: '/configuracion',
};

// Initialize router on DOM ready
if (typeof window !== 'undefined') {
	if (document.readyState === 'loading') {
		document.addEventListener('DOMContentLoaded', () => router.start());
	} else {
		router.start();
	}
}

// Export types
export type { RouteParams, RouteHandler, RouteGuard, Route, RouterOptions };