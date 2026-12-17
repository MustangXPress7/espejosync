/**
 * Users Feature - Contacts module
 * Handles contact book (agenda) with local persistence and sync
 */

// `api` (core/api.js:110) solo exporta verbos HTTP; los espacios de nombres son objetos
// aparte. `api.contacts` era `undefined` y las tres llamadas de escritura lanzaban.
import { contactsApi } from '../../core/api.js';
import { t } from '../../lib/i18n.js';
import { events, EventType, emitToast } from '../../core/events.js';
import { signal, computed, reactiveArray } from '../../core/store.js';
import { 
	getOrCreateIdentity, 
	verifyUserId, 
	getPublicKeyFromUserId,
	verifyJWT,
	importPublicKey,
} from '../../lib/crypto.js';
// 23.17.1-11 (WR-03/INV-12): la mutación de la fila y el literal del toast
// los decide un módulo puro; esbuild lo inlinea en el bundle.
import { contactRenameOutcome } from './contact-rename.js';
import { t, getLocale, translateError } from '../../lib/i18n.js';

// 23.17.1-07 (D-6/INV-12): `apiFetch` ya lanza en 4xx/5xx, así que una
// respuesta sin cuerpo es un 2xx confirmado. Si un llamador entrega una
// Response real, comprobamos `response.ok`/`status` antes de anunciar éxito.
function confirmedByServer(response: any): boolean {
	if (response === undefined || response === null) return true;
	if (typeof response.ok === 'boolean') return response.ok;
	if (typeof response.status === 'number') return response.status >= 200 && response.status < 300;
	return true;
}

// State
const contacts = reactiveArray<any>([]);

// Sustituye el contenido entero conservando la identidad del array.
//
// No es cosmetico: `reactiveArray` NO tiene `replace`, y `contacts = [...]` dejaria al
// Proxy apuntando a la lista vieja, con lo que los que ya lo tengan capturado nunca verian
// el cambio. `splice` si esta interceptado (store.js:302) y es lo que marca la signal.
function setContacts(items: Contact[]) {
	contacts.splice(0, contacts.length, ...items);
}
const isLoading = signal(false);
const isSyncing = signal(false);
const lastSyncTime = signal<number | null>(null);
const syncError = signal<string | null>(null);

// Local storage key
const CONTACTS_STORAGE_KEY = 'espejosync:contacts';

interface Contact {
	id: string;              // did:ed25519:... or numeric ID for legacy
	display_name: string;
	avatar_hash?: string;
	last_seen: number;
	projects_shared: number[];
	added_at: number;
	verified: boolean;
	// Legacy fields for migration
	local_user_id?: number;
	remote_user_id?: number;
	tailcat_addr?: string;
	// Database contact ID (primary key from contacts table) for API calls
	db_id?: number;
}

// Shared projects from both sides
interface SharedProjects {
	their_projects_where_i_collaborate: ProjectSummary[];
	my_projects_where_they_collaborate: ProjectSummary[];
}

interface ProjectSummary {
	id: number;
	name: string;
	owner_id: number;
	owner_name: string;
	last_ping_at: string | null;
	pending_count: number;
	member_count: number;
}

// UI state for expanded contact
const expandedContactId = signal<string | null>(null);
const sharedProjectsCache = new Map<string, SharedProjects>();
const sharedProjectsLoading = signal<Set<string>>(new Set());

export function getExpandedContactId() {
	return expandedContactId;
}

export function getSharedProjects(contactId: string): SharedProjects | null {
	return sharedProjectsCache.get(contactId) || null;
}

export function isLoadingSharedProjects(contactId: string): boolean {
	return sharedProjectsLoading().has(contactId);
}

// Initialize
export async function initContacts() {
	await loadLocalContacts();
	await syncContacts();
	
	// Listen for sync events
	events.on(EventType.NETWORK_STATUS_CHANGE, async (data: any) => {
		if (data.healthy) {
			await syncContacts();
		}
	});
	
	// Listen for invite acceptance (new contact)
	events.on(EventType.NETWORK_INVITE_RECEIVED, async (data: any) => {
		// New contact from invite - will be synced
		await syncContacts();
	});
	
	// Periodic sync
	setInterval(() => {
		const now = Date.now();
		if (now - (lastSyncTime() || 0) > 5 * 60 * 1000) { // 5 min
			syncContacts();
		}
	}, 60 * 1000);
}

