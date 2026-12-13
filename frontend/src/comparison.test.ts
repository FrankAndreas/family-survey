import { describe, expect, it } from 'vitest';
import { buildRows } from './comparison';
import { results, threeRounds } from './pages/Results.test-helper';

const names = (people: { name: string }[]) => people.map((p) => p.name);

describe('buildRows', () => {
    it('an item missing in round 1 has null there', () => {
        const kino = buildRows(results).find((r) => r.itemId === 13)!;
        expect(kino.cells[0]).toBeNull();
        expect(names(kino.cells[1]!.maybe)).toEqual(['Lena']);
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
        expect(names(wandern.cells[0]!.yes)).toEqual(['Lena', 'Tim']);
        expect(names(wandern.cells[0]!.maybe)).toEqual(['Mia']);
        expect(wandern.cells[0]!.no).toEqual([]);
        const see = buildRows(results).find((r) => r.itemId === 11)!;
        expect(names(see.cells[1]!.no)).toEqual(['Lena']);
        expect(names(see.cells[1]!.oldWording)).toEqual(['Lena']);
        expect(see.cells[0]!.oldWording).toEqual([]);
    });

    it('a present item nobody answered is an empty cell, not null', () => {
        const pizza = buildRows(threeRounds).find((r) => r.itemId === 14)!;
        expect(pizza.cells[2]).toEqual({ yes: [], maybe: [], no: [], oldWording: [] });
    });
});
