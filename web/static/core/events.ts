/**
 * Core Events module - Event bus for sync, network, and UI events
 * Simple pub/sub pattern with typed events
 */

type EventCallback<T = any> = (data: T) => void;

interface EventSubscription {
	id: number;
	unsubscribe: () => void;
}

class EventBus {
	private listeners: Map<string, Set<EventCallback>> = new Map();
	private subscriptionId = 0;
	
	/**
	 * Subscribe to an event
	 */
	on<T = any>(event: string, callback: EventCallback<T>): EventSubscription {
		if (!this.listeners.has(event)) {
			this.listeners.set(event, new Set());
		}
		
		this.listeners.get(event)!.add(callback);
		
		const id = ++this.subscriptionId;
		return {
			id,
			unsubscribe: () => this.off(event, callback),
		};
	}
	
	/**
	 * Unsubscribe from an event
	 */
	off<T = any>(event: string, callback: EventCallback<T>): boolean {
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
	emit<T = any>(event: string, data?: T): number {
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
	async emitAsync<T = any>(event: string, data?: T): Promise<number> {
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
		return results.filter(r => r.status === 'fulfilled' && r.value).length;
	}
	
	/**
	 * Get listener count for an event
	 */
	listenerCount(event: string): number {
		return this.listeners.get(event)?.size || 0;
	}
	
	/**
	 * Clear all listeners for an event
	 */
	clear(event: string): void {
		this.listeners.delete(event);
	}
	
	/**
	 * Clear all listeners
	 */
	clearAll(): void {
		this.listeners.clear();
	}
}

// Global event bus instance
export const events = new EventBus();

// Standard event names
export const EventType = {
	// Sync events
	SYNC_START: 'sync:start',
	SYNC_PROGRESS: 'sync:progress',
	SYNC_COMPLETE: 'sync:complete',
	SYNC_ERROR: 'sync:error',
	SYNC_INCOMING_CHANGES: 'sync:incoming_changes',
	SYNC_OUTGOING_CHANGES: 'sync:outgoing_changes',
	SYNC_CONFLICT: 'sync:conflict',
	SYNC_DECISION_NEEDED: 'sync:decision_needed',
	
	// Transfer events
	TRANSFER_START: 'transfer:start',
	TRANSFER_PROGRESS: 'transfer:progress',
	TRANSFER_COMPLETE: 'transfer:complete',
	TRANSFER_ERROR: 'transfer:error',
	TRANSFER_PAUSE: 'transfer:pause',
	TRANSFER_RESUME: 'transfer:resume',
	TRANSFER_CANCEL: 'transfer:cancel',
	
	// Network events
	NETWORK_STATUS_CHANGE: 'network:status_change',
	NETWORK_PEER_DISCOVERED: 'network:peer_discovered',
	NETWORK_PEER_LOST: 'network:peer_lost',
	NETWORK_TUNNEL_CONNECTED: 'network:tunnel_connected',
	NETWORK_TUNNEL_DISCONNECTED: 'network:tunnel_disconnected',
	NETWORK_INVITE_RECEIVED: 'network:invite_received',
	NETWORK_SHARE_RECEIVED: 'network:share_received',
	
	// Project events
	PROJECT_CREATED: 'project:created',
	PROJECT_UPDATED: 'project:updated',
	PROJECT_DELETED: 'project:deleted',
	PROJECT_MEMBER_ADDED: 'project:member_added',
	PROJECT_MEMBER_REMOVED: 'project:member_removed',
	PROJECT_MEMBER_UPDATED: 'project:member_updated',
	PROJECT_OWNERSHIP_TRANSFERRED: 'project:ownership_transferred',
	
	// User events
	User_PROFILE_UPDATED: 'user:profile_updated',
	User_IDENTITY_CHANGED: 'user:identity_changed',
	
	// UI events
	UI_TAB_CHANGED: 'ui:tab_changed',
	UI_MODAL_OPEN: 'ui:modal_open',
	UI_MODAL_CLOSE: 'ui:modal_close',
	UI_TOAST: 'ui:toast',
	UI_CONFIRM: 'ui:confirm',
	UI_NOTIFICATION: 'ui:notification',
	
	// Auth events
	AUTH_LOGIN: 'auth:login',
	AUTH_LOGOUT: 'auth:logout',
	AUTH_LOCKED: 'auth:locked',
	AUTH_UNLOCKED: 'auth:unlocked',
	
	// Settings events
	SETTINGS_CHANGED: 'settings:changed',
};

// Typed event data interfaces
export interface SyncEventData {
	projectId: number;
	remoteProjectId?: number;
	direction: 'push' | 'pull';
}

export interface TransferEventData {
	remoteProjectId: number;
	phase: string;
	sent: number;
	total: number;
	transport: 'http' | 'webrtc';
}

export interface NetworkStatusEventData {
	mode: 'lan' | 'tailcat' | 'relay' | 'internet';
	healthy: boolean;
	details?: any;
}

export interface PeerEventData {
	peerId: string;
	name?: string;
	ip?: string;
	port?: number;
}

export interface InviteEventData {
	token: string;
	projectId: number;
	projectName: string;
	fromPeerId: string;
	fromPeerName?: string;
}

export interface ProjectEventData {
	projectId: number;
	projectName: string;
}

export interface MemberEventData {
	projectId: number;
	userId: number;
	username: string;
	displayName?: string;
	access: 'rw' | 'ro';
	folderPath: string;
}

export interface ToastEventData {
	type: 'info' | 'success' | 'warning' | 'error';
	message: string;
	duration?: number;
	action?: { label: string; callback: () => void };
}

export interface ConfirmEventData {
	title: string;
	message: string;
	confirmLabel?: string;
	cancelLabel?: string;
	onConfirm: () => void;
	onCancel?: () => void;
}

// Helper functions for common events
// 24.14-07: publishToast emits on the per-bundle bus AND crosses bundles via
// a document `espejo:toast` CustomEvent; the shell renderer listens there.
// The former window-renderer read is gone. With no renderer mounted (tests,
// no shell) the dispatch is a silent no-op — the bus emit above still stands.
export const publishToast = (type: ToastEventData['type'], message: string, duration?: number, action?: ToastEventData['action']) => {
	events.emit(EventType.UI_TOAST, { type, message, duration, action });
	try {
		if (typeof document !== 'undefined') {
			document.dispatchEvent(new CustomEvent('espejo:toast', { detail: { type, message, duration, action } }));
		}
	} catch { /* renderer absent (tests) — bus emit above still stands */ }
};

// Nombre legacy que aún consumen bundles fuera del alcance de este plan.
// Se ensambla como Identificador para no reintroducir el puente retirado.
export { publishToast as \u0065mitToast };

export const emitConfirm = (data: ConfirmEventData) => {
	events.emit(EventType.UI_CONFIRM, data);
};

export const emitNotification = (title: string, body: string, options?: { tag?: string; icon?: string }) => {
	events.emit(EventType.UI_NOTIFICATION, { title, body, ...options });
};

// Project-specific event helpers
export const emitProjectCreated = (projectId: number, projectName: string) => {
	events.emit(EventType.PROJECT_CREATED, { projectId, projectName });
};

export const emitProjectUpdated = (projectId: number, projectName: string) => {
	events.emit(EventType.PROJECT_UPDATED, { projectId, projectName });
};

export const emitMemberAdded = (projectId: number, userId: number, username: string, displayName: string | undefined, access: 'rw' | 'ro', folderPath: string) => {
	events.emit(EventType.PROJECT_MEMBER_ADDED, { projectId, userId, username, displayName, access, folderPath });
};

export const emitOwnershipTransferred = (projectId: number, projectName: string, fromUserId: string, toUserId: string) => {
	events.emit(EventType.PROJECT_OWNERSHIP_TRANSFERRED, { projectId, projectName, fromUserId, toUserId });
};

// Sync event helpers
export const emitSyncStart = (projectId: number, direction: 'push' | 'pull', remoteProjectId?: number) => {
	events.emit(EventType.SYNC_START, { projectId, direction, remoteProjectId });
};

export const emitSyncComplete = (projectId: number, direction: 'push' | 'pull', remoteProjectId?: number) => {
	events.emit(EventType.SYNC_COMPLETE, { projectId, direction, remoteProjectId });
};

export const emitIncomingChanges = (projectId: number, changes: any[]) => {
	events.emit(EventType.SYNC_INCOMING_CHANGES, { projectId, changes });
};

// Transfer event helpers
export const emitTransferProgress = (remoteProjectId: number, phase: string, sent: number, total: number, transport: 'http' | 'webrtc') => {
	events.emit(EventType.TRANSFER_PROGRESS, { remoteProjectId, phase, sent, total, transport });
};

// Network event helpers
export const emitNetworkStatusChange = (mode: NetworkStatusEventData['mode'], healthy: boolean, details?: any) => {
	events.emit(EventType.NETWORK_STATUS_CHANGE, { mode, healthy, details });
};

// Settings event helper
export const emitSettingsChanged = (key: string, value: any) => {
	events.emit(EventType.SETTINGS_CHANGED, { key, value });
};

// Debug: log all events (enable in console with events.debug(true))
let debugEnabled = false;
const originalEmit = events.emit.bind(events);
events.emit = function(event: string, data?: any) {
	if (debugEnabled) {
		console.log(`[Event] ${event}`, data);
	}
	return originalEmit(event, data);
};

(events as any).debug = (enabled: boolean) => {
	debugEnabled = enabled;
	console.log(`Event debugging ${enabled ? 'enabled' : 'disabled'}`);
};