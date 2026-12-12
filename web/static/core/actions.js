// 24.14-02 (D-24.14-05): per-feature delegated data-action dispatch.
//
// The dispatch body is transplanted verbatim from app.js's former central
// dispatchDomEvent: resolve the closest [data-action], skip checkbox/radio
// on `click` (their single dispatch is `change` — dispatching both asked
// for confirmation twice, e.g. server mode), look the key up in the
// handlers Map and call it with the raw event, ev.target untouched so
// handlers keep reading checked/value/parentElement from the real control.
//
// Each call installs one `click` and one `change` listener on document for
// that handlers Map. The Map is held by reference, so keys added after
// start-up (the old act_138/139 late `.set()` precedent) resolve without
// re-registering. Starting twice with the same Map is a no-op (module
// guard, inbox-parking pattern) — a second init can never double-dispatch.
//
// Do NOT copy the guardless delegation of conflict-modal.js: this helper
// is the only per-feature click/change delegation.
const startedMaps = new WeakSet();

export function delegateActions(handlers) {
	if (!handlers || typeof handlers.get !== 'function') return;
	if (startedMaps.has(handlers)) return;
	startedMaps.add(handlers);

	const dispatch = (ev) => {
		const el = ev.target && ev.target.closest ? ev.target.closest('[data-action]') : null;
		if (!el) return;
		// Un checkbox o radio dispara `click` y `change` para UNA sola acción del
		// usuario; despachar en ambos pedía confirmación dos veces (p. ej. al
		// activar el modo servidor). `change` es el único despacho para estos
		// controles; los botones siguen usando `click`.
		if (ev.type === 'click' && el.matches && el.matches('input[type="checkbox"], input[type="radio"]')) return;
		const fn = handlers.get(el.dataset.action);
		if (typeof fn === 'function') fn(ev);
	};

	document.addEventListener('click', dispatch);
	document.addEventListener('change', dispatch);
}
