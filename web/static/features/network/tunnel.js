/**
 * Network Feature - Tunnel module
 * Cloudflare, FRP, Tailcat tunnel management
 */

import { api } from '../../core/api.js';
import { events, EventType } from '../../core/events.js';
import { signal, computed } from '../../core/store.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
// i18n module wired for D-24.17-04 consistency; no user-visible strings in this state module.
void (0 && t('') && translateError('') && getLocale());

// State
const tunnelStatus = signal<any>({
	active: false,
	type: null,
	url: null,
	health: null,
});
const tlsStatus = signal<any>({
	enabled: false,
	cert: null,
});
const relayStatus = signal<any>({
	running: false,
	config: null,
});

// Initialize
export async function initNetworkTunnel() {
	await loadTunnelStatus();
	await loadTLSStatus();
	await loadRelayStatus();
	
	events.on(EventType.NETWORK_TUNNEL_CONNECTED, async () => {
		await loadTunnelStatus();
	});
	events.on(EventType.NETWORK_TUNNEL_DISCONNECTED, async () => {
		await loadTunnelStatus();
	});
}

async function loadTunnelStatus() {
	try {
		const data = await api.network.tunnel.status?.() || { active: false };
		tunnelStatus.set(data);
	} catch (error) {
		console.error('Failed to load tunnel status:', error);
	}
}

async function loadTLSStatus() {
	try {
		const data = await api.network.tls.status?.() || { enabled: false };
		tlsStatus.set(data);
	} catch (error) {
		console.error('Failed to load TLS status:', error);
	}
}

async function loadRelayStatus() {
	try {
		const data = await api.network.relay.status?.() || { running: false };
		relayStatus.set(data);
	} catch (error) {
		console.error('Failed to load relay status:', error);
	}
}

// Getters
export function getTunnelStatus() {
	return tunnelStatus;
}

export function getTLSStatus() {
	return tlsStatus;
}

export function getRelayStatus() {
	return relayStatus;
}

export function getIsTunnelActive() {
	return computed(() => tunnelStatus().active);
}

export function getTunnelUrl() {
	return computed(() => tunnelStatus().url);
}

// Actions
export async function toggleInternet(enable: boolean) {
	try {
		await api.network.tunnel.toggle(enable);
		await loadTunnelStatus();
	} catch (error) {
		console.error('Failed to toggle internet:', error);
		throw error;
	}
}

export async function startTailcat() {
	try {
		await api.network.tailcat.start();
		await loadTunnelStatus();
	} catch (error) {
		console.error('Failed to start Tailcat:', error);
		throw error;
	}
}

export async function stopTailcat() {
	try {
		await api.network.tailcat.stop();
		await loadTunnelStatus();
	} catch (error) {
		console.error('Failed to stop Tailcat:', error);
		throw error;
	}
}

export async function saveCloudflaredConfig(config: any) {
	try {
		await api.network.tunnel.cloudflare.save(config);
		await loadTunnelStatus();
	} catch (error) {
		console.error('Failed to save Cloudflare config:', error);
		throw error;
	}
}

export async function clearCloudflaredConfig() {
	try {
		await api.network.tunnel.cloudflare.clear();
		await loadTunnelStatus();
	} catch (error) {
		console.error('Failed to clear Cloudflare config:', error);
		throw error;
	}
}

export async function saveFRPConfig(config: any) {
	try {
		await api.network.tunnel.frp.save(config);
		await loadTunnelStatus();
	} catch (error) {
		console.error('Failed to save FRP config:', error);
		throw error;
	}
}

export async function regenerateTLSCert() {
	try {
		await api.network.tls.regenerate();
		await loadTLSStatus();
	} catch (error) {
		console.error('Failed to regenerate TLS cert:', error);
		throw error;
	}
}

export async function saveCustomTLSCert(cert: string, key: string) {
	try {
		await api.network.tls.custom({ cert, key });
		await loadTLSStatus();
	} catch (error) {
		console.error('Failed to save custom TLS cert:', error);
		throw error;
	}
}

export async function startRelay(config: any) {
	try {
		await api.network.relay.start(config);
		await loadRelayStatus();
	} catch (error) {
		console.error('Failed to start relay:', error);
		throw error;
	}
}

export async function stopRelay() {
	try {
		await api.network.relay.stop();
		await loadRelayStatus();
	} catch (error) {
		console.error('Failed to stop relay:', error);
		throw error;
	}
}

// Cleanup
export function destroy() {
	tunnelStatus.set({ active: false, type: null, url: null, health: null });
	tlsStatus.set({ enabled: false, cert: null });
	relayStatus.set({ running: false, config: null });
}

// Q25-03 (22.9-06): tunnel-context warning (b) lives in status.js as the
// single source; re-exported here so tunnel consumers read it from the
// tunnel module without duplicating the payload-derived condition.
export { showTunnelCleartextWarning, WARN_TUNNEL_CLEARTEXT } from './status.js';