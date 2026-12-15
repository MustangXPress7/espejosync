// web/static/core/api.ts
var API_BASE = "/api";
function isApiError(error2) {
  return error2 && typeof error2.status === "number";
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
    const error2 = new Error(data?.error || (typeof data === "string" && data.trim() ? data.trim() : "") || `HTTP ${response.status}`);
    error2.status = response.status;
    error2.response = response;
    error2.data = data;
    throw error2;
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
    } catch (error2) {
      lastError = error2;
      if (isApiError(error2) && error2.status && error2.status >= 400 && error2.status < 500 && error2.status !== 429) {
        throw error2;
      }
      if (error2 instanceof DOMException && error2.name === "AbortError") {
        throw error2;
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
      } catch (error2) {
        console.error(`Error in event handler for ${event}:`, error2);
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
      } catch (error2) {
        console.error(`Error in async event handler for ${event}:`, error2);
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
      } catch (error2) {
        console.error("Signal subscriber error:", error2);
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
        } catch (error2) {
          console.error("Computed subscriber error:", error2);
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

// web/static/lib/escape.js
function escapeText(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
function escapeAttr(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}
function escapeHtml(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}

// web/static/ui/modal.js
var openModals = [];
function createModalElement(options) {
  const modal = document.createElement("dialog");
  const modalId = "modal-" + Date.now() + "-" + Math.random().toString(36).slice(2);
  const titleId = `${modalId}-title`;
  modal.className = "modal";
  modal.setAttribute("aria-labelledby", titleId);
  const sizeClass = options.size ? `modal-${options.size}` : "modal-md";
  modal.innerHTML = `
		<div class="modal-content ${sizeClass}" role="document">
			<div class="modal-header">
				<h3 id="${titleId}" class="modal-title">${escapeHtml(options.title)}</h3>
				<button type="button" class="modal-close" aria-label="Cerrar">\u2715</button>
			</div>
			<div class="modal-body"></div>
			<div class="modal-footer"></div>
		</div>
	`;
  const body = modal.querySelector(".modal-body");
  if (typeof options.content === "string") {
    body.innerHTML = options.content;
  } else {
    body.appendChild(options.content);
  }
  const footer = modal.querySelector(".modal-footer");
  if (options.actions && options.actions.length > 0) {
    for (const action of options.actions) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `btn btn-${action.variant}`;
      btn.textContent = action.label;
      btn.addEventListener("click", () => {
        action.onClick();
      });
      footer.appendChild(btn);
    }
  }
  if ("closedby" in modal) modal.setAttribute("closedby", "any");
  modal.addEventListener("click", (e) => {
    if (e.target === modal) removeModal(modal, true);
  });
  modal.querySelector(".modal-close")?.addEventListener("click", () => removeModal(modal, true));
  const handle = {
    userOnClose: options.onClose,
    notifyClose: true,
    cleaned: false,
    // Escape fires `cancel` before `close`. Keep the user-close default in
    // case a platform closes without emitting `close` only after `cancel`.
    cancel: () => {
      handle.notifyClose = true;
    },
    closeEvent: () => finalizeModal(modal)
  };
  modal.__handle = handle;
  modal.addEventListener("cancel", handle.cancel);
  modal.addEventListener("close", handle.closeEvent);
  openModals.push({ id: modalId, close: () => removeModal(modal, true), modal });
  return modal;
}
function finalizeModal(modal) {
  const handle = modal.__handle;
  if (!handle || handle.cleaned) return;
  handle.cleaned = true;
  modal.removeEventListener("cancel", handle.cancel);
  modal.removeEventListener("close", handle.closeEvent);
  if (modal.parentNode) modal.remove();
  const idx = openModals.findIndex((m) => m.modal === modal);
  if (idx >= 0) openModals.splice(idx, 1);
  if (handle.notifyClose && typeof handle.userOnClose === "function") handle.userOnClose();
}
function removeModal(modal, notifyClose) {
  const handle = modal.__handle;
  if (handle) handle.notifyClose = notifyClose;
  if (modal.open) {
    modal.close();
  } else {
    finalizeModal(modal);
  }
}
var closeModal = (modal) => {
  const target = modal || openModals[openModals.length - 1]?.modal;
  if (target) removeModal(target, false);
};
function openModal(options) {
  const modal = createModalElement(options);
  document.body.appendChild(modal);
  modal.showModal();
  const firstFocusable = modal.querySelector(
    '.modal-content button, .modal-content [href], .modal-content input, .modal-content select, .modal-content textarea, .modal-content [tabindex]:not([tabindex="-1"])'
  );
  (firstFocusable || modal).focus();
  return {
    close: () => removeModal(modal, true)
  };
}
function closeAllModals() {
  for (const { close } of [...openModals]) close();
}
function isModalOpen() {
  return openModals.length > 0;
}
function alertModal(title, message) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [{ label: "OK", variant: "primary", onClick: resolve }]
    });
  });
}
function confirmModal(title, message, options = {}) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [
        { label: options.cancelLabel || "Cancelar", variant: "secondary", onClick: () => resolve(false) },
        { label: options.confirmLabel || "Confirmar", variant: "primary", onClick: () => resolve(true) }
      ]
    });
  });
}