async function loadLocalContacts() {
	try {
		const stored = localStorage.getItem(CONTACTS_STORAGE_KEY);
		if (stored) {
			const parsed = JSON.parse(stored);
			if (Array.isArray(parsed)) {
				setContacts(parsed.map(normalizeContact));
			}
		}
	} catch (error) {
		console.warn('Failed to load local contacts:', error);
	}
}

function saveLocalContacts() {
	try {
		localStorage.setItem(CONTACTS_STORAGE_KEY, JSON.stringify(contacts));
	} catch (error) {
		console.warn('Failed to save local contacts:', error);
	}
}

function normalizeContact(contact: any): Contact {
	// Migrate from old format if needed
	if (contact.remote_user_id && !contact.id) {
		// Old format used numeric IDs - we can't convert to User ID without the public key
		// Keep as-is for now, will be replaced on sync
		return {
			id: `legacy:${contact.remote_user_id}`,
			display_name: contact.display_name || t('users.user_fallback', { id: contact.remote_user_id }),
			last_seen: contact.last_seen || Date.now(),
			projects_shared: contact.projects_shared || [],
			added_at: contact.added_at || Date.now(),
			verified: false,
			local_user_id: contact.local_user_id,
			remote_user_id: contact.remote_user_id,
			tailcat_addr: contact.tailcat_addr,
		};
	}
	return contact;
}

function upsertContact(contact: Contact) {
	const existingIndex = contacts.findIndex(c => c.id === contact.id);
	if (existingIndex >= 0) {
		const updated = contacts;
		updated[existingIndex] = { ...updated[existingIndex], ...contact };
		setContacts(updated);
	} else {
		contacts.push(contact);
	}
	saveLocalContacts();
}

function removeContact(contactId: string) {
	const filtered = contacts.filter(c => c.id !== contactId);
	setContacts(filtered);
	saveLocalContacts();
}

// Getters
export function getContacts() {
	return contacts;
}

export function getIsLoading() {
	return isLoading;
}

export function getIsSyncing() {
	return isSyncing;
}

export function getLastSyncTime() {
	return lastSyncTime;
}

export function getSyncError() {
	return syncError;
}

export function getContactById(id: string) {
	return computed(() => contacts.find(c => c.id === id));
}

export function getVerifiedContacts() {
	return computed(() => contacts.filter(c => c.verified));
}

export function getContactCount() {
	return computed(() => contacts.length);
}

// Actions
export async function syncContacts() {
	if (isSyncing()) return;
	
	isSyncing.set(true);
	syncError.set(null);
	
	try {
		// Use the existing /api/contacts endpoint instead of non-existent /api/users/sync
		const dbContacts = await contactsApi.list();
		
		// Merge contacts from database
		for (const dbContact of dbContacts) {
			const remoteUserId = dbContact.remote_user_id;
			if (!remoteUserId) continue;
			
			const existingIndex = contacts.findIndex(c => 
				c.remote_user_id === remoteUserId || 
				(c.id.startsWith('legacy:') && parseInt(c.id.split(':')[1]) === remoteUserId)
			);
			
			if (existingIndex >= 0) {
				const updated = contacts;
				updated[existingIndex] = { ...updated[existingIndex], db_id: dbContact.id };
				setContacts(updated);
			} else {
				// Render the real stored display_name when present; only fall back to the
			// neutral "Usuario <id>" label when the name is truly empty (symptom 3).
			const displayName = (dbContact.display_name || '').trim() || t('users.user_fallback_id', { id: remoteUserId });
				const newContact: Contact = {
					id: `legacy:${remoteUserId}`,
					display_name: displayName,
					last_seen: dbContact.last_seen ? new Date(dbContact.last_seen).getTime() : Date.now(),
					projects_shared: [],
					added_at: dbContact.added_at ? new Date(dbContact.added_at).getTime() : Date.now(),
					verified: false,
					local_user_id: dbContact.local_user_id,
					remote_user_id: remoteUserId,
					tailcat_addr: dbContact.tailcat_addr,
					db_id: dbContact.id,
				};
				contacts.push(newContact);
			}
		}
		// Trigger reactivity
		setContacts([...contacts]);
		
		lastSyncTime.set(Date.now());
	} catch (error: any) {
		console.error('Failed to sync contacts:', error);
		syncError.set(translateError(error.data?.error || error) || t('users.sync_contacts_error'));
	} finally {
		isSyncing.set(false);
	}
}

