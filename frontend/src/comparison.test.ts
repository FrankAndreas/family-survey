import { describe, expect, it } from 'vitest';
import { buildRows, type PairCell, type YesNoCell } from './comparison';
import { FOOD, OUT, results, sectionedRounds, threeRounds } from './pages/Results.test-helper';
import { pictureResults } from './pages/Pictures.test-helper';

// A yes/no survey's cell
const yn = (cell: unknown) => cell as YesNoCell;
const names = (people: { name: string }[]) => people.map((p) => p.name);

describe('buildRows', () => {
    it('an item missing in round 1 has null there', () => {
        const kino = buildRows(results).find((r) => r.itemId === 13)!;
        expect(kino.cells[0]).toBeNull();
        expect(names(yn(kino.cells[1]).maybe)).toEqual(['Lena']);
    });

    it('a reworded item is one row with the newest text', () => {
        const rows = buildRows(results);
        expect(rows.filter((r) => r.itemId === 11)).toHaveLength(1);
        expect(rows.find((r) => r.itemId === 11)!.text).toBe('See');
    });

    it('an item dropped later comes after the newest items, with null in the later round', () => {
        const rows = buildRows(threeRounds);
        // Round 3 in its order, then the items last seen in round 2 (by position), then round 1
        expect(rows.map((r) => r.itemId)).toEqual([14, 10, 11, 13, 12]);
        const zoo = rows.find((r) => r.itemId === 12)!;
        expect(zoo.cells[2]).toBeNull();
        expect(zoo.cells[1]).toBeNull();
        expect(zoo.text).toBe('Zoo');
    });

    it('lists people per answer sorted by name, and who answered the old wording', () => {
        const wandern = buildRows(results).find((r) => r.itemId === 10)!;
        expect(names(yn(wandern.cells[0]).yes)).toEqual(['Lena', 'Tim']);
        expect(names(yn(wandern.cells[0]).maybe)).toEqual(['Mia']);
        expect(yn(wandern.cells[0]).no).toEqual([]);
        const see = buildRows(results).find((r) => r.itemId === 11)!;
        expect(names(yn(see.cells[1]).no)).toEqual(['Lena']);
        expect(names(see.cells[1]!.oldWording)).toEqual(['Lena']);
        expect(see.cells[0]!.oldWording).toEqual([]);
    });

    it('a present item nobody answered is an empty cell, not null', () => {
        const pizza = buildRows(threeRounds).find((r) => r.itemId === 14)!;
        expect(pizza.cells[2]).toEqual({ yes: [], maybe: [], no: [], oldWording: [] });
    });
});

describe('buildRows for picture surveys', () => {
    const rows = buildRows(pictureResults);

    it('a pair row carries the pictures and labels of the newest round it appeared in', () => {
        const strandBerge = rows.find((r) => r.itemId === 20)!;
        expect(strandBerge.pair).toEqual({ pictureA: 'p-strand', pictureB: 'p-berge', labelA: 'Meer', labelB: 'Berge' });
        expect(rows.find((r) => r.itemId === 22)!.pair).toEqual({ pictureA: 'p-katze', pictureB: 'p-hund', labelA: '', labelB: '' });
        expect(buildRows(results)[0].pair).toBeNull();
    });

    it('cells count A and B with the names per side', () => {
        const cell = rows.find((r) => r.itemId === 20)!.cells[0] as PairCell;
        expect([cell.a, cell.b]).toEqual([3, 1]);
        expect(names(cell.names.a)).toEqual(['Lena', 'Mia', 'Tim']);
        expect(names(cell.names.b)).toEqual(['Admin']);
        const second = rows.find((r) => r.itemId === 20)!.cells[1] as PairCell;
        expect([second.a, second.b]).toEqual([0, 1]);
        expect(names(second.oldWording)).toEqual(['Lena']);
    });

    it('a pair replaced in round 2 ends its row after round 1', () => {
        expect(rows.map((r) => r.itemId)).toEqual([20, 23, 22]);
        expect(rows.find((r) => r.itemId === 22)!.cells[1]).toBeNull();
        expect(rows.find((r) => r.itemId === 23)!.cells[0]).toBeNull();
    });
});

describe('buildRows with sections', () => {
    it('groups rows by latest section: each item under the heading it had in the last round it was in', () => {
        const rows = buildRows(sectionedRounds);
        expect(rows.map((r) => [r.itemId, r.section])).toEqual([
            [14, FOOD],
            [10, FOOD],
            [11, OUT],
            [13, OUT],
            [12, null],
        ]);
    });
    it('no headings without sections', () => {
        expect(buildRows(results).every((r) => r.section === null)).toBe(true);
    });
});
