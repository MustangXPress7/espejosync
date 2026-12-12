// Pure, DOM-free HTML escaping helpers (22.12-review BL-02/BL-03, IN-01).
//
// escapeText covers text-node sinks (& < >). escapeAttr and the canonical
// escapeHtml cover double-quoted attribute values too (& < > " '): since
// 24.14-01 escapeHtml IS the complete variant, so it is safe both as text
// and inside attributes — the single escapeHtml home for every sink.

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

// Canonical escapeHtml (24.14-01): the ONE complete definition. Identical
// strength to escapeAttr, safe in text and attribute positions alike.
export function escapeHtml(value) {
    return String(value ?? '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}
