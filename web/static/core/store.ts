/**
 * Core Store module - Vanilla reactive signals (similar to SolidJS/preact signals)
 * No framework dependency, tiny implementation
 */

// ============================================================================
// Signal - reactive primitive value
// ============================================================================

export interface Signal<T> {
	(): T;
	set: (value: T | ((prev: T) => T)) => void;
	subscribe: (callback: (value: T) => void) => () => void;
	peek: () => T;
}

// Computacion activa mientras se evalua un `computed`, para que los signals que
// se lean dentro se puedan registrar como dependencia. Es de ambito de modulo (no
// local a `computed`) porque el getter del signal tiene que poder consultarlo, y
// el signal se define en otro sitio del archivo.
interface TrackedComputed {
	_deps: Set<Signal<any>>;
}

let activeComputation: TrackedComputed | null = null;

function signal<T>(initialValue: T): Signal<T> {
	let value = initialValue;
	const subscribers = new Set<(value: T) => void>();
	
	// El getter es lo que registra la dependencia: si hay un computed evaluandose y
	// alguien lee el signal dentro de el, se apunta al computed. Sin esto los
	// computeds cachean el primer resultado para siempre y nunca se invalidan.
	const getter = () => {
		if (activeComputation) {
			activeComputation._deps.add(s);
		}
		return value;
	};
	
	const s = getter as Signal<T>;
	
	s.set = (newValue: T | ((prev: T) => T)) => {
		const nextValue = typeof newValue === 'function' 
			? (newValue as (prev: T) => T)(value) 
			: newValue;
		
		if (Object.is(value, nextValue)) return;
		
		value = nextValue;
		for (const callback of subscribers) {
			try {
				callback(value);
			} catch (error) {
				console.error('Signal subscriber error:', error);
			}
		}
	};
	
	s.subscribe = (callback: (value: T) => void) => {
		subscribers.add(callback);
		return () => subscribers.delete(callback);
	};
	
	s.peek = () => value;
	
	return s;
}

export { signal };

// ============================================================================
// Computed - derived reactive value
// ============================================================================

export interface Computed<T> {
	(): T;
	subscribe: (callback: (value: T) => void) => () => void;
	peek: () => T;
}

export function computed<T>(fn: () => T): Computed<T> {
	let value: T;
	let stale = true;
	const subscribers = new Set<(value: T) => void>();
	const dependencies = new Set<Signal<any>>();
	// Suscripciones vivas a las dependencias. Se guardan para poder soltarlas antes
	// de volver a suscribirse: sin esto, cada recomputacion anade un `trigger`
	// nuevo al mismo signal y el numero de suscripciones crece sin limite.
	let liveSubscriptions: Array<() => void> = [];
	
	function trigger() {
		if (!stale) {
			stale = true;
			for (const callback of subscribers) {
				try {
					callback(value);
				} catch (error) {
					console.error('Computed subscriber error:', error);
				}
			}
		}
	}
	
	function recompute(): T {
		for (const unsubscribe of liveSubscriptions) unsubscribe();
		liveSubscriptions = [];
		dependencies.clear();
		
		const previous = activeComputation;
		activeComputation = c as unknown as TrackedComputed;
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
	}) as Computed<T> & TrackedComputed;
	
	c._deps = dependencies;
	
	c.subscribe = (callback: (value: T) => void) => {
		subscribers.add(callback);
		return () => subscribers.delete(callback);
	};
	
	c.peek = () => (stale ? recompute() : value);
	
	return c;
}


// ============================================================================
// Effect - side effect that runs when dependencies change
// ============================================================================

