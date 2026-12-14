import { useTranslation } from 'react-i18next';
import type { FormSection } from '../sections';
import { BUTTON_SECONDARY, INPUT } from '../ui';

type Props = {
    section: FormSection;
    // Its number among the headings, for the labels
    n: number;
    onRename: (title: string) => void;
    onMove: (by: -1 | 1) => void;
    onRemove: () => void;
    canMoveUp: boolean;
    canMoveDown: boolean;
    // The open round: a heading can be renamed, not moved, added or removed
    fixed?: boolean;
};

const SMALL = `${BUTTON_SECONDARY} !px-3 min-h-11`;

// A heading between the entries (or pairs) in the form: its title, and the buttons to move it past one entry or remove
// it (its entries stay, under the heading above)
export default function SectionHeading({ section, n, onRename, onMove, onRemove, canMoveUp, canMoveDown, fixed = false }: Props) {
    const { t } = useTranslation();
    return (
        <div className="flex items-center gap-2 border-b border-current/20 pb-2">
            <input
                className={`${INPUT} font-semibold`}
                aria-label={t('form.section', { n })}
                placeholder={t('form.sectionPlaceholder')}
                value={section.title}
                onChange={(e) => onRename(e.target.value)}
            />
            <button type="button" className={SMALL} disabled={fixed || !canMoveUp} aria-label={t('form.moveSectionUp', { n })} onClick={() => onMove(-1)}>
                <span aria-hidden>↑</span>
            </button>
            <button type="button" className={SMALL} disabled={fixed || !canMoveDown} aria-label={t('form.moveSectionDown', { n })} onClick={() => onMove(1)}>
                <span aria-hidden>↓</span>
            </button>
            <button type="button" className={SMALL} disabled={fixed} aria-label={t('form.removeSection', { n })} onClick={onRemove}>
                <span aria-hidden>✕</span>
            </button>
        </div>
    );
}
