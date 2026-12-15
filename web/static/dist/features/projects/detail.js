// web/static/core/api.ts
var API_BASE = "/api";
function isApiError(error) {
  return error && typeof error.status === "number";
}
async function fetchWithTimeout(url, options, timeout) {
  const controller = new AbortController();
  const hasTimeout = Number.isFinite(timeout) && timeout > 0;
  const id = hasTimeout ? setTimeout(() => controller.abort(), timeout) : null;
  if (options.signal) {
    if (options.signal.aborted) controller.abort();
    else options.signal.addEventListener("abort", () => controller.abort(), { once: true });
  }
  try {
    const response = await fetch(url, {
      ...options,
      signal: controller.signal
    });
    return response;
  } finally {
    if (id !== null) clearTimeout(id);
  }
}
async function apiRaw(url, options = {}) {
  const { signal: externalSignal, timeout, ...rest } = options;
  const timeoutMs = typeof timeout === "number" ? timeout : 3e4;
  const controller = new AbortController();
  let timer = null;
  if (timeoutMs > 0) {
    timer = setTimeout(() => controller.abort(), timeoutMs);
  }
  if (externalSignal) {
    if (externalSignal.aborted) controller.abort();
    else externalSignal.addEventListener("abort", () => controller.abort(), { once: true });
  }
  try {
    const method = (options.method || "GET").toUpperCase();
    const redirectDefault = method === "GET" || method === "HEAD" ? void 0 : "manual";
    const response = await fetch(url, {
      credentials: "same-origin",
      ...redirectDefault ? { redirect: redirectDefault } : {},
      ...rest,
      signal: controller.signal,
      headers: { "Content-Type": "application/json", ...options.headers }
    });
    if (response.type === "opaqueredirect") {
      throw new Error("Solicitud rechazada: redirecci\xF3n no seguida.");
    }
    if (response.status === 401) {
      window.location.href = "/gate";
      throw new Error("Sesi\xF3n expirada.");
    }
    return response;
  } finally {
    if (timer !== null) clearTimeout(timer);
  }
}
async function handleResponse(response) {
  const contentType = response.headers.get("content-type");
  const isJson = contentType && contentType.includes("application/json");
  let data = isJson ? await response.json() : await response.text();
  if (!response.ok) {
    if (!isJson && typeof data === "string") {
      const trimmed = data.trim();
      if (trimmed.startsWith("{")) {
        try {
          const parsed = JSON.parse(trimmed);
          if (parsed && typeof parsed === "object") data = parsed;
        } catch {
        }
      }
    }
    const error = new Error(data?.error || (typeof data === "string" && data.trim() ? data.trim() : "") || `HTTP ${response.status}`);
    error.status = response.status;
    error.response = response;
    error.data = data;
    throw error;
  }
  return data;
}
async function apiFetch(path, options = {}) {
  const {
    timeout = 3e4,
    retry = false,
    skipAuth = false,
    headers = {},
    ...fetchOptions
  } = options;
  const url = `${API_BASE}${path}`;
  const defaultHeaders = {
    "Content-Type": "application/json",
    ...headers
  };
  const fetchOpts = {
    ...fetchOptions,
    headers: defaultHeaders,
    credentials: "same-origin"
  };
  let lastError = null;
  const maxRetries = retry === true ? 3 : typeof retry === "number" ? retry : 0;
  for (let attempt = 0; attempt <= maxRetries; attempt++) {
    try {
      const response = await fetchWithTimeout(url, fetchOpts, timeout);
      return await handleResponse(response);
    } catch (error) {
      lastError = error;
      if (isApiError(error) && error.status && error.status >= 400 && error.status < 500 && error.status !== 429) {
        throw error;
      }
      if (error instanceof DOMException && error.name === "AbortError") {
        throw error;
      }
      if (attempt < maxRetries) {
        const delay = Math.min(1e3 * Math.pow(2, attempt), 1e4);
        await new Promise((resolve) => setTimeout(resolve, delay));
      }
    }
  }
  throw lastError;
}
var api = {
  get: (path, options) => apiFetch(path, { ...options, method: "GET" }),
  post: (path, body, options) => apiFetch(path, { ...options, method: "POST", body: JSON.stringify(body) }),
  put: (path, body, options) => apiFetch(path, { ...options, method: "PUT", body: JSON.stringify(body) }),
  patch: (path, body, options) => apiFetch(path, { ...options, method: "PATCH", body: JSON.stringify(body) }),
  delete: (path, options) => apiFetch(path, { ...options, method: "DELETE" }),
  // Form data upload
  postForm: (path, formData, options) => apiFetch(path, {
    ...options,
    method: "POST",
    body: formData,
    headers: {}
    // Let browser set Content-Type with boundary
  })
};
var identityApi = {
  get: () => api.get("/identity"),
  getPublicKey: (userId) => api.get(`/identity/public-key?user_id=${encodeURIComponent(userId)}`)
};
var contactsApi = {
  list: () => api.get("/contacts/"),
  create: (remoteUserId, displayName, tailcatAddr, did, serverUrl, tailcatPort) => api.post("/contacts/", {
    remote_user_id: remoteUserId,
    display_name: displayName,
    tailcat_addr: tailcatAddr,
    ...did ? { did } : {},
    ...serverUrl ? { server_url: serverUrl } : {},
    ...tailcatPort ? { tailcat_port: tailcatPort } : {}
  }),
  update: (contactId, displayName) => api.put(`/contacts/${contactId}/name`, { display_name: displayName }),
  delete: (contactId) => api.delete(`/contacts/?id=${contactId}`),
  getSharedProjects: (contactId) => api.get(`/contacts/${contactId}/shared-projects`)
};
var projectsApi = {
  list: () => api.get("/projects"),
  create: (data) => api.post("/projects", data),
  get: (id) => api.get(`/projects/${id}`),
  update: (id, data) => api.put(`/projects/${id}`, data),
  delete: (id) => api.delete(`/projects/${id}`),
  members: {
    // El servidor registra `/api/projects/members` y lee el proyecto del
    // query string (`project_id`). No se registran rutas con path param
    // (`/api/projects/{id}/members`); usar siempre query string.
    list: (projectId) => api.get(`/projects/members?project_id=${projectId}`)
  },
  invites: {
    list: (projectId) => api.get(`/projects/${projectId}/invites`),
    create: (projectId, data) => api.post(`/projects/${projectId}/invites`, data),
    delete: (projectId, inviteId) => api.delete(`/projects/${projectId}/invites/${inviteId}`)
  },
  pending: (projectId) => api.get(`/projects/${projectId}/pending`),
  persistent: (projectId) => api.get(`/projects/persistent?project_id=${projectId}`),
  transferOwnership: (projectId, newOwnerUserId) => api.post("/projects/transfer-ownership", { project_id: projectId, new_owner_user_id: newOwnerUserId }),
  location: (projectId) => api.get(`/projects/location?project_id=${projectId}`),
  openFolder: (projectId) => api.post("/projects/open-folder", { project_id: projectId }),
  lock: (projectId) => api.post("/projects/lock", { project_id: projectId }),
  forceSync: (projectId) => api.post("/projects/force-sync", { project_id: projectId }),
  quota: (projectId) => api.get(`/projects/quota?project_id=${projectId}`),
  snapshots: {
    create: (projectId, name) => api.post("/projects/snapshot", { project_id: projectId, name }),
    list: (projectId) => api.get(`/projects/snapshots?project_id=${projectId}`),
    restore: (projectId, name) => api.post("/projects/snapshot/restore", { project_id: projectId, name }),
    delete: (projectId, name) => api.post("/projects/snapshot/delete", { project_id: projectId, name })
  }
};
var syncApi = {
  push: (projectId, data) => api.post("/sync/push", { project_id: projectId, ...data }),
  pull: (projectId, data) => api.post("/sync/pull", { project_id: projectId, ...data }),
  file: (projectId, path) => api.get(`/sync/file?project_id=${projectId}&path=${encodeURIComponent(path)}`),
  manifest: (projectId) => api.get(`/sync/manifest?project_id=${projectId}`),
  decide: (projectId, data) => api.post("/sync/decide", { project_id: projectId, ...data }),
  forcePush: (projectId) => api.post("/sync/force-push", { project_id: projectId }),
  pushToServer: (data) => api.post("/sync/push-to-server", data),
  decisionMatrix: (projectId, role, globalProjectId) => api.get(`/sync/decision-matrix?project_id=${projectId}&role=${role}${globalProjectId ? `&global_project_id=${encodeURIComponent(globalProjectId)}` : ""}`),
  upload: {
    init: (data) => api.post("/sync/upload/init", data),
    chunk: (data) => api.post("/sync/upload/chunk", data),
    status: (sessionId) => api.get(`/sync/upload/status?session_id=${sessionId}`),
    complete: (sessionId) => api.post("/sync/upload/complete", { session_id: sessionId })
  }
};
var networkApi = {
  status: () => api.get("/network/status"),
  readiness: () => api.get("/network/readiness"),
  preferredMode: (mode) => mode ? api.post("/network/preferred-mode", { mode }) : api.get("/network/preferred-mode"),
  peers: () => api.get("/network/peers"),
  discovery: () => api.get("/network/discovery"),
  share: (data) => api.post("/network/share", data),
  shares: () => api.get("/network/shares"),
  acceptShare: (data) => api.post("/network/shares/accept", data),
  rejectShare: (data) => api.post("/network/shares/reject", data),
  pair: (data) => api.post("/network/pair", data),
  tls: {
    regenerate: () => api.post("/network/tls/regenerate", {}),
    custom: (cert, key) => api.post("/network/tls/custom", { cert, key }),
    ca: () => api.get("/cert/ca")
  },
  firewall: {
    status: () => api.get("/network/firewall-status"),
    setup: () => api.post("/gate/setup", { action: "firewall" })
  }
};
var remoteProjectsApi = {
  list: () => api.get("/remote-projects"),
  previewJoin: (data) => api.post("/remote-projects/preview-join", data),
  push: (data) => api.post("/remote-projects/push", data),
  pull: (data) => api.post("/remote-projects/pull", data),
  pushStatus: (remoteProjectId) => api.get(`/remote-projects/push/status?remote_project_id=${remoteProjectId}`),
  incoming: (remoteProjectId) => api.get(`/remote-projects/incoming?remote_project_id=${remoteProjectId}`),
  incomingDecide: (data) => api.post("/remote-projects/incoming/decide", data),
  incomingDecideAll: (data) => api.post("/remote-projects/incoming/decide-all", data),
  incomingDiff: (remoteProjectId, changeId) => api.get(`/remote-projects/incoming/diff?remote_project_id=${remoteProjectId}&change_id=${changeId}`),
  registerBridge: (data) => api.post("/remote-projects/bridge-register", data),
  backups: {
    list: (remoteProjectId) => api.get(`/remote-projects/backups?remote_project_id=${remoteProjectId}`),
    restore: (remoteProjectId, backupId) => api.post("/remote-projects/backups/restore", { remote_project_id: remoteProjectId, backup_id: backupId }),
    download: (remoteProjectId, backupId) => api.get(`/remote-projects/backups/download?remote_project_id=${remoteProjectId}&backup_id=${backupId}`),
    delete: (remoteProjectId, backupId) => api.post("/remote-projects/backups/delete", { remote_project_id: remoteProjectId, backup_id: backupId })
  },
  lock: (remoteProjectId) => api.post("/remote-projects/lock", { remote_project_id: remoteProjectId }),
  forceSync: (remoteProjectId) => api.post("/remote-projects/force-sync", { remote_project_id: remoteProjectId })
};
var joinApi = {
  join: (token) => api.post("/project/join", { token }, { skipAuth: true }),
  accept: (token, displayName) => api.post("/project/join/accept", { token, display_name: displayName }, { skipAuth: true })
};
var activityApi = {
  list: (params) => {
    const query = new URLSearchParams();
    if (params?.limit) query.set("limit", params.limit.toString());
    if (params?.offset) query.set("offset", params.offset.toString());
    if (params?.project_id) query.set("project_id", params.project_id.toString());
    return api.get(`/activity?${query.toString()}`);
  },
  markSeen: (activityIds) => api.post("/activity/mark-seen", { activity_ids: activityIds }),
  markAllSeen: () => api.post("/activity/mark-all-seen", {})
};
var userApi = {
  profile: () => api.get("/user/profile"),
  updateProfile: (data) => api.post("/user/profile/update", data)
};
var adminApi = {
  listUsers: () => api.get("/users"),
  createUser: (data) => api.post("/users/create", data),
  updateUser: (data) => api.post("/users/update", data),
  deleteUser: (userId) => api.post("/users/delete", { user_id: userId })
};
var healthApi = {
  check: () => apiFetch("/health", { skipAuth: true }),
  version: () => apiFetch("/version", { skipAuth: true })
};
var trashApi = {
  list: (projectId) => api.get(`/trash?project_id=${projectId}`),
  restore: (id) => api.post("/trash/restore", { id }),
  purge: (id) => api.post("/trash/purge", { id })
};
var exclusionsApi = {
  list: (projectId) => api.get(`/projects/exclusions?project_id=${projectId}`),
  add: (projectId, contentHash, resourcePath, reason) => api.post("/projects/exclusions", { project_id: projectId, content_hash: contentHash, resource_path: resourcePath, reason }),
  delete: (projectId, exclusionId) => api.post("/projects/exclusions/delete", { project_id: projectId, exclusion_id: exclusionId })
};
var knownMembersApi = {
  list: (projectId) => api.get(`/projects/known-members?project_id=${projectId}`)
};
var connectionsApi = {
  list: () => api.get("/projects/connections")
};
var gateApi = {
  status: () => apiFetch("/gate/status", { skipAuth: true }),
  setup: (data) => apiFetch("/gate/setup", { ...data, skipAuth: true }),
  validate: (data) => apiFetch("/gate/validate", { ...data, skipAuth: true }),
  lock: () => api.post("/gate/lock", {})
};

