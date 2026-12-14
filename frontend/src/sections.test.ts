import { describe, expect, it } from 'vitest';
import { addSection, canMoveItem, groups, moveItem, moveSection, removeSection, renameSection, onItemRemoved, type FormSection } from './sections';

const sec = (title: string, start: number, key = title): FormSection => ({ key, position: null, title, start });
const starts = (sections: FormSection[]) => sections.map((s) => [s.title, s.start]);

describe('moveItem', () => {
    it('moves an entry up across a heading into the section above, order unchanged', () => {
        // a b | c  (Y starts at 2): c up → Y starts at 3, so c joins X
        const out = moveItem(['a', 'b', 'c'], [sec('X', 0), sec('Y', 2)], 2, -1);
        expect(out.items).toEqual(['a', 'b', 'c']);
        expect(starts(out.sections)).toEqual([['X', 0], ['Y', 3]]);
    });
    it('moves an entry down across a heading into the section below', () => {
        const out = moveItem(['a', 'b', 'c'], [sec('X', 0), sec('Y', 2)], 1, 1);
        expect(out.items).toEqual(['a', 'b', 'c']);
        expect(starts(out.sections)).toEqual([['X', 0], ['Y', 1]]);
    });
    it('swaps within a section', () => {
        const out = moveItem(['a', 'b', 'c'], [sec('X', 0), sec('Y', 2)], 1, -1);
        expect(out.items).toEqual(['b', 'a', 'c']);
        expect(starts(out.sections)).toEqual([['X', 0], ['Y', 2]]);
    });
    it('passes one heading at a time: into the empty section above first', () => {
        // a | (E empty) | b : b up → into E
        const out = moveItem(['a', 'b'], [sec('E', 1), sec('F', 1)], 1, -1);
        expect(starts(out.sections)).toEqual([['E', 1], ['F', 2]]);
    });
    it('moves the first entry above the first heading', () => {
        const out = moveItem(['a', 'b'], [sec('X', 0)], 0, -1);
        expect(starts(out.sections)).toEqual([['X', 1]]);
    });
    it('knows when an entry can move', () => {
        expect(canMoveItem([sec('X', 0)], 2, 0, -1)).toBe(true);
        expect(canMoveItem([], 2, 0, -1)).toBe(false);
        expect(canMoveItem([], 2, 1, 1)).toBe(false);
        expect(canMoveItem([sec('Leer', 2)], 2, 1, 1)).toBe(true);
    });
});

describe('headings', () => {
    it('adds a heading at the end', () => {
        expect(starts(addSection([sec('X', 0)], 3))).toEqual([['X', 0], ['', 3]]);
    });
    it('removing a heading keeps its entries (they join the section above)', () => {
        const out = removeSection([sec('X', 0), sec('Y', 2)], 'Y');
        expect(starts(out)).toEqual([['X', 0]]);
    });
    it('renames', () => {
        expect(renameSection([sec('X', 0)], 'X', 'Essen')[0].title).toBe('Essen');
    });
    it('moves a heading up past one entry, never past another heading', () => {
        expect(starts(moveSection([sec('X', 0), sec('Y', 2)], 3, 'Y', -1))).toEqual([['X', 0], ['Y', 1]]);
        // Past the entry above it, leaving X empty, but never past X itself
        expect(starts(moveSection([sec('X', 0), sec('Y', 1)], 3, 'Y', -1))).toEqual([['X', 0], ['Y', 0]]);
        expect(starts(moveSection([sec('X', 0), sec('Y', 0)], 3, 'Y', -1))).toEqual([['X', 0], ['Y', 0]]);
        expect(starts(moveSection([sec('X', 0)], 3, 'X', -1))).toEqual([['X', 0]]);
        expect(starts(moveSection([sec('X', 0), sec('Y', 2)], 3, 'Y', 1))).toEqual([['X', 0], ['Y', 3]]);
        expect(starts(moveSection([sec('X', 0), sec('Y', 3)], 3, 'Y', 1))).toEqual([['X', 0], ['Y', 3]]);
    });
    it('shifts later headings when an entry is removed', () => {
        expect(starts(onItemRemoved([sec('X', 0), sec('Y', 2)], 1))).toEqual([['X', 0], ['Y', 1]]);
        expect(starts(onItemRemoved([sec('X', 0), sec('Y', 2)], 2))).toEqual([['X', 0], ['Y', 2]]);
    });
});

describe('groups', () => {
    it('one group without sections', () => {
        expect(groups([], 3)).toEqual([{ section: null, from: 0, to: 3 }]);
    });
    it('a leading group for entries before the first heading, empty sections included', () => {
        const x = sec('X', 1);
        const y = sec('Y', 3);
        const z = sec('Z', 3);
        expect(groups([x, y, z], 3)).toEqual([
            { section: null, from: 0, to: 1 },
            { section: x, from: 1, to: 3 },
            { section: y, from: 3, to: 3 },
            { section: z, from: 3, to: 3 },
        ]);
    });
});