export function effect(fn: () => void | (() => void)): () => void {
	let cleanup: (() => void) | void;
	let stale = true;
	let liveSubscriptions: Array<() => void> = [];
	let disposed = false;
	
	const run = () => {
		if (!stale || disposed) return;
		stale = false;
		
		// Igual que en `computed`: se apunta el `activeComputation` de modulo para
		// que los signals leidos dentro de `fn` se registran solos. Antes se
		// usaba un `currentComputation` que solo existia dentro de `computed`, osea
		// que aqui era un identificador sin declarar y `effect` reventaba en la
		// primera ejecucion.
		const tracker: TrackedComputed = { _deps: new Set() };
		const previous = activeComputation;
		activeComputation = tracker;
		
		try {
			if (cleanup) {
				try { cleanup(); } catch (e) { console.error('Effect cleanup error:', e); }
			}
			cleanup = fn();
		} finally {
			activeComputation = previous;
		}
		
		// Se sueltan las suscripciones anteriores antes de anewsubscribirse, que si
		// no se acumulan en cada corrida.
		for (const unsubscribe of liveSubscriptions) unsubscribe();
		liveSubscriptions = [];
		for (const dep of tracker._deps) {
			liveSubscriptions.push(dep.subscribe(run));
		}
	};
	
	// Initial run
	run();
	
	// Return cleanup function
	return () => {
		disposed = true;
		if (cleanup) {
			try { cleanup(); } catch (e) { console.error('Effect cleanup error:', e); }
			cleanup = undefined;
		}
		for (const unsubscribe of liveSubscriptions) unsubscribe();
		liveSubscriptions = [];
	};
}

// ============================================================================
// Store - reactive object with multiple signals
// ============================================================================

export interface Store<T extends Record<string, any>> {
	get: <K extends keyof T>(key: K) => T[K];
	set: <K extends keyof T>(key: K, value: T[K] | ((prev: T[K]) => T[K])) => void;
	subscribe: <K extends keyof T>(key: K, callback: (value: T[K]) => void) => () => void;
	peek: <K extends keyof T>(key: K) => T[K];
	keys: () => (keyof T)[];
	values: () => T[keyof T][];
	entries: () => [keyof T, T[keyof T]][];
}

export function createStore<T extends Record<string, any>>(initialState: T): Store<T> {
	const signals: { [K in keyof T]: Signal<T[K]> } = {} as any;
	
	for (const key of Object.keys(initialState) as (keyof T)[]) {
		signals[key] = signal(initialState[key]);
	}
	
	return {
		get: <K extends keyof T>(key: K) => signals[key](),
		set: <K extends keyof T>(key: K, value: T[K] | ((prev: T[K]) => T[K])) => {
			signals[key].set(value);
		},
		subscribe: <K extends keyof T>(key: K, callback: (value: T[K]) => void) => {
			return signals[key].subscribe(callback);
		},
		peek: <K extends keyof T>(key: K) => signals[key].peek(),
		keys: () => Object.keys(signals) as (keyof T)[],
		values: () => Object.values(signals).map(s => s()),
		entries: () => Object.entries(signals).map(([k, s]) => [k, s()]) as [keyof T, T[keyof T]][],
	};
}

// ============================================================================
// Batch - batch multiple signal updates
// ============================================================================

let batchDepth = 0;
const batchedUpdates: Array<() => void> = [];

