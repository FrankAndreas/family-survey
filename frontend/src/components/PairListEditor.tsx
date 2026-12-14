import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import type { PictureLimits } from '../pictures';
import { addSection, canMoveItem, moveItem, onItemRemoved, type FormSection } from '../sections';
import { newPair, type FormPair } from '../surveyForm';
import SectionRow from './SectionRow';
import { BUTTON_SECONDARY } from '../ui';
import PictureSlot from './PictureSlot';

type Props = {
    pairs: FormPair[];
    // Headings over the pairs; they change together with them
    sections: FormSection[];
    onChange: (pairs: FormPair[], sections: FormSection[]) => void;
    limits: PictureLimits;
    maxSections: number | null;
    // Open round: the pictures stay, pairs can't be added, removed or moved; only labels change
    locked?: boolean;
    // How many have answered a pair whose labels changed (0: no hint)
    answeredAfterChange?: (pair: FormPair) => number;
};

const SMALL = `${BUTTON_SECONDARY} !px-3 min-h-11`;

// The pairs of a picture survey: a row of two slots each, with the buttons to move and remove it
export default function PairListEditor({ pairs, sections, onChange, limits, maxSections, locked = false, answeredAfterChange }: Props) {
    const { t } = useTranslation();
    // The newest pairs and headings, also between two changes before the next render (two pictures of a pair can
    // arrive together)
    const latest = useRef({ pairs, sections });
    useEffect(() => {
        latest.current = { pairs, sections };
    });
    // Either part left out: the newest of it
    const change = (nextPairs?: FormPair[], nextSections?: FormSection[]) => {
        const next = { pairs: nextPairs ?? latest.current.pairs, sections: nextSections ?? latest.current.sections };
        latest.current = next;
        onChange(next.pairs, next.sections);
    };
    const set = (key: string, patch: Partial<FormPair>) => change(latest.current.pairs.map((p) => (p.key === key ? { ...p, ...patch } : p)));
    // Across a heading the pair changes section and keeps its place
    const move = (from: number, by: -1 | 1) => {
        const next = moveItem(latest.current.pairs, latest.current.sections, from, by);
        change(next.items, next.sections);
    };
    const changeSections = (next: FormSection[]) => change(undefined, next);
    // The headings starting at one place in the list, as rows of the list itself (see SectionRow)
    const headings = (at: number) =>
        sections
            .filter((section) => section.start === at)
            .map((section) => <SectionRow key={section.key} section={section} sections={sections} length={pairs.length} fixed={locked} onChange={changeSections} />);
    return (
        <div className="space-y-3">
            <ul className="space-y-4">
                {pairs.flatMap((pair, i) => [
                    ...headings(i),
                    <li key={pair.key} className="space-y-2">
                        <div className="flex items-center justify-between gap-2">
                            <h3 className="font-medium">{t('form.pair', { n: i + 1 })}</h3>
                            {!locked && (
                            <div className="flex gap-2">
                                <button type="button" className={SMALL} disabled={!canMoveItem(sections, pairs.length, i, -1)} aria-label={t('form.movePairUp', { n: i + 1 })} onClick={() => move(i, -1)}>
                                    <span aria-hidden>↑</span>
                                </button>
                                <button type="button" className={SMALL} disabled={!canMoveItem(sections, pairs.length, i, 1)} aria-label={t('form.movePairDown', { n: i + 1 })} onClick={() => move(i, 1)}>
                                    <span aria-hidden>↓</span>
                                </button>
                                <button type="button" className={SMALL} aria-label={t('form.removePair', { n: i + 1 })} onClick={() => change(latest.current.pairs.filter((o) => o.key !== pair.key), onItemRemoved(latest.current.sections, i))}>
                                    <span aria-hidden>✕</span>
                                </button>
                            </div>
                            )}
                        </div>
                        <div className="grid gap-3 sm:grid-cols-2">
                            <PictureSlot value={pair.a} onChange={(a) => set(pair.key, { a })} limits={limits} side="A" pairNumber={i + 1} carried={pair.itemId !== null} locked={locked} />
                            <PictureSlot value={pair.b} onChange={(b) => set(pair.key, { b })} limits={limits} side="B" pairNumber={i + 1} carried={pair.itemId !== null} locked={locked} />
                        </div>
                        {(answeredAfterChange?.(pair) ?? 0) > 0 && (
                            <p className="text-sm text-warning">{t('form.answered', { count: answeredAfterChange!(pair) })}</p>
                        )}
                    </li>,
                ])}
                {headings(pairs.length)}
            </ul>
            {locked ? (
                <p className="text-sm text-muted">{t('form.picturesFixed')}</p>
            ) : (
            <div className="flex flex-wrap gap-2">
                <button type="button" className={BUTTON_SECONDARY} disabled={pairs.length >= limits.max_pairs} onClick={() => change([...latest.current.pairs, newPair()])}>
                    + {t('form.addPair')}
                </button>
                <button
                    type="button"
                    className={BUTTON_SECONDARY}
                    disabled={maxSections === null || sections.length >= maxSections}
                    onClick={() => change(latest.current.pairs, addSection(latest.current.sections, latest.current.pairs.length))}
                >
                    + {t('form.addSection')}
                </button>
            </div>
            )}
        </div>
    );
}
