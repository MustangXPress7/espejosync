// 24.14-07: DOM delegation dispatch, moved verbatim from the shell's former
// dispatchDomEvent. The caller passes its actions Map; the shell keeps the
// click/change listeners at their historic registration point.

export function dispatchDomEvent(ev, actions) {
    const el = ev.target && ev.target.closest ? ev.target.closest('[data-action]') : null;
    if (!el) return;
    // Un checkbox o radio dispara `click` y `change` para UNA sola acción del
    // usuario; despachar en ambos pedía confirmación dos veces (p. ej. al
    // activar el modo servidor). `change` es el único despacho para estos
    // controles; los botones siguen usando `click`.
    if (ev.type === 'click' && el.matches && el.matches('input[type="checkbox"], input[type="radio"]')) return;
    const fn = actions.get(el.dataset.action);
    if (typeof fn === 'function') fn(ev);
}