// web/static/core/events.ts
var EventBus = class {
  listeners = /* @__PURE__ */ new Map();
  subscriptionId = 0;
  /**
   * Subscribe to an event
   */
  on(event, callback) {
    if (!this.listeners.has(event)) {
      this.listeners.set(event, /* @__PURE__ */ new Set());
    }
    this.listeners.get(event).add(callback);
    const id = ++this.subscriptionId;
    return {
      id,
      unsubscribe: () => this.off(event, callback)
    };
  }
  /**
   * Unsubscribe from an event
   */
  off(event, callback) {
    const set = this.listeners.get(event);
    if (!set) return false;
    const result = set.delete(callback);
    if (set.size === 0) {
      this.listeners.delete(event);
    }
    return result;
  }
  /**
   * Emit an event to all subscribers
   */
  emit(event, data) {
    const set = this.listeners.get(event);
    if (!set) return 0;
    let count = 0;
    for (const callback of set) {
      try {
        callback(data);
        count++;
      } catch (error) {
        console.error(`Error in event handler for ${event}:`, error);
      }
    }
    return count;
  }
  /**
   * Emit an event asynchronously (non-blocking)
   */
  async emitAsync(event, data) {
    const set = this.listeners.get(event);
    if (!set) return 0;
    const promises = Array.from(set).map(async (callback) => {
      try {
        await callback(data);
        return true;
      } catch (error) {
        console.error(`Error in async event handler for ${event}:`, error);
        return false;
      }
    });
    const results = await Promise.allSettled(promises);
    return results.filter((r) => r.status === "fulfilled" && r.value).length;
  }
  /**
   * Get listener count for an event
   */
  listenerCount(event) {
    return this.listeners.get(event)?.size || 0;
  }
  /**
   * Clear all listeners for an event
   */
  clear(event) {
    this.listeners.delete(event);
  }
  /**
   * Clear all listeners
   */
  clearAll() {
    this.listeners.clear();
  }
};
var events = new EventBus();
var EventType = {
  // Sync events
  SYNC_START: "sync:start",
  SYNC_PROGRESS: "sync:progress",
  SYNC_COMPLETE: "sync:complete",
  SYNC_ERROR: "sync:error",
  SYNC_INCOMING_CHANGES: "sync:incoming_changes",
  SYNC_OUTGOING_CHANGES: "sync:outgoing_changes",
  SYNC_CONFLICT: "sync:conflict",
  SYNC_DECISION_NEEDED: "sync:decision_needed",
  // Transfer events
  TRANSFER_START: "transfer:start",
  TRANSFER_PROGRESS: "transfer:progress",
  TRANSFER_COMPLETE: "transfer:complete",
  TRANSFER_ERROR: "transfer:error",
  TRANSFER_PAUSE: "transfer:pause",
  TRANSFER_RESUME: "transfer:resume",
  TRANSFER_CANCEL: "transfer:cancel",
  // Network events
  NETWORK_STATUS_CHANGE: "network:status_change",
  NETWORK_PEER_DISCOVERED: "network:peer_discovered",
  NETWORK_PEER_LOST: "network:peer_lost",
  NETWORK_TUNNEL_CONNECTED: "network:tunnel_connected",
  NETWORK_TUNNEL_DISCONNECTED: "network:tunnel_disconnected",
  NETWORK_INVITE_RECEIVED: "network:invite_received",
  NETWORK_SHARE_RECEIVED: "network:share_received",
  // Project events
  PROJECT_CREATED: "project:created",
  PROJECT_UPDATED: "project:updated",
  PROJECT_DELETED: "project:deleted",
  PROJECT_MEMBER_ADDED: "project:member_added",
  PROJECT_MEMBER_REMOVED: "project:member_removed",
  PROJECT_MEMBER_UPDATED: "project:member_updated",
  PROJECT_OWNERSHIP_TRANSFERRED: "project:ownership_transferred",
  // User events
  User_PROFILE_UPDATED: "user:profile_updated",
  User_IDENTITY_CHANGED: "user:identity_changed",
  // UI events
  UI_TAB_CHANGED: "ui:tab_changed",
  UI_MODAL_OPEN: "ui:modal_open",
  UI_MODAL_CLOSE: "ui:modal_close",
  UI_TOAST: "ui:toast",
  UI_CONFIRM: "ui:confirm",
  UI_NOTIFICATION: "ui:notification",
  // Auth events
  AUTH_LOGIN: "auth:login",
  AUTH_LOGOUT: "auth:logout",
  AUTH_LOCKED: "auth:locked",
  AUTH_UNLOCKED: "auth:unlocked",
  // Settings events
  SETTINGS_CHANGED: "settings:changed"
};
var publishToast = (type, message, duration, action) => {
  events.emit(EventType.UI_TOAST, { type, message, duration, action });
  try {
    if (typeof document !== "undefined") {
      document.dispatchEvent(new CustomEvent("espejo:toast", { detail: { type, message, duration, action } }));
    }
  } catch {
  }
};
var emitConfirm = (data) => {
  events.emit(EventType.UI_CONFIRM, data);
};
var emitNotification = (title, body, options) => {
  events.emit(EventType.UI_NOTIFICATION, { title, body, ...options });
};
var emitProjectCreated = (projectId, projectName) => {
  events.emit(EventType.PROJECT_CREATED, { projectId, projectName });
};
var emitProjectUpdated = (projectId, projectName) => {
  events.emit(EventType.PROJECT_UPDATED, { projectId, projectName });
};
var emitMemberAdded = (projectId, userId, username, displayName, access, folderPath) => {
  events.emit(EventType.PROJECT_MEMBER_ADDED, { projectId, userId, username, displayName, access, folderPath });
};
var emitOwnershipTransferred = (projectId, projectName, fromUserId, toUserId) => {
  events.emit(EventType.PROJECT_OWNERSHIP_TRANSFERRED, { projectId, projectName, fromUserId, toUserId });
};
var emitSyncStart = (projectId, direction, remoteProjectId) => {
  events.emit(EventType.SYNC_START, { projectId, direction, remoteProjectId });
};
var emitSyncComplete = (projectId, direction, remoteProjectId) => {
  events.emit(EventType.SYNC_COMPLETE, { projectId, direction, remoteProjectId });
};
var emitIncomingChanges = (projectId, changes) => {
  events.emit(EventType.SYNC_INCOMING_CHANGES, { projectId, changes });
};
var emitTransferProgress = (remoteProjectId, phase, sent, total, transport) => {
  events.emit(EventType.TRANSFER_PROGRESS, { remoteProjectId, phase, sent, total, transport });
};
var emitNetworkStatusChange = (mode, healthy, details) => {
  events.emit(EventType.NETWORK_STATUS_CHANGE, { mode, healthy, details });
};
var emitSettingsChanged = (key, value) => {
  events.emit(EventType.SETTINGS_CHANGED, { key, value });
};
var debugEnabled = false;
var originalEmit = events.emit.bind(events);
events.emit = function(event, data) {
  if (debugEnabled) {
    console.log(`[Event] ${event}`, data);
  }
  return originalEmit(event, data);
};
events.debug = (enabled) => {
  debugEnabled = enabled;
  console.log(`Event debugging ${enabled ? "enabled" : "disabled"}`);
};

