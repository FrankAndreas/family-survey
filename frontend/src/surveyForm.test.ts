import { describe, expect, it } from 'vitest';
import { answeredCount, emptySection, initialState, toBody, toDraftBody, validate, validateDraft, type FormState } from './surveyForm';
import type { SurveyView } from './surveys';
import { LIMITS } from './surveySchema.test-helper';
import { PICTURE_LIMITS } from './pictures.test-helper';
import { QUESTION, pictureClosed, pictureOpen } from './pages/Pictures.test-helper';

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
    draft: false,
    round: {
        number: 1,
        opened_at: '2026-12-01T10:00:00Z',
        closed_at: null,
        items: [
            { item_id: 10, text: 'Wandern', changed_at: null, previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
            { item_id: 11, text: 'See', changed_at: null, previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
        ],
        sections: [],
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
    sections: [],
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
            sections: [],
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
            sections: [],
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

    it('before the picture limits are loaded: what needs no limit is checked, lengths are left to the backend', () => {
        const long = { ...pairOf('p1', 'p2'), a: slot('p1', 'x'.repeat(PICTURE_LIMITS.max_label + 1)) };
        expect(validate(pictures({ pairs: [long] }), LIMITS)).toEqual([]);
        expect(validate(pictures({ question: '', pairs: [pairOf('p1', null)] }), LIMITS)).toEqual(['question_empty', 'pair_incomplete']);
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
            sections: [],
            participants: [2],
        });
    });
});

describe('picture surveys: editing and sending again', () => {
    const opened = pictureOpen;
    const closedView = pictureClosed;

    it('initialState builds the pairs from the round, keeping item ids, pictures and labels', () => {
        const state = initialState('edit', opened);
        expect(state.kind).toBe('pictures');
        expect(state.question).toBe(QUESTION);
        expect(state.items).toEqual([]);
        expect(state.pairs.map((p) => [p.itemId, p.a?.pictureId, p.b?.pictureId, p.a?.label, p.b?.label])).toEqual([
            [20, 'p-strand', 'p-berge', 'Strand', 'Berge'],
            [21, 'p-katze', 'p-hund', '', ''],
        ]);
    });

    it('edit sends the question and the labels that changed, and nothing else of the pairs', () => {
        const state = initialState('edit', opened);
        expect(toBody('edit', state, opened)).toEqual({ add: [], remove: [] });
        state.question = ' Was mehr? ';
        state.pairs[0].a!.label = ' Meer ';
        expect(toBody('edit', state, opened)).toEqual({
            add: [],
            remove: [],
            question: 'Was mehr?',
            labels: [{ item_id: 20, label_a: 'Meer', label_b: 'Berge' }],
        });
    });

    it('send again sends the question and the pairs with their item ids; a new pair has none', () => {
        const state = initialState('again', closedView);
        state.pairs.push({ key: 'new', itemId: null, a: { pictureId: 'p-x', label: 'X', category: '' }, b: { pictureId: 'p-y', label: '', category: '' } });
        state.pairs[1].a = { pictureId: 'p-neu', label: 'Neu', category: '' };
        expect(toBody('again', state, closedView)).toEqual({
            title: 'Wochenende',
            question: QUESTION,
            items: [],
            pairs: [
                { item_id: 20, picture_a: 'p-strand', picture_b: 'p-berge', label_a: 'Strand', label_b: 'Berge' },
                { item_id: 21, picture_a: 'p-neu', picture_b: 'p-hund', label_a: 'Neu', label_b: '' },
                { item_id: null, picture_a: 'p-x', picture_b: 'p-y', label_a: 'X', label_b: '' },
            ],
            sections: [],
            participants: [2, 3, 4],
        });
    });
});

describe('validateDraft', () => {
    const draft = (patch: Partial<FormState>) => validateDraft({ ...valid, ...patch }, LIMITS, PICTURE_LIMITS);
    it('an empty form can be saved', () => expect(draft({ title: '', items: [], participants: [] })).toEqual([]));
    it('blank items and no people are fine', () => expect(validateDraft({ ...withItems(['Meer', '', ' ']), participants: [] }, LIMITS)).toEqual([]));
    it('flags what breaks a limit', () => {
        expect(draft({ title: 'x'.repeat(LIMITS.maxTitle + 1) })).toEqual(['title_too_long']);
        expect(validateDraft(withItems(Array.from({ length: LIMITS.maxItems + 1 }, (_, i) => `P${i}`)), LIMITS)).toEqual(['too_many_items']);
        expect(validateDraft(withItems(['Meer', ' meer']), LIMITS)).toEqual(['items_duplicate']);
        expect(validateDraft(withItems(['x'.repeat(LIMITS.maxItem + 1)]), LIMITS)).toEqual(['item_too_long']);
    });
    it('a pair with one picture is fine, an empty question too', () =>
        expect(validateDraft(pictures({ question: '', pairs: [pairOf('p1', null)] }), LIMITS, PICTURE_LIMITS)).toEqual([]));
    it('too many pairs is flagged', () => {
        const many = Array.from({ length: PICTURE_LIMITS.max_pairs + 1 }, (_, i) => pairOf(`a${i}`, `b${i}`));
        expect(validateDraft(pictures({ pairs: many }), LIMITS, PICTURE_LIMITS)).toEqual(['too_many_pairs']);
    });
});

