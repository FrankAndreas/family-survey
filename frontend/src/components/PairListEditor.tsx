import { useTranslation } from 'react-i18next';
import type { PictureLimits } from '../pictures';
import { newPair, type FormPair } from '../surveyForm';
import { BUTTON_SECONDARY } from '../ui';
import PictureSlot from './PictureSlot';

type Props = {
    pairs: FormPair[];
    onChange: (pairs: FormPair[]) => void;
    limits: PictureLimits;
};

const SMALL = `${BUTTON_SECONDARY} !px-3 min-h-11`;

// The pairs of a picture survey: a row of two slots each, with the buttons to move and remove it
export default function PairListEditor({ pairs, onChange, limits }: Props) {
    const { t } = useTranslation();
    const set = (key: string, patch: Partial<FormPair>) => onChange(pairs.map((p) => (p.key === key ? { ...p, ...patch } : p)));
    const move = (from: number, by: number) => {
        const next = [...pairs];
        [next[from], next[from + by]] = [next[from + by], next[from]];
        onChange(next);
    };
    return (
        <div className="space-y-3">
            <ul className="space-y-4">
                {pairs.map((pair, i) => (
                    <li key={pair.key} className="space-y-2">
                        <div className="flex items-center justify-between gap-2">
                            <h3 className="font-medium">{t('form.pair', { n: i + 1 })}</h3>
                            <div className="flex gap-2">
                                <button type="button" className={SMALL} disabled={i === 0} aria-label={t('form.movePairUp', { n: i + 1 })} onClick={() => move(i, -1)}>
                                    <span aria-hidden>↑</span>
                                </button>
                                <button type="button" className={SMALL} disabled={i === pairs.length - 1} aria-label={t('form.movePairDown', { n: i + 1 })} onClick={() => move(i, 1)}>
                                    <span aria-hidden>↓</span>
                                </button>
                                <button type="button" className={SMALL} aria-label={t('form.removePair', { n: i + 1 })} onClick={() => onChange(pairs.filter((o) => o.key !== pair.key))}>
                                    <span aria-hidden>✕</span>
                                </button>
                            </div>
                        </div>
                        <div className="grid gap-3 sm:grid-cols-2">
                            <PictureSlot value={pair.a} onChange={(a) => set(pair.key, { a })} limits={limits} side="A" pairNumber={i + 1} />
                            <PictureSlot value={pair.b} onChange={(b) => set(pair.key, { b })} limits={limits} side="B" pairNumber={i + 1} />
                        </div>
                    </li>
                ))}
            </ul>
            <button type="button" className={BUTTON_SECONDARY} disabled={pairs.length >= limits.max_pairs} onClick={() => onChange([...pairs, newPair()])}>
                + {t('form.addPair')}
            </button>
        </div>
    );
}