// web/static/core/store.ts
var activeComputation = null;
function signal(initialValue) {
  let value = initialValue;
  const subscribers = /* @__PURE__ */ new Set();
  const getter = () => {
    if (activeComputation) {
      activeComputation._deps.add(s);
    }
    return value;
  };
  const s = getter;
  s.set = (newValue) => {
    const nextValue = typeof newValue === "function" ? newValue(value) : newValue;
    if (Object.is(value, nextValue)) return;
    value = nextValue;
    for (const callback of subscribers) {
      try {
        callback(value);
      } catch (error) {
        console.error("Signal subscriber error:", error);
      }
    }
  };
  s.subscribe = (callback) => {
    subscribers.add(callback);
    return () => subscribers.delete(callback);
  };
  s.peek = () => value;
  return s;
}
function computed(fn) {
  let value;
  let stale = true;
  const subscribers = /* @__PURE__ */ new Set();
  const dependencies = /* @__PURE__ */ new Set();
  let liveSubscriptions = [];
  function trigger() {
    if (!stale) {
      stale = true;
      for (const callback of subscribers) {
        try {
          callback(value);
        } catch (error) {
          console.error("Computed subscriber error:", error);
        }
      }
    }
  }
  function recompute() {
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
    dependencies.clear();
    const previous = activeComputation;
    activeComputation = c;
    try {
      value = fn();
    } finally {
      activeComputation = previous;
    }
    for (const dep of dependencies) {
      liveSubscriptions.push(dep.subscribe(trigger));
    }
    stale = false;
    return value;
  }
  const c = (() => {
    return stale ? recompute() : value;
  });
  c._deps = dependencies;
  c.subscribe = (callback) => {
    subscribers.add(callback);
    return () => subscribers.delete(callback);
  };
  c.peek = () => stale ? recompute() : value;
  return c;
}
function effect(fn) {
  let cleanup;
  let stale = true;
  let liveSubscriptions = [];
  let disposed = false;
  const run = () => {
    if (!stale || disposed) return;
    stale = false;
    const tracker = { _deps: /* @__PURE__ */ new Set() };
    const previous = activeComputation;
    activeComputation = tracker;
    try {
      if (cleanup) {
        try {
          cleanup();
        } catch (e) {
          console.error("Effect cleanup error:", e);
        }
      }
      cleanup = fn();
    } finally {
      activeComputation = previous;
    }
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
    for (const dep of tracker._deps) {
      liveSubscriptions.push(dep.subscribe(run));
    }
  };
  run();
  return () => {
    disposed = true;
    if (cleanup) {
      try {
        cleanup();
      } catch (e) {
        console.error("Effect cleanup error:", e);
      }
      cleanup = void 0;
    }
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
  };
}
function createStore(initialState) {
  const signals = {};
  for (const key of Object.keys(initialState)) {
    signals[key] = signal(initialState[key]);
  }
  return {
    get: (key) => signals[key](),
    set: (key, value) => {
      signals[key].set(value);
    },
    subscribe: (key, callback) => {
      return signals[key].subscribe(callback);
    },
    peek: (key) => signals[key].peek(),
    keys: () => Object.keys(signals),
    values: () => Object.values(signals).map((s) => s()),
    entries: () => Object.entries(signals).map(([k, s]) => [k, s()])
  };
}
var batchDepth = 0;
var batchedUpdates = [];
function batch(fn) {
  batchDepth++;
  try {
    fn();
  } finally {
    batchDepth--;
    if (batchDepth === 0) {
      const updates = [...batchedUpdates];
      batchedUpdates.length = 0;
      for (const update of updates) {
        update();
      }
    }
  }
}
function reactiveArray(initial = []) {
  const signal_ = signal([...initial]);
  const arr = new Proxy([...initial], {
    get(target, prop) {
      if (prop === "push") {
        return (...items) => {
          const newLength = target.push(...items);
          signal_.set([...target]);
          return newLength;
        };
      }
      if (prop === "pop") {
        return () => {
          const result = target.pop();
          signal_.set([...target]);
          return result;
        };
      }
      if (prop === "shift") {
        return () => {
          const result = target.shift();
          signal_.set([...target]);
          return result;
        };
      }
      if (prop === "unshift") {
        return (...items) => {
          const newLength = target.unshift(...items);
          signal_.set([...target]);
          return newLength;
        };
      }
      if (prop === "splice") {
        return (start, deleteCount, ...items) => {
          const result = target.splice(start, deleteCount, ...items);
          signal_.set([...target]);
          return result;
        };
      }
      if (prop === "sort") {
        return (compareFn) => {
          target.sort(compareFn);
          signal_.set([...target]);
          return arr;
        };
      }
      if (prop === "reverse") {
        return () => {
          target.reverse();
          signal_.set([...target]);
          return arr;
        };
      }
      if (prop === "filter") {
        return (callback) => {
          return reactiveArray(target.filter(callback));
        };
      }
      if (prop === "map") {
        return (callback) => {
          return reactiveArray(target.map(callback));
        };
      }
      if (prop === "forEach") {
        return (callback) => {
          target.forEach(callback);
        };
      }
      if (prop === "find") {
        return (callback) => {
          return target.find(callback);
        };
      }
      if (prop === "findIndex") {
        return (callback) => {
          return target.findIndex(callback);
        };
      }
      if (prop === "subscribe") {
        return signal_.subscribe;
      }
      if (prop === "length") {
        return target.length;
      }
      if (prop === Symbol.iterator) {
        return target[Symbol.iterator].bind(target);
      }
      if (typeof prop === "string" && /^\d+$/.test(prop)) {
        return target[parseInt(prop)];
      }
      return target[prop];
    },
    set(target, prop, value) {
      if (typeof prop === "string" && /^\d+$/.test(prop)) {
        target[parseInt(prop)] = value;
        signal_.set([...target]);
        return true;
      }
      if (prop === "_signal") {
        target[prop] = value;
        return true;
      }
      return false;
    }
  });
  arr._signal = signal_;
  return arr;
}
function createPersistedStore(key, initialState) {
  const store = createStore(initialState);
  try {
    const saved = localStorage.getItem(key);
    if (saved) {
      const parsed = JSON.parse(saved);
      for (const key2 of Object.keys(parsed)) {
        if (key2 in store) {
          store.set(key2, parsed[key2]);
        }
      }
    }
  } catch (e) {
    console.warn(`Failed to load persisted store ${key}:`, e);
  }
  for (const key2 of Object.keys(initialState)) {
    store.subscribe(key2, (value) => {
      try {
        const current = store.entries().reduce((acc, [k, v]) => {
          acc[k] = v;
          return acc;
        }, {});
        localStorage.setItem(key2, JSON.stringify(current));
      } catch (e) {
        console.warn(`Failed to save persisted store ${key2}:`, e);
      }
    });
  }
  return {
    ...store,
    save: () => {
      try {
        const current = store.entries().reduce((acc, [k, v]) => {
          acc[k] = v;
          return acc;
        }, {});
        localStorage.setItem(key, JSON.stringify(current));
      } catch (e) {
        console.warn(`Failed to save persisted store ${key}:`, e);
      }
    },
    load: () => {
      try {
        const saved = localStorage.getItem(key);
        if (saved) {
          const parsed = JSON.parse(saved);
          for (const key2 of Object.keys(parsed)) {
            if (key2 in store) {
              store.set(key2, parsed[key2]);
            }
          }
        }
      } catch (e) {
        console.warn(`Failed to load persisted store ${key}:`, e);
      }
    }
  };
}

