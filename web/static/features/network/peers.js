/**
 * Network Feature - Peers module
 * LAN peer discovery and management
 */

import { api } from '../../core/api.js';
import { events, EventType } from '../../core/events.js';
import { signal, computed, effect } from '../../core/store.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
// i18n module wired for D-24.17-04 consistency; no user-visible strings in this state module.
void (0 && t('') && translateError('') && getLocale());

// State
const peers = signal<any[]>([]);
const isLoading = signal(false);
const isDiscovering = signal(false);
const discoveryStatus = signal<any>(null);
const savedInviteHost = signal<string>('');

// Initialize
export async function initNetworkPeers() {
	await loadPeers();
	await loadDiscoveryStatus();
	await loadInviteHost();
	
	// Listen for network events
	events.on(EventType.NETWORK_PEER_DISCOVERED, async (data: any) => {
		await loadPeers();
	});
	events.on(EventType.NETWORK_STATUS_CHANGE, async () => {
		await loadDiscoveryStatus();
	});
}

async function loadPeers() {
	isLoading.set(true);
	try {
		const data = await api.network.peers();
		peers.set(data || []);
	} catch (error) {
		console.error('Failed to load peers:', error);
	} finally {
		isLoading.set(false);
	}
}

async function loadDiscoveryStatus() {
	try {
		const data = await api.network.discovery();
		discoveryStatus.set(data);
	} catch (error) {
		console.error('Failed to load discovery status:', error);
	}
}

async function loadInviteHost() {
	try {
		const data = await api.network.getInviteHost?.() || { host: '' };
		savedInviteHost.set(data.host || '');
	} catch (error) {
		// Ignore
	}
}

// Getters
export function getPeers() {
	return peers;
}

export function getIsLoading() {
	return isLoading;
}

export function getIsDiscovering() {
	return isDiscovering;
}

export function getDiscoveryStatus() {
	return discoveryStatus;
}

export function getSavedInviteHost() {
	return savedInviteHost;
}

export function getPeerCount() {
	return computed(() => peers().length);
}

// Actions
export async function startDiscovery() {
	isDiscovering.set(true);
	try {
		await api.network.discovery.start();
		await loadDiscoveryStatus();
	} catch (error) {
		console.error('Failed to start discovery:', error);
	} finally {
		isDiscovering.set(false);
	}
}

export async function stopDiscovery() {
	try {
		await api.network.discovery.stop();
		await loadDiscoveryStatus();
	} catch (error) {
		console.error('Failed to stop discovery:', error);
	}
}

export async function shareProject(peerId: string, projectId: number, folderPath: string, access: string) {
	try {
		await api.network.share({ peer_id: peerId, project_id: projectId, folder_path: folderPath, access });
	} catch (error) {
		console.error('Failed to share project:', error);
		throw error;
	}
}

export async function saveInviteHost(host: string) {
	savedInviteHost.set(host);
	try {
		await api.network.saveInviteHost(host);
	} catch (error) {
		console.error('Failed to save invite host:', error);
	}
}

// Cleanup
export function destroy() {
	peers.set([]);
	isLoading.set(false);
	isDiscovering.set(false);
	discoveryStatus.set(null);
	savedInviteHost.set('');
}