describe('toDraftBody', () => {
    it('yes/no: trimmed texts, no people', () =>
        expect(toDraftBody(withItems([' Meer ', '']))).toEqual({ title: 'Ferien', kind: 'yes_no', items: ['Meer', ''], question: null, pairs: [], sections: [] }));
    it('pictures: a pair with one picture keeps the other empty', () =>
        expect(toDraftBody(pictures({ pairs: [pairOf('p1', null)] }))).toEqual({
            title: 'Ferien',
            kind: 'pictures',
            items: [],
            question: 'Welches?',
            pairs: [{ picture_a: 'p1', picture_b: null, label_a: '', label_b: '' }],
            sections: [],
        }));
});

describe('initialState for a draft', () => {
    const empty = { ...view, draft: true, participants: [], default_participants: [], round: { ...view.round, opened_at: null, items: [] } };
    it('an empty draft gets one empty row to type into', () => {
        const state = initialState('draft', empty);
        expect(state.items).toHaveLength(1);
        expect(state.participants).toEqual([]);
    });
    it('an empty picture draft gets one empty pair', () =>
        expect(initialState('draft', { ...empty, kind: 'pictures', question: '' }).pairs).toHaveLength(1));
});

const heading = (title: string, start: number, position: number | null = null) => ({ key: `h-${title}-${start}`, position, title, start });

describe('sections', () => {
    const sectioned: FormState = { ...withItems(['Hotel', 'Camping', 'Kochen']), sections: [heading('Unterkunft', 0), heading('Essen', 2)] };
    it('a sectioned form passes', () => expect(validate(sectioned, LIMITS)).toEqual([]));
    it('validate flags section_empty, a blank or too long title and too many sections', () => {
        expect(validate({ ...sectioned, sections: [heading('A', 0), heading('Leer', 3)] }, LIMITS)).toEqual(['section_empty']);
        expect(validate({ ...sectioned, sections: [heading('  ', 0)] }, LIMITS)).toEqual(['section_title_missing']);
        expect(validate({ ...sectioned, sections: [heading('x'.repeat(LIMITS.maxSectionTitle + 1), 0)] }, LIMITS)).toEqual(['section_title_too_long']);
        const many = Array.from({ length: LIMITS.maxSections + 1 }, (_, i) => heading(`S${i}`, 0));
        expect(validate({ ...sectioned, sections: many }, LIMITS)).toContain('too_many_sections');
    });
    it('emptySection names the first empty one', () => {
        expect(emptySection({ ...sectioned, sections: [heading('A', 0), heading('Leer', 3)] })).toBe('Leer');
        expect(emptySection(sectioned)).toBeNull();
    });
    it('validateDraft allows an empty section, not a blank title', () => {
        expect(validateDraft({ ...sectioned, sections: [heading('A', 0), heading('Leer', 3)] }, LIMITS)).toEqual([]);
        expect(validateDraft({ ...sectioned, sections: [heading(' ', 0)] }, LIMITS)).toEqual(['section_title_missing']);
    });
    it('toBody new, again and the draft body carry the sections, titles trimmed', () => {
        const state = { ...sectioned, sections: [heading(' Unterkunft ', 0), heading('Essen', 2)] };
        const expected = [{ title: 'Unterkunft', start: 0 }, { title: 'Essen', start: 2 }];
        expect(toBody('new', state).sections).toEqual(expected);
        expect(toBody('again', state).sections).toEqual(expected);
        expect(toDraftBody(state).sections).toEqual(expected);
    });
    it('toBody edit sends the renamed sections only, by position', () => {
        const open: SurveyView = { ...view, round: { ...view.round, sections: [{ position: 0, title: 'Berge', start: 0 }, { position: 1, title: 'See', start: 1 }] } };
        const state = initialState('edit', open);
        expect(toBody('edit', state, open).sections).toBeUndefined();
        state.sections = state.sections.map((s) => (s.position === 1 ? { ...s, title: ' Wasser ' } : s));
        expect(toBody('edit', state, open).sections).toEqual([{ position: 1, title: 'Wasser' }]);
    });
    it('initialState again maps sections', () => {
        const closed: SurveyView = { ...view, round: { ...view.round, closed_at: '2026-12-02T10:00:00Z', sections: [{ position: 0, title: 'Draussen', start: 1 }] } };
        const state = initialState('again', closed);
        expect(state.sections.map((s) => [s.title, s.start, s.position])).toEqual([['Draussen', 1, 0]]);
        expect(initialState('new').sections).toEqual([]);
    });
});
