import type { PictureLimits } from './pictures';
import { fromRound, groups, type FormSection } from './sections';
import type { Limits } from './surveySchema';
import type { AgainIn, DraftIn, RoundEditIn, SurveyIn, SurveyView } from './surveys';

// draft: a survey saved for later, not sent yet
export type Mode = 'new' | 'edit' | 'again' | 'draft';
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
    // Headings over items (yes/no) or pairs (pictures), see sections.ts
    sections: FormSection[];
};

let counter = 0;
export const newKey = () => `item-${++counter}`;
export const newItem = (): FormItem => ({ key: newKey(), itemId: null, text: '' });
export const newPair = (): FormPair => ({ key: newKey(), itemId: null, a: null, b: null });

const size = (text: string) => [...text].length;

// A slot for a picture that came with the round: its category isn't part of the round, so it is left empty (and
// never saved to the picture from here, see PictureSlot)
const slotOf = (pictureId: string | null, label: string | null): SlotValue | null =>
    pictureId ? { pictureId, label: label ?? '', category: '' } : null;

export function initialState(mode: Mode, view?: SurveyView): FormState {
    if (mode === 'new' || !view) return { title: '', items: [newItem()], participants: [], kind: 'yes_no', question: '', pairs: [], sections: [] };
    const pictures = view.kind === 'pictures';
    const state: FormState = {
        title: view.title,
        kind: view.kind,
        question: view.question ?? '',
        items: pictures ? [] : view.round.items.map((item) => ({ key: newKey(), itemId: item.item_id, text: item.text })),
        pairs: pictures
            ? view.round.items.map((item) => ({
                  key: newKey(),
                  itemId: item.item_id,
                  a: slotOf(item.picture_a, item.label_a),
                  b: slotOf(item.picture_b, item.label_b),
              }))
            : [],
        sections: fromRound(view.round.sections),
        participants:
            mode === 'again' ? [...(view.default_participants ?? [])] : (view.participants ?? []).map((p) => p.person.id),
    };
    // A draft saved empty: a row to type into, as a new form has
    if (mode === 'draft' && !pictures && state.items.length === 0) state.items = [newItem()];
    if (mode === 'draft' && pictures && state.pairs.length === 0) state.pairs = [newPair()];
    return state;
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
    | 'category_too_long'
    | 'too_many_sections'
    | 'section_title_missing'
    | 'section_title_too_long'
    | 'section_empty';

const rowsOf = (state: FormState) => (state.kind === 'pictures' ? state.pairs.length : state.items.length);

// The first heading without entries (its title, for the message), null when every section has some
export function emptySection(state: FormState): string | null {
    const empty = groups(state.sections, rowsOf(state)).find((g) => g.section && g.from === g.to);
    return empty?.section?.title.trim() ?? null;
}

// What every survey's headings must meet; empty sections only matter when sending
function checkSections(state: FormState, limits: Limits, found: Set<FormError>, sending: boolean): void {
    if (state.sections.length > limits.maxSections) found.add('too_many_sections');
    for (const { title } of state.sections) {
        if (!title.trim()) found.add('section_title_missing');
        else if (size(title.trim()) > limits.maxSectionTitle) found.add('section_title_too_long');
    }
    if (sending && emptySection(state) !== null) found.add('section_empty');
}

// Error codes, the names the backend uses; each at most once. The limits come from the served schema (surveySchema),
// counted in code points with the texts trimmed, as the backend counts
export function validate(state: FormState, limits: Limits, picture?: PictureLimits): FormError[] {
    const found = new Set<FormError>();
    const title = state.title.trim();
    if (!title) found.add('title_empty');
    else if (size(title) > limits.maxTitle) found.add('title_too_long');
    if (state.participants.length === 0) found.add('participants_missing');
    checkSections(state, limits, found, true);
    if (state.kind === 'pictures') return [...checkPictures(state, picture, found)];
    const texts = state.items.map((item) => item.text.trim());
    if (texts.length < limits.minItems) found.add('items_missing');
    if (texts.length > limits.maxItems) found.add('too_many_items');
    if (texts.some((text) => !text)) found.add('item_empty');
    if (texts.some((text) => size(text) > limits.maxItem)) found.add('item_too_long');
    if (new Set(texts.map((text) => text.toLowerCase())).size !== texts.length) found.add('items_duplicate');
    return [...found];
}

// A draft is saved unfinished: only what breaks a limit is flagged. Blank items are the form's empty rows (the backend
// drops them); whatever is still missing is checked by validate when sending
export function validateDraft(state: FormState, limits: Limits, picture?: PictureLimits): FormError[] {
    const found = new Set<FormError>();
    if (size(state.title.trim()) > limits.maxTitle) found.add('title_too_long');
    checkSections(state, limits, found, false);
    if (state.kind === 'pictures') {
        if (picture && size(state.question.trim()) > picture.max_question) found.add('question_too_long');
        const filled = state.pairs.filter((pair) => pair.a || pair.b);
        if (picture && filled.length > picture.max_pairs) found.add('too_many_pairs');
        for (const slot of filled.flatMap((pair) => [pair.a, pair.b])) {
            if (!slot || !picture) continue;
            if (size(slot.label.trim()) > picture.max_label) found.add('label_too_long');
            if (size(slot.category.trim()) > picture.max_category) found.add('category_too_long');
        }
        return [...found];
    }
    const texts = state.items.map((item) => item.text.trim()).filter(Boolean);
    if (texts.length > limits.maxItems) found.add('too_many_items');
    if (texts.some((text) => size(text) > limits.maxItem)) found.add('item_too_long');
    if (new Set(texts.map((text) => text.toLowerCase())).size !== texts.length) found.add('items_duplicate');
    return [...found];
}

// limits undefined: not loaded yet; what needs no limit is still checked, and the backend checks the rest on save
function checkPictures(state: FormState, limits: PictureLimits | undefined, found: Set<FormError>): Set<FormError> {
    const question = state.question.trim();
    if (!question) found.add('question_empty');
    else if (limits && size(question) > limits.max_question) found.add('question_too_long');
    if (state.pairs.length === 0) found.add('pairs_missing');
    if (limits && state.pairs.length > limits.max_pairs) found.add('too_many_pairs');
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
        if (!limits) continue;
        for (const slot of [a, b]) {
            if (size(slot.label.trim()) > limits.max_label) found.add('label_too_long');
            if (size(slot.category.trim()) > limits.max_category) found.add('category_too_long');
        }
    }
    return found;
}