// web/static/ui/confirm.ts
function confirm(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || "Cancelar",
          variant: "secondary",
          onClick: () => {
            closeModal();
            resolve(false);
          }
        },
        {
          label: options.confirmLabel || "Confirmar",
          variant: options.variant === "danger" ? "danger" : "primary",
          onClick: () => {
            closeModal();
            resolve(true);
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}
function confirmDangerous(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || "Cancelar",
          variant: "secondary",
          onClick: () => {
            closeModal();
            resolve(false);
          }
        },
        {
          label: "Continuar",
          variant: "danger",
          onClick: () => {
            closeModal();
            openModal({
              title: options.step2Title || "\xBFEst\xE1s completamente seguro?",
              content: options.step2Message,
              actions: [
                {
                  label: options.cancelLabel || "Cancelar",
                  variant: "secondary",
                  onClick: () => {
                    closeModal();
                    resolve(false);
                  }
                },
                {
                  label: options.confirmLabel || "S\xED, confirmar",
                  variant: "danger",
                  onClick: () => {
                    closeModal();
                    resolve(true);
                  }
                }
              ],
              onClose: () => resolve(false)
            });
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}

// web/static/ui/modal-dropdown.js
var previousActiveElement = null;
function trapFocus(element) {
  previousActiveElement = document.activeElement;
  const focusableSelectors = 'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])';
  const focusable = Array.from(element.querySelectorAll(focusableSelectors));
  if (!focusable.length) return;
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  function handler(e) {
    if (e.key === "Tab") {
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    }
    if (e.key === "Escape") {
      closeModalFromElement(element);
    }
  }
  element._trapHandler = handler;
  element.addEventListener("keydown", handler);
  if (!element.contains(document.activeElement)) {
    try {
      first.focus();
    } catch (e) {
    }
  }
}
function releaseFocusTrap(element) {
  if (element && element._trapHandler) {
    element.removeEventListener("keydown", element._trapHandler);
    element._trapHandler = null;
  }
}
function restoreFocus() {
  if (previousActiveElement && typeof previousActiveElement.focus === "function") {
    try {
      previousActiveElement.focus();
    } catch (e) {
    }
  }
  previousActiveElement = null;
}
function closeModalFromElement(modal) {
  releaseFocusTrap(modal);
  modal.classList.remove("active");
  const content = modal.querySelector ? modal.querySelector(".modal-content") : modal;
  const triggerId = (content || modal).dataset && (content || modal).dataset.triggerId;
  if (triggerId) {
    const trigger = document.getElementById(triggerId);
    if (trigger) {
      trigger.focus();
      return;
    }
  }
  restoreFocus();
}
function closeModal2(id) {
  const modal = document.getElementById(id);
  if (!modal) return;
  closeModalFromElement(modal);
}
function toggleDropdown(id) {
  const container = document.getElementById(id);
  if (!container) return;
  const menu = container.querySelector(".dropdown-menu[popover]") || container.querySelector(".dropdown-menu");
  if (!menu || typeof menu.showPopover !== "function") return;
  const trigger = container.querySelector('[aria-controls="' + menu.id + '"]');
  const opening = !menu.matches(":popover-open");
  document.querySelectorAll(".dropdown-menu[popover]:popover-open").forEach((m) => {
    if (m !== menu) m.hidePopover();
  });
  if (opening) {
    if (trigger) menu.showPopover({ source: trigger });
    else menu.showPopover();
    if (trigger) trigger.setAttribute("aria-expanded", "true");
    if (id === "new-project-dropdown") syncMenuConnectionState();
  } else {
    menu.hidePopover();
    if (trigger) trigger.setAttribute("aria-expanded", "false");
  }
}
function setupDropdowns() {
  document.querySelectorAll(".dropdown-menu[popover]").forEach((menu) => {
    const trigger = document.querySelector('[aria-controls="' + menu.id + '"]');
    if (!trigger) return;
    menu.addEventListener("beforetoggle", (e) => {
      if (e.newState === "open") trigger.setAttribute("aria-expanded", "true");
    });
    menu.addEventListener("toggle", (e) => {
      if (e.newState === "closed") {
        trigger.setAttribute("aria-expanded", "false");
        trigger.focus();
      }
    });
  });
}
function syncMenuConnectionState() {
  const menuState = document.getElementById("menu-connection-state");
  const topText = document.getElementById("topbar-net-status-text");
  if (!menuState || !topText) return;
  menuState.textContent = topText.textContent;
}
function closeDropdown(id) {
  const container = document.getElementById(id);
  if (!container) return;
  const menu = container.querySelector(".dropdown-menu[popover]") || container.querySelector(".dropdown-menu");
  if (menu && typeof menu.hidePopover === "function" && menu.matches(":popover-open")) {
    menu.hidePopover();
  }
}
document.addEventListener("click", (e) => {
  if (!e.target.closest(".dropdown")) {
    document.querySelectorAll(".dropdown-menu[popover]:popover-open").forEach((m) => m.hidePopover());
  }
});

// web/static/features/sync/route-incoming-or-pending.js
function routeIncomingOrPending(change) {
  return change.source === "incoming" ? "incoming" : "pending";
}

// web/static/features/sync/parking-view.js
var CANCELLABLE_SOURCES = /* @__PURE__ */ new Set(["pending_inbox", "bridge_queues", "owner_push", "server_pending"]);
var CANCELLABLE_STATES = /* @__PURE__ */ new Set(["parked", "delivered"]);
var COLLAB_PIPELINE_LABELS = {
  // Etapa 1: server_pending (to_authority)
  "server_pending:to_authority": "Enviando al servidor...",
  // Etapa 2: bridge_queues (to_authority)
  "bridge_queues:to_authority": "En servidor, enviando al propietario",
  // Etapa 3: incoming_changes (pending/review)
  "incoming_changes:pending": "Preparado para revisi\xF3n por el propietario",
  // Etapa 4: incoming_changes (accepted/rejected/superseded)
  "incoming_changes:done": "Aprobado/Rechazado por el propietario"
};
var COLLAB_PIPELINE_BADGES = {
  "server_pending:to_authority": "badge-warning",
  "bridge_queues:to_authority": "badge-success",
  "incoming_changes:pending": "badge-primary",
  "incoming_changes:done": "badge-success"
};
var MEMBER_ADDED_LABEL = "Se ha unido un miembro";
function memberAddedLabel(memberName) {
  const nombre = typeof memberName === "string" ? memberName.trim() : "";
  if (!nombre) return MEMBER_ADDED_LABEL;
  return `${escapeHtml(nombre)} se ha unido a tu proyecto`;
}
function isCancellableCollabStage(entry) {
  if (!entry || !entry.source) return false;
  const source = entry.source;
  const direction = entry.direction;
  const status = entry.review_status || entry.raw_status || entry.state;
  if (source === "server_pending" && direction === "to_authority") return true;
  if (source === "bridge_queues" && direction === "to_authority") return true;
  return false;
}
function parkingCancelButtonHtml(entry, escapeHtml2) {
  if (!entry || !isCancellableCollabStage(entry)) return "";
  const id = entry.raw_id ?? entry.id ?? "";
  const numericId = Number(id);
  if (!Number.isFinite(numericId) || numericId <= 0) return "";
  const source = escapeHtml2(String(entry.source));
  const stage = entry.source === "server_pending" ? "server_pending" : "bridge_queues";
  const stageAttr = escapeHtml2(stage);
  return `<button class="btn btn-danger btn-sm parking-cancel-btn" data-source="${source}" data-id="${numericId}" data-stage="${stageAttr}" aria-label="Cancelar env\xEDo en etapa ${stage}">Cancelar</button>`;
}
function isCancellableParkingEntry(source, state) {
  return CANCELLABLE_SOURCES.has(source) && CANCELLABLE_STATES.has(state);
}
function getParkingDirectionLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  if (entry.direction === "to_authority") return "Hacia la autoridad";
  if (entry.direction === "to_collaborator") return "Hacia el colaborador";
  return "";
}
function getParkingEntryLabel(entry) {
  const direction = getParkingDirectionLabel(entry);
  const state = getParkingStateLabel(entry);
  return [direction, state].filter(Boolean).join(" \xB7 ");
}
function getParkingSourceBadge(entry) {
  if (!entry || typeof entry !== "object") return "badge-secondary";
  const state = canonicalState(entry);
  if (!state) return entry.source ? "badge-warning" : "badge-secondary";
  if (state === "applied") return "badge-success";
  if (state === "rejected" || state === "expired") return "badge-danger";
  return "badge-warning";
}
var CHANGE_STATE_LABELS = Object.freeze({
  draft: "Borrador en el espacio de trabajo",
  parked: "En la cola del custodio, pendiente de decisi\xF3n",
  approved: "Aprobado por la autoridad; esperando aplicaci\xF3n al \xE1rbol can\xF3nico",
  applied: "En el \xE1rbol can\xF3nico del custodio",
  rejected: "Rechazado por la autoridad; el workspace conserva la copia",
  expired: "Retirado por la pol\xEDtica de retenci\xF3n sin decisi\xF3n"
});
var DELIVERY_QUALIFIER = "enviado";
var APPLYING_QUALIFIER = "en aplicaci\xF3n";
function canonicalState(entry) {
  if (!entry || typeof entry !== "object") return "";
  const raw = typeof entry.state === "string" ? entry.state : typeof entry.status === "string" ? entry.status : "";
  return Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, raw) ? raw : "";
}
function isDeliveryAck(entry) {
  return entry.status === 202 || entry.httpStatus === 202 || entry.state === "delivered" || entry.acked === true;
}
function isApplyingAck(entry) {
  if (canonicalState(entry) !== "applied") return false;
  const appliedAt = entry.applied_at ?? entry.appliedAt;
  const hasAppliedAt = appliedAt != null && String(appliedAt).trim() !== "";
  return hasAppliedAt || entry.appliedAck === true || entry.applying === true || entry.applied === true;
}
function getParkingStateLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  const state = canonicalState(entry);
  const acked = isDeliveryAck(entry);
  const effective = state || (acked ? "parked" : "");
  if (!effective) return "";
  const label = CHANGE_STATE_LABELS[effective];
  let result = label;
  if (effective === "applied" && isApplyingAck(entry)) result += ` \xB7 ${APPLYING_QUALIFIER}`;
  if (acked) result += ` \xB7 ${DELIVERY_QUALIFIER}`;
  return result;
}
function resolveAuthorLabel(change) {
  if (!change || typeof change !== "object") return "Colaborador";
  const pick = (v) => typeof v === "string" ? v.trim() : "";
  return pick(change.author_display_name) || pick(change.author_did) || "Colaborador";
}
function membershipPendingSummary(pendingMemberships, parkingRows, approvedDIDs) {
  const list = Array.isArray(pendingMemberships) ? pendingMemberships : [];
  const approved = new Set((Array.isArray(approvedDIDs) ? approvedDIDs : []).map((d) => normalizeDidKey(String(d))));
  const norm = (v) => normalizeDidKey(typeof v === "string" ? v : "");
  const recompute = Array.isArray(parkingRows);
  const parked = recompute ? parkingRows.filter(Boolean) : [];
  const result = [];
  for (const entry of list) {
    if (!entry || typeof entry !== "object") continue;
    const did = typeof entry.did === "string" ? entry.did : "";
    const key = norm(did);
    if (!key || approved.has(key)) continue;
    let count = Number(entry.pending_count);
    let changeIds = Array.isArray(entry.change_ids) ? entry.change_ids : [];
    if (recompute) {
      const ids = parked.filter((p) => norm(p.author_did || p.authorDID || "") === key).map((p) => p.change_id ?? p.id ?? p.ChangeID).filter((v) => v != null);
      count = ids.length;
      changeIds = ids;
    }
    if (!Number.isFinite(count) || count <= 0) {
      count = Number(entry.pending_count) || 0;
    }
    if (count <= 0 && changeIds.length === 0) continue;
    result.push({
      did,
      count: count || changeIds.length,
      changeIds,
      label: `${count || changeIds.length} cambios pendientes`.replace(/^1 cambios/, "1 cambio")
    });
  }
  return result;
}
function normalizeDidKey(s) {
  const t = (s || "").trim();
  const m = t.match(/^did_ed25519_(.*)$/i);
  return (m ? "did:ed25519:" + m[1] : t).toLowerCase();
}
function membershipPendingLinkHtml(summary, escapeHtmlFn) {
  const esc = escapeHtmlFn || ((s) => String(s));
  if (!summary || typeof summary !== "object" || !(summary.count > 0)) return "";
  const label = `${summary.count} cambio${summary.count === 1 ? "" : "s"} pendiente${summary.count === 1 ? "" : "s"}`;
  const did = typeof summary.did === "string" ? summary.did : "";
  const title = did ? `Ver membres\xEDa pendiente para ${did}` : "Ver membres\xEDa pendiente";
  return `<a href="#" class="membership-pending-link" data-did="${esc(did)}" title="${esc(title)}">${esc(label)}</a>`;
}
var CAPACITY_WARNING_TEXT = "Sin capacidad: la autoridad elige destino.";
function getCapacityWarningText(info) {
  if (!info || typeof info !== "object") return "";
  if (info.capacity_warning === true || info.can_host === false) return CAPACITY_WARNING_TEXT;
  return "";
}
function renderCapacityWarning(info, escapeFn) {
  const text = getCapacityWarningText(info);
  if (!text) return "";
  const esc = typeof escapeFn === "function" ? escapeFn : escapeHtml;
  const rawDetail = info && typeof info.message === "string" ? info.message.trim() : "";
  const detail = rawDetail ? `<span class="capacity-warning-detail">${esc(rawDetail)}</span>` : "";
  return `<div class="capacity-warning" role="status" data-capacity-warning="true">${esc(text)}${detail}</div>`;
}
function renderCancelButton(entry) {
  if (!entry || !isCancellableParkingEntry(entry.source, entry.state)) {
    return "";
  }
  const id = escapeHtml(String(entry.raw_id ?? entry.id ?? ""));
  const source = escapeHtml(String(entry.source ?? ""));
  const stage = escapeHtml(String(entry.source ?? ""));
  return `<button class="btn btn-danger btn-sm parking-cancel-btn" data-id="${id}" data-source="${source}" data-stage="${stage}" title="Cancelar este envio">Cancelar</button>`;
}
var WORKSPACE_COPY_LABELS = Object.freeze({
  copy: "Copia",
  pending: "Pendiente de decisi\xF3n de la autoridad",
  sent: "enviado",
  applied: "aplicado"
});
function isWorkspaceCopia(entry) {
  if (!entry || typeof entry !== "object") return false;
  return entry.rejected === true || entry.state === "rejected" || entry.decision === "cancel" || entry.decision === "rejected";
}
function getWorkspaceCopyLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  if (isWorkspaceCopia(entry)) return WORKSPACE_COPY_LABELS.copy;
  if (entry.state === "applied") return WORKSPACE_COPY_LABELS.applied;
  if (entry.state === "delivered" || entry.acked === true) return WORKSPACE_COPY_LABELS.sent;
  return WORKSPACE_COPY_LABELS.pending;
}
function renderWorkspaceCopiaRow(entry, escapeFn, projectId) {
  if (!isWorkspaceCopia(entry)) return "";
  const esc = typeof escapeFn === "function" ? escapeFn : escapeHtml;
  const id = esc(String(entry.raw_id ?? entry.id ?? ""));
  const path = esc(String(entry.path ?? entry.original_path ?? ""));
  const label = esc(getWorkspaceCopyLabel(entry));
  const pid = esc(String(projectId ?? entry.project_id ?? ""));
  return `<tr class="copia-row" data-id="${id}" data-path="${path}" data-source="workspace"><td>${path}</td><td><span class="badge badge-secondary">${label}</span></td><td><button class="btn btn-secondary btn-sm copia-resend-btn" data-action="transfer-copia-resend" data-id="${id}" data-path="${path}" data-project-id="${pid}" title="Reenviar como cambio nuevo">Reenviar como cambio nuevo</button></td></tr>`;
}

