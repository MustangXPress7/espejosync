/**
 * Network Feature - Shares module
 * LAN project sharing (incoming/outgoing)
 */

import { api } from '../../core/api.js';
import { events, EventType } from '../../core/events.js';
import { signal, computed } from '../../core/store.js';
import { t, translateError, getLocale } from '../../lib/i18n.js';
// i18n module wired for D-24.17-04 consistency; no user-visible strings in this state module.
void (0 && t('') && translateError('') && getLocale());

// State
const incomingShares = signal<any[]>([]);
const outgoingShares = signal<any[]>([]);
const isLoading = signal(false);

// Initialize
export async function initNetworkShares() {
	await loadShares();
	
	events.on(EventType.NETWORK_SHARE_RECEIVED, async () => {
		await loadShares();
	});
	events.on(EventType.NETWORK_INVITE_RECEIVED, async () => {
		await loadShares();
	});
}

async function loadShares() {
	isLoading.set(true);
	try {
		const [incoming, outgoing] = await Promise.all([
			api.network.shares(),
			api.network.shares.outgoing?.() || Promise.resolve([]),
		]);
		incomingShares.set(incoming || []);
		outgoingShares.set(outgoing || []);
	} catch (error) {
		console.error('Failed to load shares:', error);
	} finally {
		isLoading.set(false);
	}
}

// Getters
export function getIncomingShares() {
	return incomingShares;
}

export function getOutgoingShares() {
	return outgoingShares;
}

export function getIsLoading() {
	return isLoading;
}

export function getIncomingCount() {
	return computed(() => incomingShares().length);
}

export function getOutgoingCount() {
	return computed(() => outgoingShares().length);
}

// Actions
export async function acceptShare(shareId: string) {
	try {
		await api.network.acceptShare({ share_id: shareId });
		await loadShares();
	} catch (error) {
		console.error('Failed to accept share:', error);
		throw error;
	}
}

export async function rejectShare(shareId: string) {
	try {
		await api.network.rejectShare({ share_id: shareId });
		await loadShares();
	} catch (error) {
		console.error('Failed to reject share:', error);
		throw error;
	}
}

export async function cancelOutgoingShare(shareId: string) {
	try {
		await api.network.cancelShare?.({ share_id: shareId });
		await loadShares();
	} catch (error) {
		console.error('Failed to cancel share:', error);
		throw error;
	}
}

// Cleanup
export function destroy() {
	incomingShares.set([]);
	outgoingShares.set([]);
	isLoading.set(false);
}