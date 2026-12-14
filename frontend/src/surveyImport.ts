import { addSection } from './sections';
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

const looksLikeSurvey = (value: unknown) => typeof value === 'object' && value !== null && ('title' in value || 'items' in value || 'sections' in value);

// Chats wrap JSON in prose and ``` fences: the answer is the first balanced {…} that parses and has a title or items;
// a stray "{" in the prose doesn't parse, and an echoed example ({} or {"example": …}) is passed over. Without any
// survey-like object, the first that parses comes back, so the import can say what is wrong with it
export function extractJson(text: string): unknown {
    let first: unknown;
    for (let start = text.indexOf('{'); start !== -1; start = text.indexOf('{', start + 1)) {
        const end = closingBrace(text, start);
        if (end === -1) continue;
        let value: unknown;
        try {
            value = JSON.parse(text.slice(start, end + 1));
        } catch {
            continue;
        }
        if (looksLikeSurvey(value)) return value;
        first ??= value;
    }
    return first;
}

const strings = (value: unknown): value is string[] => Array.isArray(value) && value.every((v) => typeof v === 'string');
const key = (name: string) => name.trim().toLocaleLowerCase();

// What the import fills into a new survey's form. Nothing is saved: the person checks and presses Save. Limit errors
// come back with the form filled, so nothing is cut short or lost
export function toFormState(text: string, people: PersonOut[], limits: Limits): ImportResult {
    const data = extractJson(text) as Record<string, unknown> | undefined;
    if (data === undefined) return { state: null, unknownNames: [], errors: ['import_not_json'] };
    const names = data.participants ?? [];
    const plain = data.items ?? [];
    const groups = data.sections ?? [];
    const isSection = (value: unknown): value is { title: string; items: string[] } =>
        typeof value === 'object' && value !== null && typeof (value as { title?: unknown }).title === 'string' && strings((value as { items?: unknown }).items);
    if (typeof data.title !== 'string' || !strings(plain) || !strings(names) || !Array.isArray(groups) || !groups.every(isSection)) {
        return { state: null, unknownNames: [], errors: ['import_bad_shape'] };
    }
    const participants: number[] = [];
    const unknownNames: string[] = [];
    for (const name of names) {
        // The exact name first, so "lena" and "Lena" reach two people who are called that; then ignoring case
        const person = people.find((p) => p.name.trim() === name.trim()) ?? people.find((p) => key(p.name) === key(name));
        if (!person) unknownNames.push(name.trim());
        else if (!participants.includes(person.id)) participants.push(person.id);
    }
    // The plain items first, then each section's: a heading starts where its items do
    const texts = [...plain];
    let sections: FormState['sections'] = [];
    for (const group of groups) {
        sections = addSection(sections, texts.length).map((s, i, all) => (i === all.length - 1 ? { ...s, title: group.title } : s));
        texts.push(...group.items);
    }
    const state: FormState = {
        title: data.title,
        items: texts.map((itemText) => ({ key: newKey(), itemId: null, text: itemText })),
        participants,
        kind: 'yes_no',
        question: '',
        pairs: [],
        sections,
    };
    // Who takes part is checked on Save, as for a typed form: an import without names is fine
    const errors = validate(state, limits).filter((code) => code !== 'participants_missing');
    return { state, unknownNames, errors };
}