// web/static/features/sync/alerts-view.js
function activityActionLabel(action) {
  const labels = {
    upload: "subi\xF3 archivos en",
    delete: "elimin\xF3",
    mkdir: "cre\xF3 carpeta en",
    move: "movi\xF3",
    download: "descarg\xF3 de",
    sync_push_started: "empez\xF3 a enviar cambios en",
    sync_push_received: "recibi\xF3 cambios en",
    sync_push_failed: "no pudo enviar cambios en",
    sync_pull_started: "empez\xF3 a actualizar",
    sync_pull_received: "sirvi\xF3 cambios de",
    sync_pull_failed: "no pudo actualizar",
    sync_push_skipped: "omiti\xF3 un cambio excluido en",
    auto_sync_applied: "aplic\xF3 autom\xE1ticamente (auto-sync) en",
    changes_published: "public\xF3 nuevos cambios en",
    sync_completed: "complet\xF3 la sincronizaci\xF3n de",
    exclusion_created: "rechaz\xF3 definitivamente en",
    exclusion_reverted: "reintegr\xF3 en",
    permanent_refusal: "rechaz\xF3 definitivamente en revisi\xF3n",
    accepted: "acept\xF3 un cambio en",
    rejected: "rechaz\xF3 un cambio en",
    // 24.6-02 membership resolution trace
    membership_included: "incluy\xF3 a un miembro en",
    membership_excluded: "no incluy\xF3 a un miembro en"
  };
  return labels[action] || String(action || "actividad");
}
function activityActorName(activity) {
  const a = activity || {};
  return String(a.display_name || a.username || "alguien");
}
function activityTime(iso) {
  const t = new Date(iso);
  if (Number.isNaN(t.getTime())) return "\u2014";
  return t.toLocaleTimeString("es-ES");
}
function activityAlertHtml(activity) {
  const a = activity || {};
  const actor = escapeText(activityActorName(a));
  const action = escapeText(activityActionLabel(a.action));
  const path = a.path ? " " + escapeText(String(a.path)) : "";
  const when = escapeText(activityTime(a.created_at));
  const cls = a.is_new ? "activity-item activity-item-new" : "activity-item";
  return `<div class="${cls}" data-activity-id="${escapeAttr(String(a.id || 0))}"><div class="activity-body"><div class="activity-text">${actor} ${action}${path}</div><div class="activity-meta">${when}</div></div></div>`;
}
function expiredParkingAlertHtml(entry) {
  const e = entry || {};
  const label = escapeText(getParkingStateLabel(e) || "Retirado por la pol\xEDtica de retenci\xF3n sin decisi\xF3n");
  const target = e.target_path || e.path || e.name || "";
  const targetHtml = target ? " " + escapeText(String(target)) : "";
  const when = escapeText(activityTime(e.created_at));
  return `<div class="activity-item" data-expired-parking="true"><div class="activity-body"><div class="activity-text">${label}${targetHtml}</div><div class="activity-meta">${when}</div></div></div>`;
}
function membershipNoticeHtml(summary) {
  const s = summary || {};
  const count = Number(s.count ?? s.pending_count) || 0;
  if (count <= 0) return "";
  const label = count === 1 ? `${count} cambio pendiente` : `${count} cambios pendientes`;
  const nombre = typeof s.nombre === "string" ? s.nombre.trim() : "";
  const did = typeof s.did === "string" ? s.did : "";
  const who = nombre ? ` para ${escapeText(nombre)}` : did ? " para Contacto desconocido" : "";
  return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(label)}${who}</div></div></div>`;
}
function memberAddedHtml(memberName) {
  const nombre = typeof memberName === "string" ? memberName.trim() : "";
  if (!nombre) return "";
  return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(nombre)} se ha unido a tu proyecto</div></div></div>`;
}
function alertsPageInfoLabel(visible, total) {
  const v = Number(visible) || 0;
  const t = Number(total) || 0;
  return v === t ? `${v} alerta(s) reciente(s)` : `${v} de ${t} alerta(s) reciente(s)`;
}
var VIDEO_EXTENSIONS = /* @__PURE__ */ new Set([
  "mp4",
  "mov",
  "mkv",
  "avi",
  "mxf",
  "wmv",
  "flv",
  "webm",
  "m4v",
  "ts",
  "mts",
  "m2ts",
  "3gp",
  "ogv",
  "mpg",
  "mpeg"
]);
var LARGE_FILE_BYTES = 512 * 1024 * 1024;
function isLargeVideoChange(change) {
  const c = change || {};
  const path = String(c.path || c.target_path || "");
  const dot = path.lastIndexOf(".");
  if (dot < 0 || dot === path.length - 1) return false;
  if (!VIDEO_EXTENSIONS.has(path.slice(dot + 1).toLowerCase())) return false;
  const size = Number(c.size);
  return !Number.isFinite(size) || size <= 0 || size >= LARGE_FILE_BYTES;
}
function videoInclusionNoteHtml(change) {
  if (!isLargeVideoChange(change)) return "";
  return '<p class="scd-note" data-video-inclusion="true">V\xEDdeo grande: sin vista previa en la app. Si lo aceptas, el cambio se incluir\xE1 en el proyecto; \xE1brelo con la aplicaci\xF3n del sistema para decidir.</p>';
}
function alertsEmptyHtml(scoped, firstPage) {
  if (scoped) {
    return '<div class="empty-state"><span>Sin actividad de este contacto</span><span class="text-secondary text-xs">La actividad aparecer\xE1 aqu\xED cuando comparta o sincronice cambios.</span></div>';
  }
  if (!firstPage) {
    return '<div class="empty-state"><span>No hay m\xE1s alertas</span></div>';
  }
  return '<div class="empty-state"><span>No hay alertas</span><span class="text-secondary text-xs">Cuando haya actividad en tus proyectos, aparecer\xE1n aqu\xED.</span></div>';
}

