import type { Limits } from './surveySchema';
import type { AgainIn, RoundEditIn, SurveyIn, SurveyView } from './surveys';

export type Mode = 'new' | 'edit' | 'again';
// key: for React, stable while editing; itemId: null for an item that is new
export type FormItem = { key: string; itemId: number | null; text: string };
export type FormState = { title: string; items: FormItem[]; participants: number[] };

let counter = 0;
export const newKey = () => `item-${++counter}`;
export const newItem = (): FormItem => ({ key: newKey(), itemId: null, text: '' });

const size = (text: string) => [...text].length;

export function initialState(mode: Mode, view?: SurveyView): FormState {
    if (mode === 'new' || !view) return { title: '', items: [newItem()], participants: [] };
    return {
        title: view.title,
        items: view.round.items.map((item) => ({ key: newKey(), itemId: item.item_id, text: item.text })),
        participants:
            mode === 'again' ? [...(view.default_participants ?? [])] : (view.participants ?? []).map((p) => p.person.id),
    };
}

export type FormError =
    | 'title_empty'
    | 'title_too_long'
    | 'items_missing'
    | 'item_empty'
    | 'item_too_long'
    | 'too_many_items'
    | 'items_duplicate'
    | 'participants_missing';

// Error codes, the names the backend uses; each at most once. The limits come from the served schema (surveySchema),
// counted in code points with the texts trimmed, as the backend counts
export function validate(state: FormState, limits: Limits): FormError[] {
    const found = new Set<FormError>();
    const title = state.title.trim();
    if (!title) found.add('title_empty');
    else if (size(title) > limits.maxTitle) found.add('title_too_long');
    const texts = state.items.map((item) => item.text.trim());
    if (texts.length < limits.minItems) found.add('items_missing');
    if (texts.length > limits.maxItems) found.add('too_many_items');
    if (texts.some((text) => !text)) found.add('item_empty');
    if (texts.some((text) => size(text) > limits.maxItem)) found.add('item_too_long');
    if (new Set(texts.map((text) => text.toLowerCase())).size !== texts.length) found.add('items_duplicate');
    if (state.participants.length === 0) found.add('participants_missing');
    return [...found];
}

export function toBody(mode: 'new', state: FormState): SurveyIn;
export function toBody(mode: 'edit', state: FormState, view: SurveyView): RoundEditIn;
export function toBody(mode: 'again', state: FormState, view?: SurveyView): AgainIn;
export function toBody(mode: Mode, state: FormState, view?: SurveyView): SurveyIn | RoundEditIn | AgainIn {
    const title = state.title.trim();
    const items = state.items.map((item) => ({ item_id: item.itemId, text: item.text.trim() }));
    if (mode === 'new')
        return { title, kind: 'yes_no', items: items.map((item) => item.text), pairs: [], participants: state.participants };
    if (mode === 'again') return { title, items, pairs: [], participants: state.participants };
    const before = view!.round.items;
    const reworded = items.some((item, i) => item.text !== before[i]?.text);
    const had = (view!.participants ?? []).map((p) => p.person.id);
    const body: RoundEditIn = {
        add: state.participants.filter((id) => !had.includes(id)),
        remove: had.filter((id) => !state.participants.includes(id)),
    };
    if (title !== view!.title) body.title = title;
    if (reworded) body.items = items.map((item) => ({ item_id: item.item_id!, text: item.text }));
    return body;
}

// Submitting needs every item, so everyone who has submitted has answered every item (of this round)
export const answeredCount = (view: SurveyView, itemId: number): number =>
    view.round.items.some((item) => item.item_id === itemId) ? (view.participants ?? []).filter((p) => p.submitted).length : 0;