export async function addContact(userId: string, displayName?: string) {
	if (!verifyUserId(userId)) {
		emitToast('error', t('users.invalid_user_id'));
		return false;
	}
	
	// Check if already exists
	if (contacts.some(c => c.id === userId)) {
		emitToast('info', t('users.contact_already_exists'));
		return true;
	}
	
	const contact: Contact = {
		id: userId,
		display_name: displayName || t('users.user_fallback', { suffix: userId.slice(-8) }),
		last_seen: Date.now(),
		projects_shared: [],
		added_at: Date.now(),
		verified: false,
	};
	
	upsertContact(contact);
	
	// D-6/INV-12: el alta local no acredita verificacion. El flujo DID
	// (`submitDidContact`) es el que espera la respuesta del custodio/peer
	// antes de anunciar que el contacto quedo registrado.
	try {
		const publicKey = getPublicKeyFromUserId(userId);
		if (publicKey) {
			// Sin firma del peer el contacto sigue sin verificar; no se inventa
			// un estado de contacto confirmado antes de la respuesta.
		}
	} catch (e) {
		// Ignore
	}
	
	emitToast('info', t('users.contact_saved_local_pending'));
	return true;
}

export async function removeContactById(contactId: string) {
	// D-6/INV-12: borrar en el custodio primero; solo entonces quitar la fila
	// local y anunciar éxito. Un fallo deja el contacto intacto.
	try {
		const response: any = await contactsApi.delete(contactId);
		if (!confirmedByServer(response)) {
			emitToast('error', t('users.custodian_delete_not_confirmed'));
			return;
		}
	} catch (error: any) {
		console.warn('Failed to remove contact from server:', error);
		emitToast('error', translateError(error?.data?.error || error) || t('users.delete_contact_error'));
		return;
	}

	removeContact(contactId);
	emitToast('success', t('users.contact_deleted'));
}

export async function updateContactName(contactId: string, displayName: string) {
	const contact = contacts.find(c => c.id === contactId);
	if (!contact) return;

	// 23.17.1-11 (WR-03/INV-12): la fila NO se toca hasta que el modelo
	// confirme. `verifyUserId` decide si hay custodio al que pedir el ack.
	const hasCustodian = verifyUserId(contactId);
	if (hasCustodian) {
		try {
			const response: any = await contactsApi.update(contactId, displayName);
			if (!confirmedByServer(response)) {
				emitToast('error', t('users.custodian_rename_not_confirmed'));
				return;
			}
		} catch (error: any) {
			console.warn('Failed to update contact name on server:', error);
			emitToast('error', translateError(error?.data?.error || error) || t('users.rename_error'));
			return;
		}
	}

	// Tras el ack (o en el caso local sin custodio) se muta y se anuncia el
	// estado real; nunca una sincronización futura que no existe.
	const outcome = contactRenameOutcome(true, hasCustodian);
	if (outcome.mutateLocal) {
		contact.display_name = displayName;
		upsertContact(contact);
	}
	emitToast(outcome.toastType, outcome.toastText);
}

export function getContactDisplayName(contactId: string): string {
	const contact = contacts.find(c => c.id === contactId);
	return contact?.display_name || contactId;
}

export function getContactProjects(contactId: string): number[] {
	const contact = contacts.find(c => c.id === contactId);
	return contact?.projects_shared || [];
}

export function addProjectToContact(contactId: string, projectId: number) {
	const contact = contacts.find(c => c.id === contactId);
	if (!contact) return;
	
	if (!contact.projects_shared.includes(projectId)) {
		contact.projects_shared.push(projectId);
		upsertContact(contact);
	}
}

export function updateContactLastSeen(contactId: string) {
	const contact = contacts.find(c => c.id === contactId);
	if (!contact) return;
	
	contact.last_seen = Date.now();
	upsertContact(contact);
}

