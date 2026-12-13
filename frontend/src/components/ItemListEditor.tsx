import { useTranslation } from 'react-i18next';
import { newItem, type FormItem } from '../surveyForm';
import { BUTTON_SECONDARY, INPUT } from '../ui';

type Props = {
    items: FormItem[];
    onChange: (items: FormItem[]) => void;
    // The open round: items can be reworded, but not added, removed or moved
    fixed?: boolean;
    // From the served schema; null while it loads (adding waits, as Save does)
    maxItems: number | null;
    // How many have already answered an item whose wording changed (0: no hint)
    answeredAfterChange?: (item: FormItem) => number;
};

const SMALL = `${BUTTON_SECONDARY} !px-3 min-h-11`;

export default function ItemListEditor({ items, onChange, fixed = false, maxItems, answeredAfterChange }: Props) {
    const { t } = useTranslation();
    const set = (key: string, text: string) => onChange(items.map((i) => (i.key === key ? { ...i, text } : i)));
    const move = (from: number, by: number) => {
        const next = [...items];
        [next[from], next[from + by]] = [next[from + by], next[from]];
        onChange(next);
    };
    return (
        <div className="space-y-2">
            <ul className="space-y-3">
                {items.map((item, i) => {
                    const answered = answeredAfterChange?.(item) ?? 0;
                    return (
                        <li key={item.key} className="space-y-1">
                            <div className="flex items-center gap-2">
                                <input
                                    className={INPUT}
                                    aria-label={t('form.item', { n: i + 1 })}
                                    value={item.text}
                                    // A code point can be two UTF-16 units, so the browser's maxLength would cut early: validate instead
                                    onChange={(e) => set(item.key, e.target.value)}
                                />
                                <button type="button" className={SMALL} disabled={fixed || i === 0} aria-label={t('form.moveUp', { n: i + 1 })} onClick={() => move(i, -1)}>
                                    <span aria-hidden>↑</span>
                                </button>
                                <button type="button" className={SMALL} disabled={fixed || i === items.length - 1} aria-label={t('form.moveDown', { n: i + 1 })} onClick={() => move(i, 1)}>
                                    <span aria-hidden>↓</span>
                                </button>
                                <button type="button" className={SMALL} disabled={fixed} aria-label={t('form.removeItem', { n: i + 1 })} onClick={() => onChange(items.filter((o) => o.key !== item.key))}>
                                    <span aria-hidden>✕</span>
                                </button>
                            </div>
                            {answered > 0 && (
                                <p role="status" className="text-sm text-warning">
                                    {t('form.answered', { count: answered })}
                                </p>
                            )}
                        </li>
                    );
                })}
            </ul>
            <button type="button" className={BUTTON_SECONDARY} disabled={fixed || maxItems === null || items.length >= maxItems} onClick={() => onChange([...items, newItem()])}>
                + {t('form.addItem')}
            </button>
            {fixed && <p className="text-sm text-muted">{t('form.fixedHint')}</p>}
        </div>
    );
}
