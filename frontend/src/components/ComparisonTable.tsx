import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { isPairCell, type PairCell, type Row, type YesNoCell } from '../comparison';
import { formatMoment } from '../format';
import { pictureUrl } from '../pictures';
import type { ResultsOut } from '../surveys';
import { BUTTON_SECONDARY, CARD, CARD_BOX } from '../ui';
import Modal from './Modal';

type Props = { rounds: ResultsOut['rounds']; rows: Row[] };
// As the item was in the round of the cell: title (a pair without labels by its place there) and a pair's labels
type Picked = { title: string; labels: { a: string; b: string }; round: number; cell: YesNoCell | PairCell };

const ANSWERS = [
    { value: 'yes', icon: '✓' },
    { value: 'maybe', icon: '?' },
    { value: 'no', icon: '✕' },
] as const;

// Items as rows, rounds as columns; sideways scrolling with the item column fixed, newest round in view
export default function ComparisonTable({ rounds, rows }: Props) {
    const { t } = useTranslation();
    const scroller = useRef<HTMLDivElement>(null);
    const [picked, setPicked] = useState<Picked | null>(null);

    useEffect(() => {
        const el = scroller.current;
        if (el) el.scrollTo({ left: el.scrollWidth });
    }, [rounds.length]);

    return (
        <section aria-label={t('results.comparison')} className="space-y-2">
            <p className="text-sm text-muted">{t(rows.some((row) => row.pair) ? 'results.legendPairs' : 'results.legend')}</p>
            <div ref={scroller} className={`${CARD_BOX} overflow-x-auto`}>
                <table className="w-full border-collapse text-left">
                    <thead>
                        <tr>
                            <th scope="col" className="sticky left-0 z-10 min-w-32 bg-card p-3 font-medium">
                                {t('results.item')}
                            </th>
                            {rounds.map((round) => (
                                <th key={round.number} scope="col" className="min-w-28 p-3 text-center font-medium">
                                    {t('results.roundHeading', { round: round.number })}
                                    <span className="block text-xs font-normal text-muted">{formatMoment(round.opened_at)}</span>
                                    <span className="block text-xs font-normal text-muted">
                                        {t('results.progress', { submitted: round.submitted, total: round.total })}
                                    </span>
                                </th>
                            ))}
                        </tr>
                    </thead>
                    <tbody>
                        {rows.map((row, index) => {
                            // The item as it was in round r: its wording, labels and place there
                            const pick = (r: number, cell: YesNoCell | PairCell): Picked => {
                                const items = rounds[r].items;
                                const position = items.findIndex((item) => item.item_id === row.itemId);
                                const item = items[position];
                                return {
                                    title: row.pair ? item.text || t('form.pair', { n: position + 1 }) : item.text,
                                    labels: { a: item.label_a ?? '', b: item.label_b ?? '' },
                                    round: rounds[r].number,
                                    cell,
                                };
                            };
                            // A heading where the section changes; an item asked last without one, after a section, is set apart
                            // so it never reads as part of the section above
                            const before = index > 0 ? rows[index - 1].section : null;
                            const title = row.section ?? (before !== null ? t('results.noSection') : null);
                            return [
                                title !== null && (index === 0 || before !== row.section) && (
                                    <tr key={`section-${row.itemId}`} className="border-t border-line-strong">
                                        <th scope="colgroup" colSpan={rounds.length + 1} className="bg-card p-3 pt-5 text-left text-lg font-semibold">
                                            {/* The cell spans every round, so the title itself sticks to stay in view when scrolled */}
                                            <span className="sticky left-3 inline-block">{title}</span>
                                        </th>
                                    </tr>
                                ),
                            <tr key={row.itemId} className="border-t border-line">
                                <th scope="row" className="sticky left-0 z-10 bg-card p-3 font-medium">
                                    {row.pair ? <PairHeading pair={row.pair} /> : row.text}
                                </th>
                                {row.cells.map((cell, r) => (
                                    <td key={rounds[r].number} className="p-1 text-center">
                                        {cell ? (
                                            <button
                                                type="button"
                                                className="min-h-12 w-full rounded-lg px-3 hover:bg-hover focus:outline-none focus:ring-2 focus:ring-accent"
                                                aria-label={
                                                    isPairCell(cell)
                                                        ? t('results.pairCellLabel', { a: cell.a, b: cell.b })
                                                        : t('results.cellLabel', { yes: cell.yes.length, maybe: cell.maybe.length, no: cell.no.length })
                                                }
                                                onClick={() => setPicked(pick(r, cell))}
                                            >
                                                {isPairCell(cell) ? <PairCount cell={cell} /> : `${cell.yes.length}·${cell.maybe.length}·${cell.no.length}`}
                                            </button>
                                        ) : (
                                            <span title={t('results.notInRound')} className="text-muted">
                                                –
                                            </span>
                                        )}
                                    </td>
                                ))}
                            </tr>,
                            ];
                        })}
                    </tbody>
                </table>
            </div>
            {picked && <Names picked={picked} onClose={() => setPicked(null)} />}
        </section>
    );
}