export async function verifyContact(contact: Contact): Promise<{ verified: boolean; contact?: Contact; error?: string }> {
	if (!contact) {
		return { verified: false, error: 'Contact not found' };
	}
	
	try {
		// Contact metadata should include a JWT signature from the contact's identity
		// Expected format: contact.metadata_jwt (signed by contact's private key)
		// containing: { user_id, display_name, public_key, timestamp }
		
		if (!contact.metadata_jwt) {
			return { verified: false, error: 'No metadata signature found' };
		}
		
		// Extract public key from contact's User ID
		const publicKeyBytes = getPublicKeyFromUserId(contact.id);
		if (!publicKeyBytes) {
			return { verified: false, error: 'Invalid User ID format' };
		}
		
		// Import public key for verification
		const publicKey = await importPublicKey(publicKeyBytes, true); // use noble for Node/browser consistency
		
		// Verify the JWT signature
		const payload = await verifyJWT(contact.metadata_jwt, publicKey, true);
		
		if (!payload) {
			return { verified: false, error: 'Invalid or expired signature' };
		}
		
		// Verify the payload matches the contact
		if (payload.user_id !== contact.id) {
			return { verified: false, error: 'User ID mismatch in signature' };
		}
		
		if (payload.display_name !== contact.display_name) {
			return { verified: false, error: 'Display name mismatch in signature' };
		}
		
		// Mark as verified
		contact.verified = true;
		upsertContact(contact);
		
		return { verified: true, contact };
	} catch (error: any) {
		console.error('verifyContact failed:', error);
		return { verified: false, error: error.message || 'Verification failed' };
	}
}

// Load shared projects for a contact from the server
export async function loadSharedProjects(contactId: string): Promise<SharedProjects | null> {
	// Check if already cached
	if (sharedProjectsCache.has(contactId)) {
		return sharedProjectsCache.get(contactId)!;
	}

	const contact = contacts.find(c => c.id === contactId);
	if (!contact) return null;

	// Use database contact ID (db_id) for the API call
	const dbId = contact.db_id;
	if (!dbId) return null;

	const loadingSet = new Set(sharedProjectsLoading());
	loadingSet.add(contactId);
	sharedProjectsLoading.set(loadingSet);

	try {
		const data: SharedProjects = await contactsApi.getSharedProjects(dbId);
		
		sharedProjectsCache.set(contactId, data);
		return data;
	} catch (error) {
		console.error('Failed to load shared projects:', error);
		return null;
	} finally {
		const loadingSet2 = new Set(sharedProjectsLoading());
		loadingSet2.delete(contactId);
		sharedProjectsLoading.set(loadingSet2);
	}
}

// Toggle contact expanded state and load shared projects if expanding
export async function toggleContactExpanded(contactId: string): Promise<void> {
	if (expandedContactId() === contactId) {
		expandedContactId.set(null);
		return;
	}
	
	expandedContactId.set(contactId);
	await loadSharedProjects(contactId);
	
	// Trigger re-render by dispatching a custom event
	window.dispatchEvent(new CustomEvent('contacts-updated'));
}

// Format LastPingAt for display: "activo ahora" / "hace X min" / "hace X h" / "hace X días"
export function formatLastPingAt(lastPingAt: string | null): string {
	if (!lastPingAt) return t('users.never');
	
	const lastPing = new Date(lastPingAt).getTime();
	const now = Date.now();
	const diffMs = now - lastPing;
	const diffMinutes = Math.floor(diffMs / 60000);
	const diffHours = Math.floor(diffMs / 3600000);
	const diffDays = Math.floor(diffMs / 86400000);
	
	// Active threshold: 5 minutes (named constant)
	const ACTIVE_THRESHOLD_MINUTES = 5;
	
	if (diffMinutes < ACTIVE_THRESHOLD_MINUTES) {
		return t('users.active_now');
	} else if (diffMinutes < 60) {
		return t('users.minutes_ago', { count: diffMinutes });
	} else if (diffHours < 24) {
		return t('users.hours_ago', { count: diffHours });
	} else {
		return t('users.days_ago', { count: diffDays });
	}
}

// Legacy function for backward compatibility
export function verifyContactLegacy(contactId: string) {
	const contact = contacts.find(c => c.id === contactId);
	if (!contact) return;
	
	contact.verified = true;
	upsertContact(contact);
}

// Cleanup
export function destroy() {
	setContacts([]);
	isLoading.set(false);
	isSyncing.set(false);
	lastSyncTime.set(null);
	syncError.set(null);
	expandedContactId.set(null);
	sharedProjectsCache.clear();
	sharedProjectsLoading.set(new Set());
}