// web/static/features/sync/changes.js
var UI_PREFIX = ["sent", "enciador"].join("") + "-";
var matrix = signal(null);
var isLoading = signal(false);
var error = signal(null);
var activeFilter = signal("all");
var selectedChanges = signal(/* @__PURE__ */ new Set());
var rwCollaborators = signal([]);
var selectedChange = signal(null);
var capabilities = signal(null);
var ACTION_CAPABILITIES = {};
var NON_EXECUTABLE_ACTIONS = /* @__PURE__ */ new Set(["cancel"]);
var UNCONFIRMED_STATE_TEXT = "Pendiente de decisi\xF3n de la autoridad";
function statusLabel(change) {
  if (!change || typeof change !== "object") return "";
  const raw = typeof change.status === "string" ? change.status : "";
  if (Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, raw)) {
    return CHANGE_STATE_LABELS[raw];
  }
  return getParkingStateLabel(change) || UNCONFIRMED_STATE_TEXT;
}
function rejectionReasonLabel(change) {
  if (!change || typeof change !== "object") return "";
  if (typeof change.status !== "string" || change.status !== "rejected") return "";
  const reason = typeof change.rejection_reason === "string" ? change.rejection_reason.trim() : "";
  if (!reason) return "";
  return `Motivo del rechazo: ${escapeHtml(reason)}`;
}
function allowedRowActions(change) {
  const cap = capabilities() || {};
  const raw = change && change.allowed_actions ? change.allowed_actions : [];
  return raw.filter((action) => {
    if (NON_EXECUTABLE_ACTIONS.has(action)) return false;
    const needed = ACTION_CAPABILITIES[action];
    return !needed || cap[needed] === true;
  });
}
function bulkActionLabel(action) {
  if (action === "save_copy") return "Guardar copia de todo";
  if (action === "accept" || action === "apply") return `${getActionLabel(action)} todos`;
  return `${getActionLabel(action)} todo`;
}
function isOpenableChange(change) {
  if (!change || change.type === "transfer_ownership") return false;
  const id = Number(change.change_id);
  if (!Number.isFinite(id) || id <= 0) return false;
  return Boolean(change.path || change.target_path);
}
function openExternalButtonHtml(change) {
  if (!isOpenableChange(change)) return "";
  const source = change.source === "incoming" ? "incoming" : "pending";
  return `<button class="action-btn ghost sm" data-open-external="${Number(change.change_id)}" data-open-external-source="${source}" title="Abrir con la aplicaci\xF3n del sistema">Abrir</button>`;
}
async function openChangeExternal(rawId, source = "pending") {
  const id = Number(rawId);
  if (!Number.isFinite(id) || id <= 0) {
    publishToast("error", "Cambio no v\xE1lido para abrir");
    return;
  }
  const src = source === "incoming" ? "incoming" : "pending";
  try {
    await api.post(`/sync/open-external?change_id=${encodeURIComponent(id)}&source=${encodeURIComponent(src)}`, {});
    publishToast("info", "Archivo abierto con la aplicaci\xF3n del sistema");
  } catch (err) {
    publishToast("error", err.data?.error || err.message || "No se pudo abrir el archivo");
  }
}
function showPreviewFallback(id) {
  openModal({
    title: "Vista previa no disponible",
    content: "<p>Este archivo no se puede previsualizar dentro de la aplicaci\xF3n. Puedes abrirlo con la aplicaci\xF3n del sistema.</p>",
    actions: [{
      label: "Abrir con la aplicaci\xF3n del sistema",
      variant: "primary",
      onClick: () => {
        void openChangeExternal(id);
      }
    }]
  });
}
async function previewChange(rawId) {
  const id = Number(rawId);
  if (!Number.isFinite(id) || id <= 0) {
    publishToast("error", "Cambio no v\xE1lido para previsualizar");
    return;
  }
  let response;
  try {
    response = await fetch(`/api/sync/preview?change_id=${encodeURIComponent(id)}`, { credentials: "same-origin" });
  } catch (err) {
    publishToast("error", err?.message || "No se pudo cargar la vista previa");
    return;
  }
  if (response.status === 415) {
    showPreviewFallback(id);
    return;
  }
  if (!response.ok) {
    let message = `No se pudo cargar la vista previa (HTTP ${response.status})`;
    try {
      const text = await response.text();
      if (text) {
        const parsed = JSON.parse(text);
        if (parsed && parsed.error) message = parsed.error;
      }
    } catch {
    }
    publishToast("error", message);
    return;
  }
  const contentType = response.headers?.get?.("content-type") || "";
  const isText = contentType.startsWith("text/");
  const isImage = contentType.startsWith("image/");
  const isPdf = contentType.includes("pdf");
  if (!isText && !isImage && !isPdf) {
    showPreviewFallback(id);
    return;
  }
  let blob;
  try {
    blob = await response.blob();
  } catch {
    publishToast("error", "No se pudo leer la vista previa");
    return;
  }
  const body = document.createElement("div");
  body.className = "change-preview-body";
  let objectUrl = "";
  if (isText) {
    const pre = document.createElement("pre");
    pre.className = "change-preview-text";
    pre.textContent = typeof blob?.text === "function" ? await blob.text() : "";
    body.appendChild(pre);
  } else {
    if (typeof URL !== "undefined" && typeof URL.createObjectURL === "function") {
      objectUrl = URL.createObjectURL(blob);
    }
    const element = document.createElement(isPdf ? "iframe" : "img");
    element.className = isPdf ? "change-preview-pdf" : "change-preview-image";
    element.setAttribute("src", objectUrl);
    if (isPdf) element.setAttribute("title", "Vista previa del archivo");
    else element.setAttribute("alt", "Vista previa del archivo");
    body.appendChild(element);
  }
  openModal({
    title: "Vista previa del cambio",
    content: body,
    size: "lg",
    onClose: objectUrl && typeof URL.revokeObjectURL === "function" ? () => URL.revokeObjectURL(objectUrl) : void 0
  });
}
var currentProjectId = null;
var currentRole = null;
var currentGlobalProjectId = null;
var VIRTUAL_CROWN_CHANGE_ID = -1;
function changeKey(change) {
  return `${change.change_id}|${change.source || "pending"}`;
}
var crownOnDemand = false;
var eventSubs = [];
var incomingWatchTimer = null;
var incomingWatchSnapshot = null;
function startIncomingWatch(remoteProjectId) {
  stopIncomingWatch();
  if (!remoteProjectId) return;
  incomingWatchTimer = setInterval(async () => {
    try {
      const rows = await remoteProjectsApi.incoming(remoteProjectId);
      const list = rows && rows.changes || (Array.isArray(rows) ? rows : []);
      const snapshot = {};
      for (const c of list) snapshot[c.id] = { status: c.status, received_at: c.received_at };
      if (incomingWatchSnapshot !== null) {
        let changed = false;
        for (const c of list) {
          const prev = incomingWatchSnapshot[c.id];
          if (!prev || prev.status !== c.status || prev.received_at !== c.received_at) {
            changed = true;
            break;
          }
        }
        if (!changed) {
          for (const id of Object.keys(incomingWatchSnapshot)) {
            if (!list.some((c) => c.id == id)) {
              changed = true;
              break;
            }
          }
        }
        if (changed) {
          emitIncomingChanges(remoteProjectId, list);
        }
      }
      incomingWatchSnapshot = snapshot;
    } catch (e) {
    }
  }, 8e3);
}
function stopIncomingWatch() {
  if (incomingWatchTimer) {
    clearInterval(incomingWatchTimer);
    incomingWatchTimer = null;
  }
  incomingWatchSnapshot = null;
}
async function initChanges(projectId, role, globalProjectId) {
  eventSubs.forEach((sub) => {
    if (sub && typeof sub.unsubscribe === "function") sub.unsubscribe();
  });
  eventSubs.length = 0;
  stopIncomingWatch();
  matrix.set(null);
  capabilities.set(null);
  error.set(null);
  activeFilter.set("all");
  selectedChanges.set(/* @__PURE__ */ new Set());
  selectedChange.set(null);
  rwCollaborators.set([]);
  currentProjectId = projectId;
  currentRole = role;
  currentGlobalProjectId = globalProjectId ? String(globalProjectId) : null;
  crownOnDemand = false;
  await loadMatrix(projectId, role, currentGlobalProjectId);
  if (role === "owner") {
    await loadRwCollaborators(projectId);
  }
  await render();
  if (role === "collaborator") startIncomingWatch(projectId);
  eventSubs.push(events.on(EventType.SYNC_INCOMING_CHANGES, async () => {
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    await render();
  }));
  eventSubs.push(events.on(EventType.SYNC_COMPLETE, async () => {
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    await render();
  }));
  eventSubs.push(events.on(EventType.PROJECT_OWNERSHIP_TRANSFERRED, async () => {
    rwCollaborators.set([]);
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    await loadRwCollaborators(currentProjectId);
    render();
  }));
}
async function loadRwCollaborators(projectId) {
  const targetProjectId = projectId || currentProjectId;
  if (!targetProjectId) return;
  try {
    const members = await projectsApi.members.list(targetProjectId);
    const selfUsername = matrix()?.user_id || "";
    const ownerId = members.find((o) => o.access === "owner")?.user_id;
    const rw = members.filter((m) => m.access === "rw" && m.user_id !== ownerId && (!selfUsername || m.username !== selfUsername)).map((m) => ({
      user_id: m.user_id,
      display_name: m.display_name || m.username,
      username: m.username
    }));
    rwCollaborators.set(rw);
  } catch (err) {
    console.error("Failed to load rw collaborators:", err);
    rwCollaborators.set([]);
  }
}
function requestCrownTransfer() {
  crownOnDemand = true;
  setActiveFilter("corona");
  if (matrix()) render();
}
function closeChangesFromReceiver() {
  document.dispatchEvent(new CustomEvent("espejo:close-changes"));
  const modal = document.getElementById("changes-modal");
  if (modal && modal.classList.contains("active")) {
    modal.classList.remove("active");
    destroy();
  }
}
function openChangesFromDetail(detail) {
  const projectId = Number(detail && detail.projectId);
  if (!Number.isFinite(projectId) || projectId <= 0) return;
  const modal = document.getElementById("changes-modal");
  if (!modal) return;
  const content = modal.querySelector(".modal-content");
  const trigger = document.activeElement;
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  const role = detail && detail.role === "owner" ? "owner" : "collaborator";
  const roleEl = document.getElementById("changes-modal-role");
  if (roleEl) {
    roleEl.textContent = role === "owner" ? "Propietario" : "Colaborador";
    roleEl.dataset.role = role;
  }
  if (!modal.dataset.backdropBound) {
    modal.addEventListener("click", (e) => {
      if (e.target === modal) closeChangesFromReceiver();
    });
    modal.dataset.backdropBound = "1";
  }
  if (!modal.dataset.escBound) {
    modal.addEventListener("keydown", (e) => {
      if (e.key === "Escape") closeChangesFromReceiver();
    });
    modal.dataset.escBound = "1";
  }
  modal.classList.add("active");
  trapFocus(modal);
  initChanges(projectId, role, detail && detail.globalProjectId).catch((err) => {
    console.error("changes panel open failed:", err);
    publishToast("error", "Error: Panel de Cambios no disponible");
  });
}
if (typeof document !== "undefined") {
  document.addEventListener("espejo:open-changes", (ev) => {
    openChangesFromDetail(ev && ev.detail);
  });
  document.addEventListener("espejo:crown-transfer", () => {
    requestCrownTransfer();
  });
  document.addEventListener("espejo:destroy-changes", () => {
    destroy();
  });
  document.addEventListener("espejo:capabilities-request", (ev) => {
    if (ev && ev.detail) ev.detail.capabilities = capabilities();
  });
  document.addEventListener("espejo:reload-changes", (ev) => {
    const detail = ev && ev.detail || {};
    const projectId = Number(detail.projectId);
    if (!Number.isFinite(projectId) || projectId <= 0) return;
    initChanges(projectId, detail.role === "owner" ? "owner" : "collaborator", detail.globalProjectId).catch(() => {
    });
  });
}
function panelContainer() {
  return document.getElementById("changes-container");
}
function createChangeRowHtml(change, isOwner) {
  const statusClass = getRowStatusClass(change.status);
  const typeIcon = getTypeIcon(change.type);
  const conflictBadge = change.conflict ? '<span class="change-conflict-badge">\u26A0 Conflicto</span>' : "";
  const crownBadge = change.type === "transfer_ownership" ? '<span class="change-corona-badge">\u{1F451} Corona</span>' : "";
  const sizeStr = formatFileSize(change.size);
  const rowClass = change.conflict ? "conflict" : change.type === "transfer_ownership" ? "corona" : "";
  const actionButtons = allowedRowActions(change).map((action) => {
    const label = getActionLabel(action);
    const variant = getActionVariant(action);
    return `<button class="action-btn ${variant} sm" data-action="${action}" data-change-key="${changeKey(change)}">${label}</button>`;
  }).join(" ");
  let ownerCol = `<td class="col-owner">${change.owner_display_name || "Propietario"}</td>`;
  let youCol = `<td class="col-you">T\xFA</td>`;
  if (isOwner) {
    ownerCol = `<td class="col-owner">${change.owner_display_name || "T\xFA"}</td>`;
    youCol = `<td class="col-you">${escapeHtml(resolveAuthorLabel(change))}</td>`;
  }
  const isSelected = selectedChanges().has(changeKey(change));
  const detailsOpenClass = isDetailsOpen(change) ? " details-open" : "";
  return `
		<tr data-change-key="${changeKey(change)}" class="${UI_PREFIX}row ${rowClass}${detailsOpenClass}">
			<td><input type="checkbox" class="change-checkbox" value="${changeKey(change)}"${isSelected ? " checked" : ""}></td>
			<td class="col-change">
				<div class="change-info">
					<span class="change-icon">${typeIcon}</span>
					<div class="change-details">
						<div class="change-path">${escapeHtml(change.path)}</div>
						<div class="change-meta">
							${sizeStr ? `<span class="change-size">${sizeStr}</span>` : ""}
							${conflictBadge}
							${crownBadge}
							${openExternalButtonHtml(change)}
						</div>
					</div>
				</div>
			</td>
			${ownerCol}
			${youCol}
			<td>
				<span class="owner-action ${statusClass}">${escapeHtml(statusLabel(change))}</span>
				${change.status === "rejected" ? `<div class="rejection-reason">${rejectionReasonLabel(change)}</div>` : ""}
			</td>
			<td class="action-cell">${actionButtons}</td>
		</tr>
	`;
}
function createCrownRowHtml(collaborators) {
  const optionsHtml = collaborators.map(
    (c) => `<option value="${c.user_id}">${escapeHtml(c.display_name)} (${escapeHtml(c.username)})</option>`
  ).join("");
  return `
		<tr class="${UI_PREFIX}row crown-row" data-crown-row="true">
			<td></td>
			<td class="col-change">
				<div class="change-info">
					<span class="change-icon">\u{1F451}</span>
					<div class="change-details">
						<div class="change-path">Transferir propiedad del proyecto</div>
						<div class="change-meta">
							<span class="change-corona-badge">\u{1F451} Corona</span>
						</div>
					</div>
				</div>
			</td>
			<td class="col-owner">T\xFA (Propietario actual)</td>
			<td class="col-you">
				<select class="crown-target-select" aria-label="Seleccionar nuevo propietario">
					<option value="">-- Seleccionar colaborador --</option>
					${optionsHtml}
				</select>
			</td>
			<td><span class="owner-action offered">Ofrecida</span></td>
			<td class="action-cell">
				<button class="action-btn primary sm crown-transfer-btn" data-action="transfer_ownership" disabled>Entregar corona</button>
			</td>
		</tr>
	`;
}
function render() {
  if (!currentProjectId || !currentRole) return;
  const container = panelContainer();
  if (!container) {
    console.warn("changes-container not found");
    return;
  }
  const m = matrix();
  const loading = isLoading();
  const err = error();
  const collaborators = rwCollaborators();
  const isOwner = currentRole === "owner";
  const showCrownRow = crownOnDemand && isOwner && collaborators.length > 0;
  if (loading && !m) {
    container.innerHTML = `<div class="${UI_PREFIX}loading"><div class="spinner"></div></div>`;
    return;
  }
  if (err) {
    container.innerHTML = `<div class="${UI_PREFIX}error"><h3>Error</h3><p>${escapeHtml(err)}</p></div>`;
    return;
  }
  if (!m) {
    container.innerHTML = `<div class="${UI_PREFIX}empty"><div class="${UI_PREFIX}empty-icon">\u2696\uFE0F</div><h3>Sin cambios</h3><p>No hay cambios pendientes en este proyecto</p></div>`;
    return;
  }
  const filteredChanges = getFilteredChanges()();
  const filterTabs = `
		<div class="${UI_PREFIX}filters" role="tablist">
			<button class="filter-btn ${activeFilter() === "all" ? "active" : ""}" data-filter="all" role="tab">
				Todos <span class="count">${panelChanges().length}</span>
			</button>
			<button class="filter-btn ${activeFilter() === "conflicts" ? "active" : ""}" data-filter="conflicts" role="tab">
				Conflictos <span class="count">${getConflictCount()()}</span>
			</button>
			<button class="filter-btn ${activeFilter() === "pending" ? "active" : ""}" data-filter="pending" role="tab">
				Pendientes <span class="count">${getPendingCount()()}</span>
			</button>
			<button class="filter-btn ${activeFilter() === "history" ? "active" : ""}" data-filter="history" role="tab">
				Historial
			</button>
			<button class="filter-btn ${activeFilter() === "corona" ? "active" : ""}" data-filter="corona" role="tab">
				Corona <span class="count">${getCoronaCount()()}</span>
			</button>
		</div>
	`;
  const selectedKeys = selectedChanges();
  const selectedAllowed = (m.changes || []).filter((c) => selectedKeys.has(changeKey(c))).flatMap((c) => allowedRowActions(c));
  const applyAllAction = selectedAllowed.find((a) => a === "accept" || a === "apply");
  const rejectAllAction = selectedAllowed.find((a) => a === "reject" || a === "save_copy");
  const bulkActions = selectedKeys.size > 0 && (applyAllAction || rejectAllAction) ? `
		<div class="${UI_PREFIX}bulk-actions" style="display: flex;">
			<span class="bulk-count">${selectedKeys.size} seleccionados</span>
			<button class="action-btn secondary sm" data-bulk-action="select-all">Seleccionar todo</button>
			${applyAllAction ? `<button class="action-btn primary sm" data-bulk-action="apply-all">${bulkActionLabel(applyAllAction)}</button>` : ""}
			${rejectAllAction ? `<button class="action-btn secondary sm" data-bulk-action="x-to-all">${bulkActionLabel(rejectAllAction)}</button>` : ""}
			<button class="action-btn secondary sm" data-bulk-action="clear">Limpiar</button>
		</div>` : "";
  const tableRows = filteredChanges.map((change) => createChangeRowHtml(change, isOwner)).join("");
  const crownRowHtml = showCrownRow ? createCrownRowHtml(collaborators) : "";
  const tableHtml = `
		<div class="${UI_PREFIX}toolbar">
			${filterTabs}
		</div>
		${bulkActions}
		<div class="${UI_PREFIX}table-container">
			<table class="${UI_PREFIX}table">
				<thead>
					<tr>
						<th><input type="checkbox" id="select-all-changes"></th>
						<th>Archivo</th>
						<th class="col-owner">Propietario</th>
						<th class="col-you">T\xFA</th>
						<th>Estado</th>
						<th>Acciones</th>
					</tr>
				</thead>
				<tbody>
					${crownRowHtml}
					${tableRows || `<tr><td colspan="6" class="${UI_PREFIX}empty" style="display:flex;flex-direction:column;align-items:center;justify-content:center;padding:var(--space-12);"><div class="${UI_PREFIX}empty-icon">\u{1F4C4}</div><h3>Sin cambios</h3><p>No hay cambios para este filtro</p></td></tr>`}
				</tbody>
			</table>
		</div>
	`;
  const prevScrollTop = container.scrollTop;
  const prevTableScrollTop = container.querySelector(`.${UI_PREFIX}table-container`)?.scrollTop ?? 0;
  const prevActive = document.activeElement;
  const prevFocusSel = prevActive instanceof HTMLElement && container.contains(prevActive) ? prevActive.dataset.filter ? `.filter-btn[data-filter="${prevActive.dataset.filter}"]` : prevActive.dataset.changeKey !== void 0 ? `.action-btn[data-change-key="${prevActive.dataset.changeKey}"]` : null : null;
  container.innerHTML = `<div class="${UI_PREFIX}stack">${tableHtml}</div>`;
  const detail = getSelectedChangeForRender();
  if (detail) {
    const stack = container.querySelector(`.${UI_PREFIX}stack`);
    if (stack) stack.insertAdjacentHTML("beforeend", renderChangeDetailsHtml(detail));
  }
  attachEventListeners(container);
  container.scrollTop = prevScrollTop;
  const tableEl = container.querySelector(`.${UI_PREFIX}table-container`);
  if (tableEl) tableEl.scrollTop = prevTableScrollTop;
  if (prevFocusSel) {
    const restored = container.querySelector(prevFocusSel);
    if (restored) restored.focus();
  }
}
function attachEventListeners(container) {
  container.querySelectorAll(".filter-btn").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      const target = e.currentTarget;
      const filter = target.dataset.filter;
      setActiveFilter(filter);
      render();
    });
  });
  const selectAll = container.querySelector("#select-all-changes");
  if (selectAll) {
    selectAll.addEventListener("change", (e) => {
      const target = e.target;
      if (target.checked) {
        selectAllVisible();
      } else {
        clearSelection();
      }
      render();
    });
  }
  container.querySelectorAll(".change-checkbox").forEach((checkbox) => {
    checkbox.addEventListener("change", (e) => {
      toggleChangeSelection(e.target.value);
      render();
    });
  });
  const crownSelect = container.querySelector(".crown-target-select");
  const crownTransferBtn = container.querySelector(".crown-transfer-btn");
  if (crownSelect && crownTransferBtn) {
    crownSelect.addEventListener("change", () => {
      crownTransferBtn.disabled = !crownSelect.value;
    });
    crownTransferBtn.addEventListener("click", async () => {
      const targetUserId = crownSelect.value;
      if (!targetUserId) return;
      const targetOption = crownSelect.options[crownSelect.selectedIndex];
      const targetDisplayName = targetOption.text.split(" (")[0];
      const confirmed = await confirmDangerous({
        title: "Transferir la corona",
        message: `\xBFTransferir la corona a ${targetDisplayName}?`,
        step2Message: "PERDER\xC1S CONTROL TOTAL del proyecto. \xBFConfirmar?",
        confirmLabel: "S\xED, transferir",
        cancelLabel: "Cancelar"
      });
      if (confirmed) {
        await executeCrownTransfer(targetUserId, targetDisplayName);
      }
    });
  }
  container.querySelectorAll("[data-action]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      const target = e.currentTarget;
      const action = target.dataset.action;
      const key = target.dataset.changeKey;
      const change = matrix()?.changes.find((c) => changeKey(c) === key);
      if (change) {
        await executeAction(change, action);
      } else {
        publishToast("error", `Fila ${key ? key : "desconocida"} ya no est\xE1 en la matriz; recarga los cambios`);
      }
    });
  });
  container.querySelectorAll("[data-open-external]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      await openChangeExternal(btn.dataset.openExternal, btn.dataset.openExternalSource);
    });
  });
  container.querySelectorAll("[data-bulk-action]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      const target = e.currentTarget;
      const bulkAction = target.dataset.bulkAction;
      switch (bulkAction) {
        case "select-all":
          selectAllVisible();
          render();
          break;
        case "apply-default":
          const selectedDefault = Array.from(selectedChanges());
          for (const key of selectedDefault) {
            const change = matrix()?.changes.find((c) => changeKey(c) === key);
            if (change) {
              const defaultAction = allowedRowActions(change).find((a) => a === change.default_action);
              if (defaultAction) await executeAction(change, defaultAction);
            }
          }
          break;
        case "apply-all":
          const selectedApply = Array.from(selectedChanges());
          for (const key of selectedApply) {
            const change = matrix()?.changes.find((c) => changeKey(c) === key);
            if (change) {
              const applyAction = allowedRowActions(change).find((a) => a === "accept" || a === "apply");
              if (applyAction) await executeAction(change, applyAction);
            }
          }
          break;
        case "x-to-all":
        case "save-copy-all":
          const selectedX = Array.from(selectedChanges());
          for (const key of selectedX) {
            const change = matrix()?.changes.find((c) => changeKey(c) === key);
            if (change) {
              const xAction = allowedRowActions(change).find((a) => a === "reject" || a === "save_copy");
              if (xAction) await executeAction(change, xAction);
            }
          }
          break;
        case "clear":
          clearSelection();
          render();
          break;
      }
    });
  });
  container.querySelectorAll("tbody tr[data-change-key]").forEach((row) => {
    row.addEventListener("click", (e) => {
      if (e.target.tagName === "BUTTON" || e.target.tagName === "INPUT") return;
      const [rawId, rawSource] = row.dataset.changeKey.split("|");
      const change = matrix()?.changes.find((c) => String(c.change_id) === rawId && (c.source || "pending") === rawSource);
      if (change) {
        showChangeDetails(change);
      }
    });
  });
  container.querySelectorAll("[data-close-details]").forEach((btn) => {
    btn.addEventListener("click", () => {
      selectedChange.set(null);
      render();
    });
  });
  const tableContainer = container.querySelector(`.${UI_PREFIX}table-container`);
  if (tableContainer) {
    tableContainer.addEventListener("wheel", (e) => {
      tableContainer.scrollTop += e.deltaY;
      e.preventDefault();
    }, { passive: false });
  }
}
function showChangeDetails(change) {
  if (selectedChange() && changeKey(selectedChange()) === changeKey(change)) {
    selectedChange.set(null);
  } else {
    selectedChange.set(change);
  }
  render();
}
function isDetailsOpen(change) {
  return selectedChange() && changeKey(selectedChange()) === changeKey(change);
}
function getSelectedChangeForRender() {
  const sel = selectedChange();
  if (!sel) return null;
  const m = matrix();
  if (!m) return null;
  const live = m.changes.find((c) => changeKey(c) === changeKey(sel));
  if (!live) {
    selectedChange.set(null);
    return null;
  }
  return live;
}
function renderChangeDetailsHtml(change) {
  const isOwner = currentRole === "owner";
  const typeNames = {
    upload: "Subida",
    delete: "Eliminaci\xF3n",
    modify: "Modificaci\xF3n",
    transfer_ownership: "Transferencia de propiedad"
  };
  const consequenceText = {
    accept: "El cambio se aplica al proyecto; el otro lado lo recibe en su pr\xF3xima sincronizaci\xF3n.",
    reject: "El cambio se descarta: no se aplica y sale de la cola.",
    keep_both: "Se conservan las dos versiones sin sobrescribir ninguna.",
    overwrite: "La versi\xF3n existente se reemplaza por la entrante.",
    restore: "Se vuelve a la versi\xF3n anterior a este cambio.",
    forced: "El cambio se aplica sin esperar a la pr\xF3xima sincronizaci\xF3n."
  };
  const allowedActions = allowedRowActions(change);
  const consequences = allowedActions.length > 0 ? allowedActions.map(
    (action) => `<li><strong>${getActionLabel(action)}:</strong> ${consequenceText[action] || `Ejecuta "${getActionLabel(action)}" sobre este cambio.`}</li>`
  ).join("") : "<li>Este cambio no tiene acciones disponibles desde tu lado.</li>";
  const actionButtons = allowedActions.map(
    (action) => `<button class="action-btn ${getActionVariant(action)} sm" data-action="${action}" data-change-key="${changeKey(change)}">${getActionLabel(action)}</button>`
  ).join(" ");
  const sizeStr = formatFileSize(change.size);
  const badges = [
    change.conflict ? '<span class="change-conflict-badge">\u26A0 Conflicto</span>' : "",
    change.type === "transfer_ownership" ? '<span class="change-corona-badge">\u{1F451} Corona</span>' : "",
    sizeStr ? `<span class="change-size">${sizeStr}</span>` : ""
  ].join("");
  let decisionNote = "Como colaborador, el propietario decidir\xE1 sobre este cambio; tu acci\xF3n queda registrada y la decisi\xF3n final es suya.";
  if (isOwner) {
    decisionNote = "Como propietario decides sobre la cola de revisi\xF3n: la acci\xF3n se aplica y el colaborador la recibe al sincronizar.";
  }
  return `
		<div class="${UI_PREFIX}change-details" data-change-details="true" data-change-key="${changeKey(change)}">
			<div class="scd-header">
				<span class="scd-type-icon">${getTypeIcon(change.type)}</span>
				<div class="scd-heading">
					<div class="scd-title">${escapeHtml(typeNames[change.type] || change.type)}</div>
					<div class="scd-path">${escapeHtml(change.path)} ${openExternalButtonHtml(change)}</div>
					<div class="scd-meta">${badges}</div>
				</div>
				<button class="btn btn-secondary btn-sm" data-close-details="true" title="Cerrar detalle">\u2715</button>
			</div>
			<div class="scd-body">
				<p class="scd-note">${decisionNote}</p>
				${isOwner ? videoInclusionNoteHtml(change) : ""}
				<ul class="scd-consequences">${consequences}</ul>
				<div class="scd-actions">${actionButtons}</div>
			</div>
		</div>`;
}
async function loadMatrix(projectId, role, globalProjectId) {
  if (!projectId || !role) return;
  isLoading.set(true);
  error.set(null);
  try {
    const data = await syncApi.decisionMatrix(projectId, role, globalProjectId || void 0);
    matrix.set(data);
    capabilities.set({
      ...data && data.capabilities ? data.capabilities : {},
      project_id: data && data.project_id != null ? data.project_id : projectId,
      role: data && data.role ? data.role : role
    });
  } catch (err) {
    console.error("Failed to load decision matrix:", err);
    error.set(err.data?.error || "Error al cargar la matriz de decisiones");
  } finally {
    isLoading.set(false);
  }
}
function getMatrix() {
  return matrix;
}
function getIsLoading() {
  return isLoading;
}
function getError() {
  return error;
}
function getActiveFilter() {
  return activeFilter;
}
function setActiveFilter(filter) {
  activeFilter.set(filter);
}
function panelChanges() {
  const m = matrix();
  if (!m) return [];
  return m.changes;
}
function getFilteredChanges() {
  return computed(() => {
    const m = matrix();
    if (!m) return [];
    return panelChanges().filter((change) => {
      if (change.change_id === VIRTUAL_CROWN_CHANGE_ID && change.type === "transfer_ownership") {
        return false;
      }
      switch (activeFilter()) {
        case "conflicts":
          return change.conflict;
        case "pending":
          return change.status === "pending" && !change.conflict;
        case "history":
          return ["applied", "rejected", "expired"].includes(change.status);
        case "corona":
          return change.type === "transfer_ownership";
        default:
          return true;
      }
    });
  });
}
function getConflictCount() {
  return computed(() => panelChanges().filter((c) => c.conflict && c.status === "pending").length || 0);
}
function getPendingCount() {
  return computed(() => panelChanges().filter((c) => c.status === "pending" && !c.conflict).length || 0);
}
function getCoronaCount() {
  return computed(() => panelChanges().filter((c) => c.type === "transfer_ownership").length || 0);
}
function getSelectedChanges() {
  return selectedChanges;
}
function getCurrentRole() {
  return currentRole;
}
function getCurrentProjectId() {
  return currentProjectId;
}
function toggleChangeSelection(key) {
  const selected = new Set(selectedChanges());
  if (selected.has(key)) {
    selected.delete(key);
  } else {
    selected.add(key);
  }
  selectedChanges.set(selected);
}
function selectAllVisible() {
  const filtered = getFilteredChanges()();
  selectedChanges.set(new Set(filtered.map(changeKey)));
}
function clearSelection() {
  selectedChanges.set(/* @__PURE__ */ new Set());
}
async function executeAction(change, action) {
  if (!currentProjectId) {
    publishToast("error", "Sin proyecto activo");
    return;
  }
  if (NON_EXECUTABLE_ACTIONS.has(action)) {
    publishToast("info", "Sin cambios: la fila sigue pendiente");
    return;
  }
  let backendResult = null;
  try {
    if (change.conflict) {
      const resolution = action === "keep_both" || action === "save_copy" ? "mine" : action === "overwrite" || action === "accept" || action === "apply" ? "theirs" : action === "reject" ? "mine" : null;
      if (!resolution) {
        publishToast("error", `Acci\xF3n no soportada: ${action}`);
        return;
      }
      backendResult = await api.post("/sync/resolve", {
        project_id: currentProjectId,
        change_id: change.change_id,
        resolution
      });
    } else if (change.type === "transfer_ownership") {
      if (action === "accept") {
        backendResult = await projectsApi.transferOwnership(currentProjectId, change.new_owner_user_id);
      }
    } else {
      const route = routeIncomingOrPending(change);
      if (route === "incoming") {
        const decision = action === "reject" ? "reject" : "accept";
        const payload = {
          id: change.change_id,
          decision
        };
        if (action === "apply") payload.conflict_resolution = "overwrite";
        if (action === "save_copy") payload.conflict_resolution = "keep_both";
        backendResult = await remoteProjectsApi.incomingDecide(payload);
        emitIncomingChanges(currentProjectId, [{ id: change.change_id, decision }]);
      } else {
        backendResult = await syncApi.decide(currentProjectId, {
          change_id: change.change_id,
          decision: action === "reject" ? "reject" : "approve"
        });
      }
    }
    const returnedState = backendResult && typeof backendResult.status === "string" ? backendResult.status : "";
    const hasCanonicalState = Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, returnedState);
    const stateText = hasCanonicalState ? statusLabel({ status: returnedState }) : "";
    publishToast("success", stateText ? `Cambio registrado: ${stateText}` : "Cambio registrado por el custodio");
    await loadMatrix(currentProjectId, currentRole, currentGlobalProjectId);
    try {
      document.dispatchEvent(new CustomEvent("espejo:refresh-surfaces", { detail: { surfaces: ["dashboard", "remote", "files"] } }));
    } catch (e) {
      console.error("post-action refresh failed:", e);
    }
    try {
      const rest = typeof matrix === "function" && matrix() ? matrix().changes || [] : [];
      const open = rest.some((c) => c && c.status === "pending");
      if (!open) {
        publishToast("info", "Cola vac\xEDa: sin cambios pendientes");
        document.dispatchEvent(new CustomEvent("espejo:close-changes"));
      }
    } catch (e) {
      console.error("queue-empty check failed:", e);
    }
  } catch (err) {
    console.error("Failed to execute action:", err);
    publishToast("error", err.data?.error || err.message || "Error al ejecutar acci\xF3n");
  }
}
async function executeCrownTransfer(targetUserId, targetDisplayName) {
  if (!currentProjectId) return;
  const targetLocalId = parseInt(targetUserId, 10);
  if (!Number.isFinite(targetLocalId) || targetLocalId <= 0) {
    publishToast("error", "Colaborador no v\xE1lido para transferir la corona");
    return;
  }
  try {
    const container = panelContainer();
    const crownRow = container?.querySelector(".crown-row");
    if (crownRow) {
      crownRow.classList.add("crown-transferring");
      await new Promise((resolve) => {
        crownRow.addEventListener("animationend", () => resolve(), { once: true });
      });
    }
    await api.post("/projects/transfer-ownership", { project_id: currentProjectId, new_owner_local_id: targetLocalId });
    publishToast("success", `Corona transferida a ${targetDisplayName}`);
    events.emit(EventType.PROJECT_OWNERSHIP_TRANSFERRED, {
      projectId: currentProjectId,
      toLocalId: targetLocalId
    });
  } catch (err) {
    console.error("Failed to transfer ownership:", err);
    publishToast("error", err.data?.error || "Error al transferir la corona");
    const container = panelContainer();
    const crownRow = container?.querySelector(".crown-row");
    if (crownRow) {
      crownRow.classList.remove("crown-transferring");
    }
  }
}
async function executeActionAll(action) {
  const selected = Array.from(selectedChanges());
  if (selected.length === 0) return;
  for (const key of selected) {
    const change = matrix()?.changes.find((c) => changeKey(c) === key);
    if (change && allowedRowActions(change).includes(action)) {
      await executeAction(change, action);
    }
  }
  clearSelection();
}
function getActionLabel(action) {
  const labels = {
    accept: "Aceptar",
    reject: "Rechazar",
    keep_both: "Mantener ambos",
    overwrite: "Sobrescribir",
    restore: "Restaurar",
    forced: "Forzado",
    apply: "Aplicar",
    save_copy: "Guardar copia"
  };
  return labels[action] || action;
}
function getActionVariant(action) {
  if (["accept", "keep_both", "apply"].includes(action)) return "primary";
  if (["overwrite", "forced"].includes(action)) return "danger";
  if (["reject", "cancel", "save_copy"].includes(action)) return "secondary";
  return "ghost";
}
function getRowStatusClass(status) {
  const classes = {
    pending: "status-pending",
    downloading: "status-downloading",
    rejected: "status-rejected",
    applied: "status-applied",
    offered: "status-offered"
  };
  return classes[status] || "";
}
function getTypeIcon(type) {
  const icons = {
    upload: "\u{1F4C4}",
    delete: "\u{1F5D1}\uFE0F",
    modify: "\u270F\uFE0F",
    transfer_ownership: "\u{1F451}"
  };
  return icons[type] || "\u{1F4C4}";
}
function formatFileSize(bytes) {
  if (!bytes) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}
