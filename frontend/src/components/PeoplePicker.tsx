import { useTranslation } from 'react-i18next';
import type { PersonOut } from '../surveys';

export type Choosable = PersonOut & {
    // Can't be unticked (has submitted) or ticked (no longer part of it): shown, but disabled
    locked?: 'submitted' | 'inactive';
};

type Props = { people: Choosable[]; selected: number[]; onChange: (selected: number[]) => void };

// Name chips with the person's colour as a dot; ticked ones are filled and say so (aria-pressed), not by colour alone
export default function PeoplePicker({ people, selected, onChange }: Props) {
    const { t } = useTranslation();
    const toggle = (id: number) => onChange(selected.includes(id) ? selected.filter((i) => i !== id) : [...selected, id]);
    return (
        <ul className="flex flex-wrap gap-2">
            {people.map((person) => {
                const on = selected.includes(person.id);
                return (
                    <li key={person.id}>
                        <button
                            type="button"
                            aria-pressed={on}
                            disabled={Boolean(person.locked)}
                            onClick={() => toggle(person.id)}
                            className={`flex min-h-11 items-center gap-2 rounded-full border px-4 py-2 focus:outline-none focus:ring-2 focus:ring-accent disabled:opacity-60 ${
                                on ? 'border-accent bg-accent/25 font-medium' : 'border-line-strong hover:bg-hover'
                            }`}
                        >
                            <span
                                data-testid="person-dot"
                                aria-hidden
                                className="inline-block size-3 rounded-full border border-line-strong bg-muted"
                                style={person.color ? { backgroundColor: person.color } : undefined}
                            />
                            {on && <span aria-hidden>✓</span>}
                            {person.name}
                            {person.locked && (
                                <span className="text-xs text-muted">
                                    ({t(person.locked === 'submitted' ? 'form.hasSubmitted' : 'form.inactive')})
                                </span>
                            )}
                        </button>
                    </li>
                );
            })}
        </ul>
    );
}
