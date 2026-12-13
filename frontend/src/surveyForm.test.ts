import { describe, expect, it } from 'vitest';
import { answeredCount, initialState, toBody, validate, type FormState } from './surveyForm';
import type { SurveyView } from './surveys';
import { LIMITS } from './surveySchema.test-helper';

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