// web/static/features/projects/detail.js
var projectDetail = signal(null);
var isLoading = signal(false);
var members = signal([]);
var invites = signal([]);
var persistent = signal([]);
var extensionRules = signal([]);
var EXTENSION_RULES = ["persistent", "project", "exclude"];
var EXTENSION_RULE_LABELS = {
  persistent: "Persistente",
  project: "Proyecto",
  exclude: "Excluir"
};
function ruleForDisplay(rule) {
  return rule === "include" || rule === "project" ? "project" : rule;
}
function ruleForWrite(rule) {
  return rule === "project" ? "include" : rule;
}
async function initProjectDetail(projectId) {
  await loadProjectDetail(projectId);
  await loadMembers(projectId);
  await loadInvites(projectId);
  await loadPersistent(projectId);
  await loadExtensionRules(projectId);
  events.on(EventType.PROJECT_UPDATED, async (data) => {
    if (data.projectId === projectId) await loadProjectDetail(projectId);
  });
  events.on(EventType.PROJECT_MEMBER_ADDED, async (data) => {
    if (data.projectId === projectId) await loadMembers(projectId);
  });
  events.on(EventType.PROJECT_MEMBER_REMOVED, async (data) => {
    if (data.projectId === projectId) await loadMembers(projectId);
  });
}
async function loadProjectDetail(projectId) {
  isLoading.set(true);
  try {
    const data = await projectsApi.get(projectId);
    projectDetail.set(data);
  } catch (error) {
    console.error("Failed to load project detail:", error);
  } finally {
    isLoading.set(false);
  }
}
async function loadMembers(projectId) {
  try {
    const data = await projectsApi.members.list(projectId);
    members.set(data || []);
  } catch (error) {
    console.error("Failed to load members:", error);
  }
}
async function loadInvites(projectId) {
  try {
    const data = await projectsApi.invites.list(projectId);
    invites.set(data || []);
  } catch (error) {
    console.error("Failed to load invites:", error);
  }
}
async function loadPersistent(projectId) {
  try {
    const data = await projectsApi.persistent(projectId);
    persistent.set(data || []);
  } catch (error) {
    console.error("Failed to load persistent resources:", error);
  }
}
async function loadExtensionRules(projectId) {
  try {
    const data = await api.get(`/projects/exclusions?project_id=${projectId}&view=rules`);
    extensionRules.set(data || []);
  } catch (error) {
    console.error("Failed to load extension rules:", error);
  }
}
function buildExtensionRuleChips(persistentResources, rules) {
  const byExt = /* @__PURE__ */ new Map();
  for (const rule of rules || []) {
    const value = ruleForDisplay(rule.rule);
    if (EXTENSION_RULES.includes(value)) byExt.set(rule.ext, value);
  }
  for (const resource of persistentResources || []) {
    const path = resource.resource_path || resource.path || "";
    const dot = String(path).lastIndexOf(".");
    if (dot <= 0) continue;
    const ext = String(path).slice(dot).toLowerCase();
    if (!byExt.has(ext)) byExt.set(ext, ruleForDisplay("include"));
  }
  const rulesByExt = new Map((rules || []).map((rule) => [rule.ext, rule]));
  return [...byExt.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([ext, rule]) => {
    const stored = rulesByExt.get(ext);
    const source = !stored ? "derived" : stored.source === "global" ? "global" : "project";
    return {
      ext,
      rule,
      configured: source === "project",
      source,
      chips: EXTENSION_RULES.map((value) => ({
        value,
        label: EXTENSION_RULE_LABELS[value],
        selected: value === rule
      }))
    };
  });
}
function getProjectDetail() {
  return projectDetail;
}
function getIsLoading() {
  return isLoading;
}
function getMembers() {
  return members;
}
function getInvites() {
  return invites;
}
function getPersistent() {
  return persistent;
}
function getExtensionRules() {
  return extensionRules;
}
var rulesProjectId = null;
var rulesContainer = null;
var pendingRules = /* @__PURE__ */ new Set();
var pendingReset = false;
var rulesError = "";
function escapeChip(value) {
  return String(value).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;"
  })[ch]);
}
function repaintRules() {
  if (rulesContainer && rulesProjectId !== null) renderExtensionRuleChips(rulesProjectId, rulesContainer);
}
function renderExtensionRuleChips(projectId, container) {
  rulesProjectId = projectId;
  if (container) rulesContainer = container;
  const target = container || rulesContainer;
  if (!target) return;
  const rows = buildExtensionRuleChips(persistent(), extensionRules()).map(({ ext, chips, configured, source }) => {
    const safeExt = escapeChip(ext);
    const pending = pendingRules.has(ext) || pendingReset;
    const buttons = chips.map((option) => {
      const pressed = option.selected ? "true" : "false";
      return `<button type="button" class="btn btn-secondary btn-sm ext-rule-chip${option.selected ? " selected" : ""}" data-rule-action="set" data-ext="${safeExt}" data-rule="${escapeChip(option.value)}" aria-pressed="${pressed}"${pending ? ' disabled aria-disabled="true"' : ""}>${escapeChip(option.label)}</button>`;
    }).join("");
    const remove = configured ? `<button type="button" class="btn btn-secondary btn-sm ext-rule-remove" data-rule-action="remove" data-ext="${safeExt}"${pending ? ' disabled aria-disabled="true"' : ""}>Quitar regla</button>` : "";
    const origin = source === "global" ? '<span class="ext-rule-origin">General</span>' : "";
    const status = pendingRules.has(ext) ? '<span class="ext-rule-pending" role="status">Guardando\u2026</span>' : "";
    return `<div class="ext-rule-row${pending ? " pending" : ""}" data-ext="${safeExt}"><span class="ext-rule-ext">${safeExt}</span>${origin}<span class="ext-rule-chips">${buttons}${remove}</span>${status}</div>`;
  }).join("");
  const hasProjectRules = (extensionRules() || []).some((r) => r.source !== "global");
  const reset = hasProjectRules ? `<button type="button" class="btn btn-secondary btn-sm ext-rule-reset" data-rule-action="reset"${pendingReset ? ' disabled aria-disabled="true"' : ""}>${pendingReset ? "Restableciendo\u2026" : "Restablecer reglas"}</button>` : "";
  const error = rulesError ? `<p class="ext-rule-error" role="alert">${escapeChip(rulesError)}</p>` : "";
  target.innerHTML = `<div class="pd-sidebar-section ext-rules"><h4>Reglas por extensi\xF3n</h4><p class="ext-rule-hint">Persistente y Proyecto se sincronizan solos; Excluir deja el archivo fuera de la revisi\xF3n.</p>${error}${reset}<div class="ext-rule-list">${rows || '<p class="ext-rule-empty">No hay extensiones con reglas todav\xEDa.</p>'}</div></div>`;
  target.querySelectorAll("[data-rule-action]").forEach((node) => {
    node.addEventListener("click", () => {
      const button = node;
      void applyRuleAction(button.dataset.ext || "", button.dataset.rule || "", button.dataset.ruleAction || "");
    });
  });
}
async function applyRuleAction(ext, rule, action) {
  if (rulesProjectId === null) return;
  if (action === "set" && !EXTENSION_RULES.includes(rule)) return;
  if (action !== "set" && action !== "remove" && action !== "reset") return;
  if (action === "reset") {
    pendingReset = true;
  } else {
    pendingRules.add(ext);
  }
  rulesError = "";
  repaintRules();
  try {
    if (action === "remove") await deleteExtensionRule(rulesProjectId, ext);
    else if (action === "reset") await resetExtensionRules(rulesProjectId);
    else await setExtensionRule(rulesProjectId, ext, ruleForWrite(rule));
  } catch (error) {
    console.error("Failed to save extension rule:", error);
    rulesError = action === "reset" ? "No se pudieron restablecer las reglas. Int\xE9ntalo de nuevo." : "No se pudo guardar la regla. Int\xE9ntalo de nuevo.";
  } finally {
    pendingRules.delete(ext);
    pendingReset = false;
    repaintRules();
  }
}
async function initProjectDetailRules(projectId, container) {
  rulesProjectId = projectId;
  rulesContainer = container;
  pendingRules.clear();
  pendingReset = false;
  rulesError = "";
  await loadPersistent(projectId);
  await loadExtensionRules(projectId);
  renderExtensionRuleChips(projectId, container);
}
if (typeof window !== "undefined") {
  window.initProjectDetailRules = initProjectDetailRules;
}
async function addMember(projectId, data) {
  try {
    await projectsApi.members.add(projectId, data);
    await loadMembers(projectId);
  } catch (error) {
    console.error("Failed to add member:", error);
    throw error;
  }
}
async function updateMember(projectId, userId, data) {
  try {
    await projectsApi.members.update(projectId, userId, data);
    await loadMembers(projectId);
  } catch (error) {
    console.error("Failed to update member:", error);
    throw error;
  }
}
async function removeMember(projectId, userId) {
  try {
    await projectsApi.members.remove(projectId, userId);
    await loadMembers(projectId);
  } catch (error) {
    console.error("Failed to remove member:", error);
    throw error;
  }
}
async function createInvite(projectId, data) {
  try {
    await projectsApi.invites.create(projectId, data);
    await loadInvites(projectId);
  } catch (error) {
    console.error("Failed to create invite:", error);
    throw error;
  }
}
async function deleteInvite(projectId, inviteId) {
  try {
    await projectsApi.invites.delete(projectId, inviteId);
    await loadInvites(projectId);
  } catch (error) {
    console.error("Failed to delete invite:", error);
    throw error;
  }
}
async function addPersistent(projectId, data) {
  try {
    await api.post("/projects/persistent", { project_id: projectId, resource_path: data.resource_path, kind: data.kind });
    await loadPersistent(projectId);
  } catch (error) {
    console.error("Failed to add persistent resource:", error);
    throw error;
  }
}
async function setExtensionRule(projectId, ext, rule) {
  try {
    if (rule !== "include" && !EXTENSION_RULES.includes(rule)) throw new Error("invalid rule");
    await api.post("/projects/exclusions", { project_id: projectId, ext, rule });
    await loadExtensionRules(projectId);
  } catch (error) {
    console.error("Failed to save extension rule:", error);
    throw error;
  }
}
async function deleteExtensionRule(projectId, ext) {
  try {
    await api.delete(`/projects/exclusions?project_id=${projectId}&ext=${encodeURIComponent(ext)}`);
    await loadExtensionRules(projectId);
  } catch (error) {
    console.error("Failed to delete extension rule:", error);
    throw error;
  }
}
async function resetExtensionRules(projectId) {
  try {
    await api.delete(`/projects/exclusions?project_id=${projectId}&reset=1`);
    await loadExtensionRules(projectId);
  } catch (error) {
    console.error("Failed to reset extension rules:", error);
    throw error;
  }
}
async function updateProjectSettings(projectId, data) {
  try {
    await projectsApi.update(projectId, data);
    await loadProjectDetail(projectId);
  } catch (error) {
    console.error("Failed to update project:", error);
    throw error;
  }
}
async function lockProject(projectId) {
  return projectsApi.lock(projectId);
}
async function forceSyncProject(projectId) {
  return projectsApi.forceSync(projectId);
}
async function transferOwnership(projectId, newOwnerUserId) {
  return projectsApi.transferOwnership(projectId, newOwnerUserId);
}
function destroy() {
  projectDetail.set(null);
  isLoading.set(false);
  members.set([]);
  invites.set([]);
  persistent.set([]);
  extensionRules.set([]);
  pendingRules.clear();
  pendingReset = false;
  rulesError = "";
  rulesContainer = null;
}
export {
  EXTENSION_RULES,
  addMember,
  addPersistent,
  buildExtensionRuleChips,
  createInvite,
  deleteExtensionRule,
  deleteInvite,
  destroy,
  forceSyncProject,
  getExtensionRules,
  getInvites,
  getIsLoading,
  getMembers,
  getPersistent,
  getProjectDetail,
  initProjectDetail,
  initProjectDetailRules,
  lockProject,
  removeMember,
  renderExtensionRuleChips,
  resetExtensionRules,
  setExtensionRule,
  transferOwnership,
  updateMember,
  updateProjectSettings
};
//# sourceMappingURL=detail.js.map