export function batch(fn: () => void): void {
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

// ============================================================================
// Utility: create a reactive array with mutation methods
// ============================================================================

export interface ReactiveArray<T> extends Array<T> {
	push: (...items: T[]) => number;
	pop: () => T | undefined;
	shift: () => T | undefined;
	unshift: (...items: T[]) => number;
	splice: (start: number, deleteCount?: number, ...items: T[]) => T[];
	sort: (compareFn?: (a: T, b: T) => number) => this;
	reverse: () => this;
	filter: (callback: (value: T, index: number, array: T[]) => boolean) => ReactiveArray<T>;
	map: <U>(callback: (value: T, index: number, array: T[]) => U) => ReactiveArray<U>;
	forEach: (callback: (value: T, index: number, array: T[]) => void) => void;
	find: (callback: (value: T, index: number, array: T[]) => boolean) => T | undefined;
	findIndex: (callback: (value: T, index: number, array: T[]) => boolean) => number;
	subscribe: (callback: (array: T[]) => void) => () => void;
}

export function reactiveArray<T>(initial: T[] = []): ReactiveArray<T> {
	const signal_ = signal<T[]>([...initial]);
	
	const arr = new Proxy([...initial], {
		get(target, prop) {
			if (prop === 'push') {
				return (...items: T[]) => {
					const newLength = target.push(...items);
					signal_.set([...target]);
					return newLength;
				};
			}
			if (prop === 'pop') {
				return () => {
					const result = target.pop();
					signal_.set([...target]);
					return result;
				};
			}
			if (prop === 'shift') {
				return () => {
					const result = target.shift();
					signal_.set([...target]);
					return result;
				};
			}
			if (prop === 'unshift') {
				return (...items: T[]) => {
					const newLength = target.unshift(...items);
					signal_.set([...target]);
					return newLength;
				};
			}
			if (prop === 'splice') {
				return (start: number, deleteCount?: number, ...items: T[]) => {
					const result = target.splice(start, deleteCount, ...items);
					signal_.set([...target]);
					return result;
				};
			}
			if (prop === 'sort') {
				return (compareFn?: (a: T, b: T) => number) => {
					target.sort(compareFn);
					signal_.set([...target]);
					return arr;
				};
			}
			if (prop === 'reverse') {
				return () => {
					target.reverse();
					signal_.set([...target]);
					return arr;
				};
			}
			if (prop === 'filter') {
				return (callback: (value: T, index: number, array: T[]) => boolean) => {
					return reactiveArray(target.filter(callback));
				};
			}
			if (prop === 'map') {
				return <U>(callback: (value: T, index: number, array: T[]) => U) => {
					return reactiveArray(target.map(callback));
				};
			}
			if (prop === 'forEach') {
				return (callback: (value: T, index: number, array: T[]) => void) => {
					target.forEach(callback);
				};
			}
			if (prop === 'find') {
				return (callback: (value: T, index: number, array: T[]) => boolean) => {
					return target.find(callback);
				};
			}
			if (prop === 'findIndex') {
				return (callback: (value: T, index: number, array: T[]) => boolean) => {
					return target.findIndex(callback);
				};
			}
			if (prop === 'subscribe') {
				return signal_.subscribe;
			}
			if (prop === 'length') {
				return target.length;
			}
			if (prop === Symbol.iterator) {
				return target[Symbol.iterator].bind(target);
			}
			// Array index access
			if (typeof prop === 'string' && /^\d+$/.test(prop)) {
				return target[parseInt(prop)];
			}
			return target[prop as keyof T[]];
		},
		set(target, prop, value) {
			if (typeof prop === 'string' && /^\d+$/.test(prop)) {
				target[parseInt(prop)] = value;
				signal_.set([...target]);
				return true;
			}
			if (prop === '_signal') {
				target[prop] = value;
				return true;
			}
			return false;
		},
	}) as ReactiveArray<T>;
	
	// Also expose the signal for direct access
	(arr as any)._signal = signal_;
	
	return arr;
}

// ============================================================================
// Persisted store - automatically saves to localStorage
// ============================================================================

export interface PersistedStore<T> extends Store<T> {
	save: () => void;
	load: () => void;
}

export function createPersistedStore<T extends Record<string, any>>(
	key: string,
	initialState: T
): PersistedStore<T> {
	const store = createStore(initialState);
	
	// Load from localStorage
	try {
		const saved = localStorage.getItem(key);
		if (saved) {
			const parsed = JSON.parse(saved);
			for (const key of Object.keys(parsed) as (keyof T)[]) {
				if (key in store) {
					store.set(key, parsed[key]);
				}
			}
		}
	} catch (e) {
		console.warn(`Failed to load persisted store ${key}:`, e);
	}
	
	// Auto-save on changes
	for (const key of Object.keys(initialState) as (keyof T)[]) {
		store.subscribe(key, (value) => {
			try {
				const current = store.entries().reduce((acc, [k, v]) => {
					acc[k] = v;
					return acc;
				}, {} as T);
				localStorage.setItem(key, JSON.stringify(current));
			} catch (e) {
				console.warn(`Failed to save persisted store ${key}:`, e);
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
				}, {} as T);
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
					for (const key of Object.keys(parsed) as (keyof T)[]) {
						if (key in store) {
							store.set(key, parsed[key]);
						}
					}
				}
			} catch (e) {
				console.warn(`Failed to load persisted store ${key}:`, e);
			}
		},
	};
}