// 25.8 review fixes: pure, DOM-free helpers for the file explorer. Kept in a
// separate module so they can be unit-tested at runtime (node env) without
// pulling the whole shell bundle.

// filesParentPath returns the server-relative parent folder of a path.
export function filesParentPathCore(path) {
    const idx = (path || '').lastIndexOf('/');
    return idx <= 0 ? '/' : path.slice(0, idx);
}

// filesIsValidEntryName rejects names that would be illegal or ambiguous on
// the supported platforms (path separators, "." / "..", control characters,
// Windows-invalid characters, trailing dot/space and Windows reserved device
// names). It is a UX guard; pathguard on the server remains authoritative.
export function filesIsValidEntryName(name) {
    const n = String(name == null ? '' : name).trim();
    if (!n || n === '.' || n === '..') return false;
    if (n.includes('/') || n.includes('\\')) return false;
    if (/[\x00-\x1f\x7f]/.test(n)) return false;
    if (/[<>:"|?*]/.test(n)) return false;
    if (/[. ]$/.test(n)) return false;
    const base = n.split('.')[0].toUpperCase();
    if (/^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$/.test(base)) return false;
    return true;
}

// filesHasSiblingCollision checks whether a new leaf name matches an existing
// sibling case-insensitively (Windows semantics). Callers must exclude the
// source entry itself so a case-only rename stays allowed.
export function filesHasSiblingCollision(siblingNames, newName) {
    const target = String(newName || '').trim().toLowerCase();
    if (!target) return false;
    return (siblingNames || []).some(n => String(n || '').trim().toLowerCase() === target);
}

// filesApplyCustomOrder applies the local visual order while preserving the
// directories-first invariant: directories are ordered among themselves by the
// saved order, then files are ordered by the saved order; unknown paths sort
// after known ones.
export function filesApplyCustomOrder(files, order) {
    if (!Array.isArray(order) || order.length === 0) return files;
    const index = new Map(order.map((p, i) => [p, i]));
    return files.slice().sort((a, b) => {
        if (!!a.is_dir !== !!b.is_dir) return a.is_dir ? -1 : 1;
        const ai = index.has(a.path) ? index.get(a.path) : Number.MAX_SAFE_INTEGER;
        const bi = index.has(b.path) ? index.get(b.path) : Number.MAX_SAFE_INTEGER;
        return ai - bi;
    });
}

// filesEntryVisible is the single visibility predicate combining the name
// filter (view-only) and the selection-scoped bulk search. Both are ANDed so
// each filter respects the other instead of one overwriting the other's
// style.display.
export function filesEntryVisible({ name, path, filterQuery, bulkQuery, selected }) {
    const lowerName = String(name || '').toLowerCase();
    const fq = String(filterQuery || '').trim().toLowerCase();
    const bq = String(bulkQuery || '').trim().toLowerCase();
    if (fq && !lowerName.includes(fq)) return false;
    if (bq) {
        if (!selected || !selected.has(path)) return false;
        if (!lowerName.includes(bq)) return false;
    }
    return true;
}
