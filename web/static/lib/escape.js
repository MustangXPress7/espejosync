// Pure, DOM-free HTML escaping helpers (22.12-review BL-02/BL-03, IN-01).
//
// escapeText is the node-testable parity twin of the DOM-idiom escapeHtml
// (`div.textContent = text; div.innerHTML`): the HTML fragment serializer
// escapes & < > (plus nbsp, which never appears in our sinks). Sinks that
// must be covered by vitest (no DOM in the node runner) use this; the
// browser-only escapeHtml stays for every other call site.
//
// escapeAttr covers double-quoted HTML attribute values: & < > " '.
// escapeHtml alone is NOT safe inside attributes (IN-01).

export function escapeText(value) {
    return String(value ?? '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;');
}

export function escapeAttr(value) {
    return String(value ?? '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}