// A pair's two pictures as small thumbnails with their labels (Bild A / Bild B where there is none)
function PairHeading({ pair }: { pair: NonNullable<Row['pair']> }) {
    const { t } = useTranslation();
    return (
        <span className="flex gap-2">
            {(['A', 'B'] as const).map((side) => (
                <span key={side} className="block w-16 text-center text-sm font-normal">
                    <img src={pictureUrl(side === 'A' ? pair.pictureA : pair.pictureB, 'thumb')} alt="" loading="lazy" className="aspect-square w-full rounded object-cover" />
                    {(side === 'A' ? pair.labelA : pair.labelB) || t('pictures.alt', { side })}
                </span>
            ))}
        </span>
    );
}

// "3 : 1" (A : B), the larger number bold; an even count has none
function PairCount({ cell }: { cell: PairCell }) {
    const number = (count: number, other: number) => (count > other ? <strong>{count}</strong> : count);
    return (
        <>
            {number(cell.a, cell.b)} : {number(cell.b, cell.a)}
        </>
    );
}

// The names per answer of one cell; people who answered before a rewording are marked
function Names({ picked, onClose }: { picked: Picked; onClose: () => void }) {
    const { t } = useTranslation();
    const { title, labels, round, cell } = picked;
    const old = new Set(cell.oldWording.map((p) => p.id));
    const groups = isPairCell(cell)
        ? (['a', 'b'] as const).map((side) => ({
              key: side,
              icon: '',
              title: labels[side] || t('pictures.alt', { side: side.toUpperCase() }),
              people: cell.names[side],
          }))
        : ANSWERS.map(({ value, icon }) => ({ key: value, icon, title: t(`answer.${value}`), people: cell[value] }));
    return (
        <Modal
            label={t('results.namesTitle', { item: title, round })}
            onClose={onClose}
            overlayClassName="fixed inset-0 z-20 flex items-end justify-center bg-page/80 p-4 sm:items-center"
            className={`${CARD} w-full max-w-sm space-y-3 bg-card`}
        >
            <h2 className="text-lg font-bold">{t('results.namesTitle', { item: title, round })}</h2>
            {groups.map(({ key, icon, title: heading, people }) => (
                <div key={key}>
                    <h3 className="font-medium">
                        {icon && <span aria-hidden>{icon} </span>}
                        {heading}
                    </h3>
                    {people.length === 0 ? (
                        <p className="text-sm text-muted">{t('results.noOne')}</p>
                    ) : (
                        <ul className="text-sm">
                            {people.map((person) => (
                                <li key={person.id}>{old.has(person.id) ? t('results.oldWording', { name: person.name }) : person.name}</li>
                            ))}
                        </ul>
                    )}
                </div>
            ))}
            <button type="button" className={BUTTON_SECONDARY} onClick={onClose}>
                {t('results.closeNames')}
            </button>
        </Modal>
    );
}