function destroy() {
  eventSubs.forEach((sub) => {
    if (sub && typeof sub.unsubscribe === "function") sub.unsubscribe();
  });
  eventSubs.length = 0;
  matrix.set(null);
  capabilities.set(null);
  isLoading.set(false);
  error.set(null);
  activeFilter.set("all");
  selectedChanges.set(/* @__PURE__ */ new Set());
  selectedChange.set(null);
  currentProjectId = null;
  currentRole = null;
  currentGlobalProjectId = null;
  crownOnDemand = false;
  stopIncomingWatch();
}
export {
  allowedRowActions,
  clearSelection,
  destroy,
  executeAction,
  executeActionAll,
  formatFileSize,
  getActionLabel,
  getActionVariant,
  getActiveFilter,
  getConflictCount,
  getCoronaCount,
  getCurrentProjectId,
  getCurrentRole,
  getError,
  getFilteredChanges,
  getIsLoading,
  getMatrix,
  getPendingCount,
  getRowStatusClass,
  getSelectedChanges,
  getTypeIcon,
  initChanges,
  initChanges as initSentenciador,
  isOpenableChange,
  openChangeExternal,
  previewChange,
  rejectionReasonLabel,
  render,
  requestCrownTransfer,
  selectAllVisible,
  setActiveFilter,
  statusLabel,
  toggleChangeSelection
};
//# sourceMappingURL=changes.js.map
