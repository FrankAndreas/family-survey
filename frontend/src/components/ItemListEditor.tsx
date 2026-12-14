import { useTranslation } from 'react-i18next';
import { addSection, canMoveItem, moveItem, onItemRemoved, type FormSection } from '../sections';
import { newItem, type FormItem } from '../surveyForm';
import SectionRow from './SectionRow';
import { BUTTON_SECONDARY, INPUT } from '../ui';

type Props = {
    items: FormItem[];
    // Headings over the items; they change together with them
    sections: FormSection[];
    onChange: (items: FormItem[], sections: FormSection[]) => void;
    // The open round: items can be reworded, but not added, removed or moved
    fixed?: boolean;
    // From the served schema; null while it loads (adding waits, as Save does)
    maxItems: number | null;
    maxSections: number | null;
    // How many have already answered an item whose wording changed (0: no hint)
    answeredAfterChange?: (item: FormItem) => number;
};

const SMALL = `${BUTTON_SECONDARY} !px-3 min-h-11`;

export default function ItemListEditor({ items, sections, onChange, fixed = false, maxItems, maxSections, answeredAfterChange }: Props) {
    const { t } = useTranslation();
    const set = (key: string, text: string) => onChange(items.map((i) => (i.key === key ? { ...i, text } : i)), sections);
    // Across a heading the item changes section and keeps its place
    const move = (from: number, by: -1 | 1) => {
        const next = moveItem(items, sections, from, by);
        onChange(next.items, next.sections);
    };
    const changeSections = (next: FormSection[]) => onChange(items, next);
    // The headings starting at one place in the list, as rows of the list itself (see SectionRow)
    const headings = (at: number) =>
        sections
            .filter((section) => section.start === at)
            .map((section) => <SectionRow key={section.key} section={section} sections={sections} length={items.length} fixed={fixed} onChange={changeSections} />);
    return (
        <div className="space-y-2">
            <ul className="space-y-3">
                {items.flatMap((item, i) => {
                    const answered = answeredAfterChange?.(item) ?? 0;
                    return [
                        ...headings(i),
                        <li key={item.key} className="space-y-1">
                            <div className="flex items-center gap-2">
                                <input
                                    className={INPUT}
                                    aria-label={t('form.item', { n: i + 1 })}
                                    value={item.text}
                                    // A code point can be two UTF-16 units, so the browser's maxLength would cut early: validate instead
                                    onChange={(e) => set(item.key, e.target.value)}
                                />
                                <button type="button" className={SMALL} disabled={fixed || !canMoveItem(sections, items.length, i, -1)} aria-label={t('form.moveUp', { n: i + 1 })} onClick={() => move(i, -1)}>
                                    <span aria-hidden>↑</span>
                                </button>
                                <button type="button" className={SMALL} disabled={fixed || !canMoveItem(sections, items.length, i, 1)} aria-label={t('form.moveDown', { n: i + 1 })} onClick={() => move(i, 1)}>
                                    <span aria-hidden>↓</span>
                                </button>
                                <button type="button" className={SMALL} disabled={fixed} aria-label={t('form.removeItem', { n: i + 1 })} onClick={() => onChange(items.filter((o) => o.key !== item.key), onItemRemoved(sections, i))}>
                                    <span aria-hidden>✕</span>
                                </button>
                            </div>
                            {answered > 0 && (
                                <p role="status" className="text-sm text-warning">
                                    {t('form.answered', { count: answered })}
                                </p>
                            )}
                        </li>,
                    ];
                })}
                {headings(items.length)}
            </ul>
            <div className="flex flex-wrap gap-2">
                <button type="button" className={BUTTON_SECONDARY} disabled={fixed || maxItems === null || items.length >= maxItems} onClick={() => onChange([...items, newItem()], sections)}>
                    + {t('form.addItem')}
                </button>
                <button type="button" className={BUTTON_SECONDARY} disabled={fixed || maxSections === null || sections.length >= maxSections} onClick={() => onChange(items, addSection(sections, items.length))}>
                    + {t('form.addSection')}
                </button>
            </div>
            {fixed && <p className="text-sm text-muted">{t('form.fixedHint')}</p>}
        </div>
    );
}