const sectionsBody = (state: FormState) => state.sections.map((s) => ({ title: s.title.trim(), start: s.start }));

const pairBody = (pair: FormPair) => ({
    picture_a: pair.a!.pictureId,
    picture_b: pair.b!.pictureId,
    label_a: pair.a!.label.trim(),
    label_b: pair.b!.label.trim(),
});

// A draft's whole content; a pair may still miss a picture
export function toDraftBody(state: FormState): DraftIn {
    const title = state.title.trim();
    if (state.kind === 'pictures')
        return {
            title,
            kind: 'pictures',
            items: [],
            question: state.question.trim(),
            pairs: state.pairs.map((pair) => ({
                picture_a: pair.a?.pictureId ?? null,
                picture_b: pair.b?.pictureId ?? null,
                label_a: pair.a?.label.trim() ?? '',
                label_b: pair.b?.label.trim() ?? '',
            })),
            sections: sectionsBody(state),
        };
    return { title, kind: 'yes_no', items: state.items.map((item) => item.text.trim()), question: null, pairs: [], sections: sectionsBody(state) };
}

export function toBody(mode: 'new', state: FormState): SurveyIn;
export function toBody(mode: 'edit', state: FormState, view: SurveyView): RoundEditIn;
export function toBody(mode: 'again', state: FormState, view?: SurveyView): AgainIn;
export function toBody(mode: Mode, state: FormState, view?: SurveyView): SurveyIn | RoundEditIn | AgainIn {
    const title = state.title.trim();
    const pictures = state.kind === 'pictures';
    const items = state.items.map((item) => ({ item_id: item.itemId, text: item.text.trim() }));
    if (mode === 'new' && pictures)
        return { title, kind: 'pictures', question: state.question.trim(), items: [], pairs: state.pairs.map(pairBody), sections: sectionsBody(state), participants: state.participants };
    if (mode === 'new')
        return { title, kind: 'yes_no', items: items.map((item) => item.text), pairs: [], sections: sectionsBody(state), participants: state.participants };
    if (mode === 'again' && pictures)
        return {
            title,
            question: state.question.trim(),
            items: [],
            pairs: state.pairs.map((pair) => ({ item_id: pair.itemId, ...pairBody(pair) })),
            sections: sectionsBody(state),
            participants: state.participants,
        };
    if (mode === 'again') return { title, items, pairs: [], sections: sectionsBody(state), participants: state.participants };
    const before = view!.round.items;
    const reworded = items.some((item, i) => item.text !== before[i]?.text);
    const had = (view!.participants ?? []).map((p) => p.person.id);
    const body: RoundEditIn = {
        add: state.participants.filter((id) => !had.includes(id)),
        remove: had.filter((id) => !state.participants.includes(id)),
    };
    if (title !== view!.title) body.title = title;
    // An open round's headings can only be renamed: each one named by its place in the round
    const renamed = state.sections
        .filter((s) => s.position !== null)
        .map((s) => ({ position: s.position!, title: s.title.trim() }))
        .filter(({ position, title }) => view!.round.sections.find((s) => s.position === position)?.title !== title);
    if (renamed.length > 0) body.sections = renamed;
    if (pictures) {
        const question = state.question.trim();
        if (question !== (view!.question ?? '')) body.question = question;
        const labels = state.pairs
            .map((pair) => ({ item_id: pair.itemId!, label_a: pair.a!.label.trim(), label_b: pair.b!.label.trim() }))
            .filter(({ item_id, label_a, label_b }) => {
                const was = before.find((item) => item.item_id === item_id);
                return label_a !== (was?.label_a ?? '') || label_b !== (was?.label_b ?? '');
            });
        if (labels.length > 0) body.labels = labels;
    } else if (reworded) body.items = items.map((item) => ({ item_id: item.item_id!, text: item.text }));
    return body;
}

// Submitting needs every item, so everyone who has submitted has answered every item (of this round)
export const answeredCount = (view: SurveyView, itemId: number): number =>
    view.round.items.some((item) => item.item_id === itemId) ? (view.participants ?? []).filter((p) => p.submitted).length : 0;
