import { describe, expect, it } from 'vitest';
import { answeredCount, initialState, toBody, validate, type FormState } from './surveyForm';
import type { SurveyView } from './surveys';
import { LIMITS } from './surveySchema.test-helper';
import { PICTURE_LIMITS } from './pictures.test-helper';

const person = (id: number, name: string) => ({ id, name, color: '#38bdf8' });
const participant = (id: number, name: string, submitted: boolean, active = true) => ({
    person: person(id, name),
    active,
    submitted,
    needs_check: false,
});

const view: SurveyView = {
    id: 's1',
    title: 'Wochenende',
    kind: 'yes_no',
    question: null,
    only_here_pictures: 0,
    author: person(1, 'Admin'),
    is_author: true,
    is_participant: false,
    round: {
        number: 1,
        opened_at: '2026-12-01T10:00:00Z',
        closed_at: null,
        items: [
            { item_id: 10, text: 'Wandern', changed_at: null, previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
            { item_id: 11, text: 'See', changed_at: null, previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
        ],
    },
    my_answers: null,
    my_submitted_at: null,
    participants: [participant(2, 'Lena', true), participant(3, 'Tim', true), participant(4, 'Mia', false)],
    default_participants: [2, 3],
};

const valid: FormState = {
    title: 'Ferien',
    items: [{ key: 'a', itemId: null, text: 'Meer' }],
    participants: [2],
    kind: 'yes_no',
    question: '',
    pairs: [],
};
const withItems = (texts: string[]): FormState => ({
    ...valid,
    items: texts.map((text, i) => ({ key: `k${i}`, itemId: null, text })),
});

describe('initialState', () => {
    it('new: one empty item, nobody ticked', () => {
        const state = initialState('new');
        expect(state.title).toBe('');
        expect(state.items).toHaveLength(1);
        expect(state.items[0]).toMatchObject({ itemId: null, text: '' });
        expect(state.participants).toEqual([]);
    });

    it('edit: from the round, with its participants', () => {
        const state = initialState('edit', view);
        expect(state.title).toBe('Wochenende');
        expect(state.items.map((i) => [i.itemId, i.text])).toEqual([
            [10, 'Wandern'],
            [11, 'See'],
        ]);
        expect(state.participants).toEqual([2, 3, 4]);
    });

    it('again: the default participants, the item ids kept', () => {
        const state = initialState('again', view);
        expect(state.participants).toEqual([2, 3]);
        expect(state.items.map((i) => i.itemId)).toEqual([10, 11]);
    });

    it('keys are unique', () => {
        const keys = initialState('again', view).items.map((i) => i.key);
        expect(new Set(keys).size).toBe(2);
    });
});

describe('validate', () => {
    it('accepts a good form', () => expect(validate(valid, LIMITS)).toEqual([]));
    it('flags an empty or too long title', () => {
        expect(validate({ ...valid, title: '  ' }, LIMITS)).toEqual(['title_empty']);
        expect(validate({ ...valid, title: 'x'.repeat(121) }, LIMITS)).toEqual(['title_too_long']);
        expect(validate({ ...valid, title: 'x'.repeat(120) }, LIMITS)).toEqual([]);
    });
    it('flags empty items and no items', () => {
        expect(validate(withItems(['Meer', '  ']), LIMITS)).toEqual(['item_empty']);
        expect(validate(withItems([]), LIMITS)).toEqual(['items_missing']);
    });
    it('flags duplicates, ignoring case and surrounding space', () => {
        expect(validate(withItems(['Meer', ' meer ']), LIMITS)).toEqual(['items_duplicate']);
    });
    it('counts code points, like the backend', () => {
        expect(validate(withItems(['😀'.repeat(200)]), LIMITS)).toEqual([]);
        expect(validate(withItems(['😀'.repeat(201)]), LIMITS)).toEqual(['item_too_long']);
    });
    it('flags 31 items, allows 30', () => {
        const many = (n: number) => withItems(Array.from({ length: n }, (_, i) => `Punkt ${i}`));
        expect(validate(many(30), LIMITS)).toEqual([]);
        expect(validate(many(31), LIMITS)).toEqual(['too_many_items']);
    });
    it('takes its limits from the schema, not its own copy', () => {
        const three = { ...LIMITS, maxItems: 3 };
        expect(validate(withItems(['a', 'b', 'c']), three)).toEqual([]);
        expect(validate(withItems(['a', 'b', 'c', 'd']), three)).toEqual(['too_many_items']);
    });
    it('flags no participants', () => {
        expect(validate({ ...valid, participants: [] }, LIMITS)).toEqual(['participants_missing']);
    });
});

describe('toBody', () => {
    it('new: trimmed texts only', () => {
        expect(toBody('new', { ...valid, title: ' Ferien ', items: withItems([' Meer ']).items })).toEqual({
            title: 'Ferien',
            kind: 'yes_no',
            items: ['Meer'],
            pairs: [],
            participants: [2],
        });
    });

    it('edit: nothing changed sends nothing', () => {
        expect(toBody('edit', initialState('edit', view), view)).toEqual({ add: [], remove: [] });
    });

    it('edit: only the changed parts, and the participant difference', () => {
        const state = initialState('edit', view);
        state.items[1].text = ' Strand ';
        state.participants = [2, 3, 5];
        expect(toBody('edit', state, view)).toEqual({
            items: [
                { item_id: 10, text: 'Wandern' },
                { item_id: 11, text: 'Strand' },
            ],
            add: [5],
            remove: [4],
        });
        const retitled = { ...initialState('edit', view), title: 'Ferien' };
        expect(toBody('edit', retitled, view)).toEqual({ title: 'Ferien', add: [], remove: [] });
    });

    it('again: new items keep item_id null', () => {
        const state = initialState('again', view);
        state.items.push({ key: 'n', itemId: null, text: 'Museum' });
        expect(toBody('again', state, view)).toEqual({
            title: 'Wochenende',
            items: [
                { item_id: 10, text: 'Wandern' },
                { item_id: 11, text: 'See' },
                { item_id: null, text: 'Museum' },
            ],
            pairs: [],
            participants: [2, 3],
        });
    });
});

describe('answeredCount', () => {
    it('is the number who submitted', () => expect(answeredCount(view, 10)).toBe(2));
    it('is 0 without participant list', () => expect(answeredCount({ ...view, participants: null }, 10)).toBe(0));
});

const slot = (pictureId: string, label = '') => ({ pictureId, label, category: '' });
const pairOf = (a: string | null, b: string | null, key = `${a}-${b}`) => ({
    key,
    itemId: null,
    a: a ? slot(a) : null,
    b: b ? slot(b) : null,
});
const pictures = (patch: Partial<FormState> = {}): FormState => ({
    ...valid,
    kind: 'pictures',
    question: 'Welches?',
    pairs: [pairOf('p1', 'p2')],
    ...patch,
});
const check = (state: FormState) => validate(state, LIMITS, PICTURE_LIMITS);

describe('validate pictures', () => {
    it('a complete picture survey passes, the items are not looked at', () => {
        expect(check(pictures({ items: [{ key: 'x', itemId: null, text: '' }] }))).toEqual([]);
    });

    it('question empty or too long', () => {
        expect(check(pictures({ question: '  ' }))).toEqual(['question_empty']);
        expect(check(pictures({ question: 'x'.repeat(PICTURE_LIMITS.max_question + 1) }))).toEqual(['question_too_long']);
    });

    it('pairs missing or too many', () => {
        expect(check(pictures({ pairs: [] }))).toEqual(['pairs_missing']);
        const many = Array.from({ length: PICTURE_LIMITS.max_pairs + 1 }, (_, i) => pairOf(`a${i}`, `b${i}`));
        expect(check(pictures({ pairs: many }))).toEqual(['too_many_pairs']);
    });

    it('an empty slot is an incomplete pair', () => {
        expect(check(pictures({ pairs: [pairOf('p1', null)] }))).toEqual(['pair_incomplete']);
        expect(check(pictures({ pairs: [pairOf(null, null)] }))).toEqual(['pair_incomplete']);
    });

    it('the same picture twice in a pair', () => {
        expect(check(pictures({ pairs: [pairOf('p1', 'p1')] }))).toEqual(['pair_same_picture']);
    });

    it('a pair twice, also reversed', () => {
        expect(check(pictures({ pairs: [pairOf('p1', 'p2', 'k1'), pairOf('p2', 'p1', 'k2')] }))).toEqual(['pairs_duplicate']);
        expect(check(pictures({ pairs: [pairOf('p1', 'p2', 'k1'), pairOf('p1', 'p3', 'k2')] }))).toEqual([]);
    });

    it('a label past the limit, counted trimmed', () => {
        const long = { ...pairOf('p1', 'p2'), a: slot('p1', ` ${'x'.repeat(PICTURE_LIMITS.max_label)} `) };
        expect(check(pictures({ pairs: [long] }))).toEqual([]);
        const longer = { ...long, b: slot('p2', 'x'.repeat(PICTURE_LIMITS.max_label + 1)) };
        expect(check(pictures({ pairs: [longer] }))).toEqual(['label_too_long']);
    });

    it('a category past the limit', () => {
        const pair = { ...pairOf('p1', 'p2'), a: { ...slot('p1'), category: 'x'.repeat(PICTURE_LIMITS.max_category + 1) } };
        expect(check(pictures({ pairs: [pair] }))).toEqual(['category_too_long']);
    });

    it('the title and the people are still needed', () => {
        expect(check(pictures({ title: '', participants: [] }))).toEqual(['title_empty', 'participants_missing']);
    });
});

describe('toBody pictures', () => {
    it('new sends kind, question and the pairs with trimmed labels, no items', () => {
        const pair = { ...pairOf('p1', 'p2'), a: slot('p1', ' Strand '), b: slot('p2', '') };
        expect(toBody('new', pictures({ question: ' Welches? ', pairs: [pair] }))).toEqual({
            title: 'Ferien',
            kind: 'pictures',
            question: 'Welches?',
            items: [],
            pairs: [{ picture_a: 'p1', picture_b: 'p2', label_a: 'Strand', label_b: '' }],
            participants: [2],
        });
    });
});
