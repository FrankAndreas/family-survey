import type { PersonOut, ResultsOut } from './surveys';

// null: the item wasn't in that round
export type Cell = { yes: PersonOut[]; maybe: PersonOut[]; no: PersonOut[]; oldWording: PersonOut[] } | null;
// text: the newest wording; cells in round order
export type Row = { itemId: number; text: string; cells: Cell[] };

const byName = (a: PersonOut, b: PersonOut) => a.name.localeCompare(b.name);

// Rows: the newest round's items in its order, then items only older rounds had, by their last round (newest first)
// and within it by position
export function buildRows(results: ResultsOut): Row[] {
    const rounds = results.rounds;
    // For each item: where it was last seen (round index, position) and its wording there
    const last = new Map<number, { round: number; position: number; text: string }>();
    rounds.forEach((round, r) => round.items.forEach((item, position) => last.set(item.item_id, { round: r, position, text: item.text })));

    return [...last.entries()]
        .sort(([, a], [, b]) => b.round - a.round || a.position - b.position)
        .map(([itemId, { text }]) => ({
            itemId,
            text,
            cells: rounds.map((round): Cell => {
                if (!round.items.some((item) => item.item_id === itemId)) return null;
                const mine = round.answers.filter((a) => a.item_id === itemId);
                const people = (pick: (a: (typeof mine)[number]) => boolean) => mine.filter(pick).map((a) => a.person).sort(byName);
                return {
                    yes: people((a) => a.value === 'yes'),
                    maybe: people((a) => a.value === 'maybe'),
                    no: people((a) => a.value === 'no'),
                    oldWording: people((a) => a.old_wording),
                };
            }),
        }));
}
