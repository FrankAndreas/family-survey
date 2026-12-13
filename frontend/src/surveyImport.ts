import { newKey, validate, type FormError, type FormState } from './surveyForm';
import type { Limits } from './surveySchema';
import type { PersonOut } from './surveys';

export type ImportError = FormError | 'import_not_json' | 'import_bad_shape';
export type ImportResult = { state: FormState | null; unknownNames: string[]; errors: ImportError[] };

// The end of the balanced {…} starting at `start`, aware of strings and escapes; -1 when it never closes
function closingBrace(text: string, start: number): number {
    let depth = 0;
    let inString = false;
    for (let i = start; i < text.length; i++) {
        const c = text[i];
        if (inString) {
            if (c === '\\') i++;
            else if (c === '"') inString = false;
        } else if (c === '"') inString = true;
        else if (c === '{') depth++;
        else if (c === '}' && --depth === 0) return i;
    }
    return -1;
}

// Chats wrap JSON in prose and ``` fences: the first balanced {…} that parses is the answer. A stray "{" in the prose
// is skipped because its candidate doesn't parse
export function extractJson(text: string): unknown {
    for (let start = text.indexOf('{'); start !== -1; start = text.indexOf('{', start + 1)) {
        const end = closingBrace(text, start);
        if (end === -1) continue;
        try {
            return JSON.parse(text.slice(start, end + 1));
        } catch {
            // not this one
        }
    }
    return undefined;
}

const strings = (value: unknown): value is string[] => Array.isArray(value) && value.every((v) => typeof v === 'string');
const key = (name: string) => name.trim().toLocaleLowerCase();

// What the import fills into a new survey's form. Nothing is saved: the person checks and presses Save. Limit errors
// come back with the form filled, so nothing is cut short or lost
export function toFormState(text: string, people: PersonOut[], limits: Limits): ImportResult {
    const data = extractJson(text) as Record<string, unknown> | undefined;
    if (data === undefined) return { state: null, unknownNames: [], errors: ['import_not_json'] };
    const names = data.participants ?? [];
    if (typeof data.title !== 'string' || !strings(data.items) || !strings(names)) {
        return { state: null, unknownNames: [], errors: ['import_bad_shape'] };
    }
    const participants: number[] = [];
    const unknownNames: string[] = [];
    for (const name of names) {
        const person = people.find((p) => key(p.name) === key(name));
        if (!person) unknownNames.push(name.trim());
        else if (!participants.includes(person.id)) participants.push(person.id);
    }
    const state: FormState = {
        title: data.title,
        items: data.items.map((itemText) => ({ key: newKey(), itemId: null, text: itemText })),
        participants,
    };
    // Who takes part is checked on Save, as for a typed form: an import without names is fine
    const errors = validate(state, limits).filter((code) => code !== 'participants_missing');
    return { state, unknownNames, errors };
}
