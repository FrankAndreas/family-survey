import { useId, useState } from 'react';
import { pictureCategories } from '../pictures';
import { INPUT } from '../ui';

type Props = { label: string; value: string; onChange: (value: string) => void; onBlur?: () => void };

// A category field with the owner's existing categories as suggestions (loaded when the field is first focused)
export default function CategoryInput({ label, value, onChange, onBlur }: Props) {
    const listId = useId();
    const [suggestions, setSuggestions] = useState<string[]>([]);

    async function load() {
        try {
            setSuggestions((await pictureCategories()).categories.map((c) => c.name));
        } catch {
            setSuggestions([]);
        }
    }

    return (
        <>
            <input
                className={INPUT}
                aria-label={label}
                list={listId}
                value={value}
                onFocus={() => void load()}
                onChange={(e) => onChange(e.target.value)}
                onBlur={onBlur}
            />
            <datalist id={listId}>
                {suggestions.map((name) => (
                    <option key={name} value={name} />
                ))}
            </datalist>
        </>
    );
}
