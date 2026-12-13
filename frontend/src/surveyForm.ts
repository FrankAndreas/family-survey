import type { PictureLimits } from './pictures';
import type { Limits } from './surveySchema';
import type { AgainIn, RoundEditIn, SurveyIn, SurveyView } from './surveys';

export type Mode = 'new' | 'edit' | 'again';
// key: for React, stable while editing; itemId: null for an item that is new
export type FormItem = { key: string; itemId: number | null; text: string };
// A picture in a slot: its id, and the label (a copy, as shown in the pair) and category it has now
export type SlotValue = { pictureId: string; label: string; category: string };
export type FormPair = { key: string; itemId: number | null; a: SlotValue | null; b: SlotValue | null };
export type SurveyKind = 'yes_no' | 'pictures';
export type FormState = {
    title: string;
    items: FormItem[];
    participants: number[];
    kind: SurveyKind;
    question: string;
    pairs: FormPair[];
};

let counter = 0;
export const newKey = () => `item-${++counter}`;
export const newItem = (): FormItem => ({ key: newKey(), itemId: null, text: '' });
export const newPair = (): FormPair => ({ key: newKey(), itemId: null, a: null, b: null });

const size = (text: string) => [...text].length;

export function initialState(mode: Mode, view?: SurveyView): FormState {
    // Picture surveys are created here; editing and sending them again is not in this form yet
    const picture = (): Pick<FormState, 'kind' | 'question' | 'pairs'> => ({ kind: 'yes_no', question: '', pairs: [] });
    if (mode === 'new' || !view) return { title: '', items: [newItem()], participants: [], ...picture() };
    return {
        ...picture(),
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
    | 'participants_missing'
    | 'question_empty'
    | 'question_too_long'
    | 'pairs_missing'
    | 'too_many_pairs'
    | 'pair_incomplete'
    | 'pair_same_picture'
    | 'pairs_duplicate'
    | 'label_too_long'
    | 'category_too_long';

// Error codes, the names the backend uses; each at most once. The limits come from the served schema (surveySchema),
// counted in code points with the texts trimmed, as the backend counts
export function validate(state: FormState, limits: Limits, picture?: PictureLimits): FormError[] {
    const found = new Set<FormError>();
    const title = state.title.trim();
    if (!title) found.add('title_empty');
    else if (size(title) > limits.maxTitle) found.add('title_too_long');
    if (state.participants.length === 0) found.add('participants_missing');
    if (state.kind === 'pictures') return [...checkPictures(state, picture!, found)];
    const texts = state.items.map((item) => item.text.trim());
    if (texts.length < limits.minItems) found.add('items_missing');
    if (texts.length > limits.maxItems) found.add('too_many_items');
    if (texts.some((text) => !text)) found.add('item_empty');
    if (texts.some((text) => size(text) > limits.maxItem)) found.add('item_too_long');
    if (new Set(texts.map((text) => text.toLowerCase())).size !== texts.length) found.add('items_duplicate');
    return [...found];
}

function checkPictures(state: FormState, limits: PictureLimits, found: Set<FormError>): Set<FormError> {
    const question = state.question.trim();
    if (!question) found.add('question_empty');
    else if (size(question) > limits.max_question) found.add('question_too_long');
    if (state.pairs.length === 0) found.add('pairs_missing');
    if (state.pairs.length > limits.max_pairs) found.add('too_many_pairs');
    // A pair is the same whichever picture is A: "p1|p2" for both orders
    const seen = new Set<string>();
    for (const { a, b } of state.pairs) {
        if (!a || !b) {
            found.add('pair_incomplete');
            continue;
        }
        if (a.pictureId === b.pictureId) found.add('pair_same_picture');
        const id = [a.pictureId, b.pictureId].sort().join('|');
        if (seen.has(id)) found.add('pairs_duplicate');
        seen.add(id);
        for (const slot of [a, b]) {
            if (size(slot.label.trim()) > limits.max_label) found.add('label_too_long');
            if (size(slot.category.trim()) > limits.max_category) found.add('category_too_long');
        }
    }
    return found;
}

export function toBody(mode: 'new', state: FormState): SurveyIn;
export function toBody(mode: 'edit', state: FormState, view: SurveyView): RoundEditIn;
export function toBody(mode: 'again', state: FormState, view?: SurveyView): AgainIn;
export function toBody(mode: Mode, state: FormState, view?: SurveyView): SurveyIn | RoundEditIn | AgainIn {
    const title = state.title.trim();
    const items = state.items.map((item) => ({ item_id: item.itemId, text: item.text.trim() }));
    if (mode === 'new' && state.kind === 'pictures')
        return {
            title,
            kind: 'pictures',
            question: state.question.trim(),
            items: [],
            pairs: state.pairs.map(({ a, b }) => ({
                picture_a: a!.pictureId,
                picture_b: b!.pictureId,
                label_a: a!.label.trim(),
                label_b: b!.label.trim(),
            })),
            participants: state.participants,
        };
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
