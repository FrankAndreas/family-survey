import { useTranslation } from 'react-i18next';
import type { AnswerValue } from '../surveys';

// The answers of a yes/no survey (a picture survey's a/b are chosen by tapping a picture)
type YesNoValue = Exclude<AnswerValue, 'a' | 'b'>;

// Icon and word, never colour alone: the chosen one is also filled, and says so to screen readers (aria-pressed)
const CHOICES: { value: YesNoValue; icon: string }[] = [
    { value: 'yes', icon: '✓' },
    { value: 'maybe', icon: '?' },
    { value: 'no', icon: '✕' },
];

type Props = { value: AnswerValue | null; onChange: (value: AnswerValue) => void; itemText: string };

export default function AnswerButtons({ value, onChange, itemText }: Props) {
    const { t } = useTranslation();
    return (
        // Named after the item, so a screen reader knows which item "Ja" answers
        <div role="group" aria-label={itemText} className="grid grid-cols-3 gap-2">
            {CHOICES.map((choice) => {
                const chosen = value === choice.value;
                return (
                    <button
                        key={choice.value}
                        type="button"
                        aria-pressed={chosen}
                        onClick={() => onChange(choice.value)}
                        className={`flex min-h-12 items-center justify-center gap-2 rounded-lg border px-3 py-2 font-medium focus:outline-none focus:ring-2 focus:ring-accent ${
                            chosen ? 'border-accent bg-accent text-page' : 'border-line-strong hover:bg-hover'
                        }`}
                    >
                        <span aria-hidden>{choice.icon}</span>
                        {t(`answer.${choice.value}`)}
                    </button>
                );
            })}
        </div>
    );
}
