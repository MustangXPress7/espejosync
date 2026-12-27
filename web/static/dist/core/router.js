// web/static/core/router.ts
var Router = class {
  routes = [];
  currentRoute = null;
  currentParams = {};
  currentQuery = new URLSearchParams();
  listeners = /* @__PURE__ */ new Set();
  options;
  started = false;
  constructor(options = {}) {
    this.options = {
      mode: options.mode || "hash",
      base: options.base || "/",
      fallback: options.fallback || "/"
    };
  }
  /**
   * Add a route
   */
  add(path, handler, guards) {
    this.routes.push({ path, handler, guards });
    return this;
  }
  /**
   * Add nested routes
   */
  group(prefix, routes) {
    for (const route of routes) {
      this.add(`${prefix}${route.path}`, route.handler, route.guards);
    }
    return this;
  }
  /**
   * Start the router
   */
  start() {
    if (this.started) return;
    this.started = true;
    if (this.options.mode === "hash") {
      window.addEventListener("hashchange", () => this.handleChange());
    } else {
      window.addEventListener("popstate", () => this.handleChange());
    }
    this.handleChange();
  }
  /**
   * Stop the router
   */
  stop() {
    if (!this.started) return;
    this.started = false;
    if (this.options.mode === "hash") {
      window.removeEventListener("hashchange", () => this.handleChange());
    } else {
      window.removeEventListener("popstate", () => this.handleChange());
    }
  }
  /**
   * Navigate to a path
   */
  navigate(path, replace = false) {
    const url = this.options.mode === "hash" ? `${this.options.base}#${path}` : `${this.options.base}${path}`;
    if (this.options.mode === "hash") {
      if (replace) {
        window.location.replace(url);
      } else {
        window.location.href = url;
      }
    } else {
      if (replace) {
        window.history.replaceState({}, "", url);
      } else {
        window.history.pushState({}, "", url);
      }
      this.handleChange();
    }
  }
  /**
   * Navigate back
   */
  back() {
    window.history.back();
  }
  /**
   * Navigate forward
   */
  forward() {
    window.history.forward();
  }
  /**
   * Get current route info
   */
  getCurrent() {
    return {
      route: this.currentRoute,
      params: { ...this.currentParams },
      query: new URLSearchParams(this.currentQuery)
    };
  }
  /**
   * Subscribe to route changes
   */
  subscribe(callback) {
    this.listeners.add(callback);
    return () => this.listeners.delete(callback);
  }
  /**
   * Handle URL change
   */
  async handleChange() {
    const { path, query } = this.parseUrl();
    const { route, params } = this.matchRoute(path);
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
    if (route) {
      try {
        await route.handler(params, query);
      } catch (error) {
        console.error("Route handler error:", error);
      }
    }
    for (const listener of this.listeners) {
      try {
        listener(route, params, query);
      } catch (error) {
        console.error("Route listener error:", error);
      }
    }
  }
  /**
   * Parse current URL into path and query
   */
  parseUrl() {
    let href;
    if (this.options.mode === "hash") {
      const hashIndex = window.location.href.indexOf("#");
      href = hashIndex >= 0 ? window.location.href.slice(hashIndex + 1) : "/";
    } else {
      href = window.location.pathname + window.location.search;
      if (this.options.base !== "/" && href.startsWith(this.options.base)) {
        href = href.slice(this.options.base.length - 1);
      }
    }
    const [path, queryString] = href.split("?");
    const query = new URLSearchParams(queryString || "");
    return { path: path || "/", query };
  }
  /**
   * Match path to route and extract params
   */
  matchRoute(path) {
    const normalizedPath = path === "" ? "/" : path;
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
  matchPath(pattern, path) {
    const patternParts = pattern.split("/").filter(Boolean);
    const pathParts = path.split("/").filter(Boolean);
    const params = {};
    if (patternParts.length > 0 && patternParts[patternParts.length - 1] === "*") {
      if (pathParts.length < patternParts.length - 1) return null;
      for (let i = 0; i < patternParts.length - 1; i++) {
        if (!this.matchPart(patternParts[i], pathParts[i], params)) return null;
      }
      params["*"] = pathParts.slice(patternParts.length - 1).join("/");
      return params;
    }
    if (patternParts.length !== pathParts.length) return null;
    for (let i = 0; i < patternParts.length; i++) {
      if (!this.matchPart(patternParts[i], pathParts[i], params)) return null;
    }
    return params;
  }
  matchPart(pattern, path, params) {
    if (pattern.startsWith(":")) {
      const name = pattern.slice(1);
      params[name] = decodeURIComponent(path);
      return true;
    }
    if (pattern === "*") {
      return true;
    }
    return pattern === path;
  }
  /**
   * Generate URL for a route with params
   */
  urlFor(path, params = {}) {
    let result = path;
    for (const [key, value] of Object.entries(params)) {
      if (key === "*") continue;
      result = result.replace(`:${key}`, encodeURIComponent(value));
    }
    return `${this.options.base}${this.options.mode === "hash" ? "#" : ""}${result}`;
  }
};
var router = new Router();
var Guards = {
  /**
   * Require authentication (gate unlocked)
   */
  requireAuth: async () => {
    try {
      const response = await fetch("/api/gate/status", { credentials: "same-origin" });
      const data = await response.json();
      return data.unlocked === true;
    } catch {
      return false;
    }
  },
  /**
   * Require specific project access
   */
  requireProjectAccess: (projectId, access) => async (params) => {
    const pid = parseInt(params.projectId || params.id || "", 10);
    if (pid !== projectId) return false;
    if (!access) return true;
    try {
      const response = await fetch(`/api/projects/members?project_id=${projectId}`, { credentials: "same-origin" });
      const members = await response.json();
      return true;
    } catch {
      return false;
    }
  },
  /**
   * Require owner role
   */
  requireOwner: (projectId) => async (params) => {
    const pid = parseInt(params.projectId || params.id || "", 10);
    if (pid !== projectId) return false;
    try {
      const response = await fetch(`/api/projects/${projectId}`, { credentials: "same-origin" });
      const project = await response.json();
      const profileResponse = await fetch("/api/user/profile", { credentials: "same-origin" });
      const profile = await profileResponse.json();
      return project.owner_id === profile.id;
    } catch {
      return false;
    }
  }
};
var Routes = {
  HOME: "/",
  DASHBOARD: "/dashboard",
  PROJECTS: "/projects",
  PROJECT_DETAIL: "/projects/:projectId",
  PROJECT_MEMBERS: "/projects/:projectId/members",
  PROJECT_INVITES: "/projects/:projectId/invites",
  PROJECT_SETTINGS: "/projects/:projectId/settings",
  PROJECT_SYNC: "/projects/:projectId/sync",
  PROJECT_SENTENCIADOR: "/projects/:projectId/sentenciador",
  FILES: "/projects/:projectId/files/*",
  CONNECTION: "/conexion",
  ACTIVITY: "/actividad",
  USER_PROFILE: "/perfil",
  SETTINGS: "/configuracion"
};
if (typeof window !== "undefined") {
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => router.start());
  } else {
    router.start();
  }
}
export {
  Guards,
  Routes,
  router
};
//# sourceMappingURL=router.js.map
