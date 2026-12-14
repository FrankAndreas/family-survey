import { groups } from './sections';
import type { PersonOut, ResultsOut } from './surveys';

export type YesNoCell = { yes: PersonOut[]; maybe: PersonOut[]; no: PersonOut[]; oldWording: PersonOut[] };
// A pair: how many chose A and B, and who
export type PairCell = { a: number; b: number; names: { a: PersonOut[]; b: PersonOut[] }; oldWording: PersonOut[] };
// null: the item wasn't in that round
export type Cell = YesNoCell | PairCell | null;
export const isPairCell = (cell: YesNoCell | PairCell): cell is PairCell => 'names' in cell;
// A pair's two pictures and labels (empty: none), as in the newest round it was in
export type PairInfo = { pictureA: string; pictureB: string; labelA: string; labelB: string };
// text: the newest wording; pair: only for a picture survey's rows; section: the heading it was under in the newest
// round it was in (null: none); cells in round order
export type Row = { itemId: number; text: string; pair: PairInfo | null; section: string | null; cells: Cell[] };

// The heading over each position of a round
function sectionAt(round: ResultsOut['rounds'][number]): (position: number) => string | null {
    const cut = groups(round.sections, round.items.length);
    return (position) => cut.find((g) => position >= g.from && position < g.to)?.section?.title ?? null;
}

const pairOf = (item: ResultsOut['rounds'][number]['items'][number]): PairInfo | null =>
    item.picture_a && item.picture_b
        ? { pictureA: item.picture_a, pictureB: item.picture_b, labelA: item.label_a ?? '', labelB: item.label_b ?? '' }
        : null;

const byName = (a: PersonOut, b: PersonOut) => a.name.localeCompare(b.name);

// Rows: the newest round's items in its order, then items only older rounds had, by their last round (newest first)
// and within it by position
export function buildRows(results: ResultsOut): Row[] {
    const rounds = results.rounds;
    // For each item: where it was last seen (round index, position) and its wording there
    const last = new Map<number, { round: number; position: number; text: string; pair: PairInfo | null; section: string | null }>();
    rounds.forEach((round, r) => {
        const section = sectionAt(round);
        round.items.forEach((item, position) =>
            last.set(item.item_id, { round: r, position, text: item.text, pair: pairOf(item), section: section(position) }),
        );
    });

    return [...last.entries()]
        .sort(([, a], [, b]) => b.round - a.round || a.position - b.position)
        .map(([itemId, { text, pair, section }]) => ({
            itemId,
            text,
            pair,
            section,
            cells: rounds.map((round): Cell => {
                if (!round.items.some((item) => item.item_id === itemId)) return null;
                const mine = round.answers.filter((a) => a.item_id === itemId);
                const people = (pick: (a: (typeof mine)[number]) => boolean) => mine.filter(pick).map((a) => a.person).sort(byName);
                if (pair) {
                    const side = people((a) => a.value === 'a');
                    const other = people((a) => a.value === 'b');
                    return { a: side.length, b: other.length, names: { a: side, b: other }, oldWording: people((a) => a.old_wording) };
                }
                return {
                    yes: people((a) => a.value === 'yes'),
                    maybe: people((a) => a.value === 'maybe'),
                    no: people((a) => a.value === 'no'),
                    oldWording: people((a) => a.old_wording),
                };
            }),
        }));
}
