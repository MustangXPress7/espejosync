// 25.8 review fix (MN-08): runtime unit tests for the pure file-explorer
// helpers. Unlike the static gate tests, these exercise the actual logic.
import { describe, it, expect } from 'vitest';
import {
    filesParentPathCore,
    filesIsValidEntryName,
    filesHasSiblingCollision,
    filesApplyCustomOrder,
    filesEntryVisible,
} from './files-core.js';

describe('files-core helpers (25.8 review fixes)', () => {
    it('filesParentPathCore returns server-relative parent folders', () => {
        expect(filesParentPathCore('/a.txt')).toBe('/');
        expect(filesParentPathCore('/dir/a.txt')).toBe('/dir');
        expect(filesParentPathCore('/a/b/c.txt')).toBe('/a/b');
        expect(filesParentPathCore('')).toBe('/');
    });

    it('filesIsValidEntryName rejects unsafe or ambiguous names', () => {
        for (const bad of ['', '  ', '.', '..', 'a/b', 'a\\b', 'con', 'CON.txt', 'nul', 'COM1.log', 'LPT9', 'a:b', 'a*b', 'a?b', 'bad.', 'tab\tname']) {
            expect(filesIsValidEntryName(bad), `expected invalid: ${JSON.stringify(bad)}`).toBe(false);
        }
        for (const good of ['clip.mp4', 'Escena 01 (final).mov', 'Informe v2.pdf', '.gitignore', 'ñandú.txt']) {
            expect(filesIsValidEntryName(good), `expected valid: ${JSON.stringify(good)}`).toBe(true);
        }
    });

    it('filesHasSiblingCollision compares case-insensitively', () => {
        expect(filesHasSiblingCollision(['a.txt', 'B.TXT'], 'b.txt')).toBe(true);
        expect(filesHasSiblingCollision(['a.txt'], 'b.txt')).toBe(false);
        expect(filesHasSiblingCollision([], 'b.txt')).toBe(false);
        expect(filesHasSiblingCollision(['a.txt'], '')).toBe(false);
    });

    it('filesApplyCustomOrder keeps directories above files', () => {
        const files = [
            { path: '/d1', is_dir: true },
            { path: '/f1', is_dir: false },
            { path: '/d2', is_dir: true },
            { path: '/f2', is_dir: false },
        ];
        // saved order places a file first; directories must still win.
        const ordered = filesApplyCustomOrder(files, ['/f2', '/d2', '/f1', '/d1']);
        expect(ordered.map(f => f.path)).toEqual(['/d2', '/d1', '/f2', '/f1']);
    });

    it('filesApplyCustomOrder sorts unknown paths after known ones within each group', () => {
        const files = [
            { path: '/dirNew', is_dir: true },
            { path: '/dirOld', is_dir: true },
            { path: '/new.txt', is_dir: false },
            { path: '/old.txt', is_dir: false },
        ];
        const ordered = filesApplyCustomOrder(files, ['/old.txt', '/dirOld']);
        expect(ordered.map(f => f.path)).toEqual(['/dirOld', '/dirNew', '/old.txt', '/new.txt']);
    });

    it('filesEntryVisible combines name filter and bulk search without overwriting', () => {
        const selected = new Set(['/report.txt', '/notes.txt']);
        const args = { name: 'report.txt', path: '/report.txt', selected };
        // name filter match, no bulk query
        expect(filesEntryVisible({ ...args, filterQuery: 'rep', bulkQuery: '' })).toBe(true);
        expect(filesEntryVisible({ ...args, filterQuery: 'zed', bulkQuery: '' })).toBe(false);
        // bulk query requires selection and name match
        expect(filesEntryVisible({ ...args, filterQuery: '', bulkQuery: 'rep' })).toBe(true);
        expect(filesEntryVisible({ ...args, filterQuery: '', bulkQuery: 'rep', selected: new Set() })).toBe(false);
        // both filters active are ANDed
        expect(filesEntryVisible({ ...args, filterQuery: 'rep', bulkQuery: 'rep' })).toBe(true);
        expect(filesEntryVisible({ ...args, filterQuery: 'notes', bulkQuery: 'rep' })).toBe(false);
    });
});
