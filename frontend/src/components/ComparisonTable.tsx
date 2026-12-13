import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Cell, Row } from '../comparison';
import { formatMoment } from '../format';
import type { ResultsOut } from '../surveys';
import { BUTTON_SECONDARY, CARD, CARD_BOX } from '../ui';
import Modal from './Modal';

type Props = { rounds: ResultsOut['rounds']; rows: Row[] };
type Picked = { row: Row; round: number; cell: NonNullable<Cell> };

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
            <p className="text-sm text-muted">{t('results.legend')}</p>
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
                        {rows.map((row) => (
                            <tr key={row.itemId} className="border-t border-line">
                                <th scope="row" className="sticky left-0 z-10 bg-card p-3 font-medium">
                                    {row.text}
                                </th>
                                {row.cells.map((cell, r) => (
                                    <td key={rounds[r].number} className="p-1 text-center">
                                        {cell ? (
                                            <button
                                                type="button"
                                                className="min-h-12 w-full rounded-lg px-3 hover:bg-hover focus:outline-none focus:ring-2 focus:ring-accent"
                                                aria-label={t('results.cellLabel', { yes: cell.yes.length, maybe: cell.maybe.length, no: cell.no.length })}
                                                onClick={() => setPicked({ row, round: rounds[r].number, cell })}
                                            >
                                                {cell.yes.length}·{cell.maybe.length}·{cell.no.length}
                                            </button>
                                        ) : (
                                            <span title={t('results.notInRound')} className="text-muted">
                                                –
                                            </span>
                                        )}
                                    </td>
                                ))}
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
            {picked && <Names picked={picked} onClose={() => setPicked(null)} />}
        </section>
    );
}

// The names per answer of one cell; people who answered before a rewording are marked
function Names({ picked, onClose }: { picked: Picked; onClose: () => void }) {
    const { t } = useTranslation();
    const { row, round, cell } = picked;
    const old = new Set(cell.oldWording.map((p) => p.id));
    return (
        <Modal
            label={t('results.namesTitle', { item: row.text, round })}
            onClose={onClose}
            overlayClassName="fixed inset-0 z-20 flex items-end justify-center bg-page/80 p-4 sm:items-center"
            className={`${CARD} w-full max-w-sm space-y-3 bg-card`}
        >
            <h2 className="text-lg font-bold">{t('results.namesTitle', { item: row.text, round })}</h2>
            {ANSWERS.map(({ value, icon }) => (
                <div key={value}>
                    <h3 className="font-medium">
                        <span aria-hidden>{icon} </span>
                        {t(`answer.${value}`)}
                    </h3>
                    {cell[value].length === 0 ? (
                        <p className="text-sm text-muted">{t('results.noOne')}</p>
                    ) : (
                        <ul className="text-sm">
                            {cell[value].map((person) => (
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
