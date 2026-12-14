import { describe, expect, it } from 'vitest';
import { extractJson, toFormState } from './surveyImport';
import { family, fenced, ferien } from './surveyImport.test-helper';
import { LIMITS } from './surveySchema.test-helper';

describe('extractJson', () => {
    it('takes the JSON out of a fenced block with prose around it', () => {
        expect(extractJson(fenced(ferien))).toEqual(JSON.parse(ferien));
    });
    it('takes bare JSON', () => expect(extractJson(ferien)).toEqual(JSON.parse(ferien)));
    it('skips a stray brace in the prose before the JSON', () => {
        expect(extractJson(`Ich schlage {ein paar} Ziele vor: ${ferien}`)).toEqual(JSON.parse(ferien));
    });
    it('copes with braces and quotes inside strings', () => {
        expect(extractJson('{"title":"A } \\" {","items":["x"]}')).toEqual({ title: 'A } " {', items: ['x'] });
    });
    it('takes the first of two objects', () => {
        expect(extractJson(`${ferien}\n{"title":"Zwei","items":["a"]}`)).toMatchObject({ title: 'Ferien' });
    });
    it('skips an echoed example without title or items for the real survey after it', () => {
        expect(extractJson(`Format: {"example": true} oder {}. Hier: ${ferien}`)).toMatchObject({ title: 'Ferien' });
    });
    it('still takes a lone object without title or items (to say what is wrong with it)', () => {
        expect(extractJson('{"name":"x"}')).toEqual({ name: 'x' });
    });
    it('gives undefined when there is no JSON object', () => {
        expect(extractJson('Leider weiss ich das nicht.')).toBeUndefined();
        expect(extractJson('[1, 2]')).toBeUndefined();
    });
});

describe('toFormState', () => {
    it('fills the form and matches names ignoring case and spaces', () => {
        const result = toFormState(fenced(ferien), family, LIMITS);
        expect(result.errors).toEqual([]);
        expect(result.state?.title).toBe('Ferien');
        expect(result.state?.items.map((i) => [i.itemId, i.text])).toEqual([
            [null, 'Meer'],
            [null, 'Berge'],
        ]);
        expect(result.state?.participants).toEqual([2]);
        expect(result.unknownNames).toEqual(['Oma']);
    });
    it('with two people whose names differ only in case, each name ticks its own person', () => {
        const twins = [...family, { id: 4, name: 'lena', color: '#16a34a' }];
        const result = toFormState('{"title":"T","items":["a"],"participants":["lena","Lena"]}', twins, LIMITS);
        expect(result.state?.participants).toEqual([4, 2]);
        expect(result.unknownNames).toEqual([]);
    });
    it('ticks each person once', () => {
        const result = toFormState('{"title":"T","items":["a"],"participants":["Tim","tim"]}', family, LIMITS);
        expect(result.state?.participants).toEqual([3]);
        expect(result.unknownNames).toEqual([]);
    });
    it('without participants, nobody is ticked', () => {
        expect(toFormState('{"title":"T","items":["a"]}', family, LIMITS).state?.participants).toEqual([]);
    });
    it('keeps an item over the limit and says so, never cuts it', () => {
        const long = 'x'.repeat(201);
        const result = toFormState(JSON.stringify({ title: 'T', items: [long], participants: ['Lena'] }), family, LIMITS);
        expect(result.errors).toEqual(['item_too_long']);
        expect(result.state?.items[0].text).toBe(long);
    });
    it('flags too many items and duplicates, with the form filled', () => {
        const many = Array.from({ length: 31 }, (_, i) => `P${i}`);
        expect(toFormState(JSON.stringify({ title: 'T', items: many, participants: ['Lena'] }), family, LIMITS).errors).toEqual([
            'too_many_items',
        ]);
        const dup = toFormState('{"title":"T","items":["Meer"," meer"],"participants":["Lena"]}', family, LIMITS);
        expect(dup.errors).toEqual(['items_duplicate']);
        expect(dup.state).not.toBeNull();
    });
    it('does not ask for participants: the form asks for them on Save', () => {
        expect(toFormState('{"title":"T","items":["a"]}', family, LIMITS).errors).toEqual([]);
    });
    it('refuses the wrong shape', () => {
        for (const bad of ['{"title":"T","items":"Meer"}', '{"title":5,"items":["a"]}', '{"title":"T","items":["a"],"participants":"Lena"}', '{"items":["a"]}']) {
            const result = toFormState(bad, family, LIMITS);
            expect(result.errors).toEqual(['import_bad_shape']);
            expect(result.state).toBeNull();
        }
    });
    it('refuses text without JSON', () => {
        expect(toFormState('Keine Ahnung', family, LIMITS)).toEqual({ state: null, unknownNames: [], errors: ['import_not_json'] });
    });
});

describe('toFormState with sections', () => {
    const grouped = JSON.stringify({
        title: 'Sommerferien',
        items: ['Egal wo'],
        sections: [
            { title: 'Unterkunft', items: ['Hotel', 'Camping'] },
            { title: 'Essen', items: ['Selber kochen'] },
        ],
    });
    it('imports sections after plain items', () => {
        const { state, errors } = toFormState(grouped, family, LIMITS);
        expect(errors).toEqual([]);
        expect(state!.items.map((i) => i.text)).toEqual(['Egal wo', 'Hotel', 'Camping', 'Selber kochen']);
        expect(state!.sections.map((s) => [s.title, s.start, s.position])).toEqual([
            ['Unterkunft', 1, null],
            ['Essen', 3, null],
        ]);
    });
    it('only sections, no plain items, is fine', () => {
        const { state, errors } = toFormState(JSON.stringify({ title: 'T', sections: [{ title: 'A', items: ['x'] }] }), family, LIMITS);
        expect(errors).toEqual([]);
        expect(state!.sections.map((s) => s.start)).toEqual([0]);
    });
    it('sections count toward maxItems', () => {
        const items = Array.from({ length: LIMITS.maxItems }, (_, i) => `p${i}`);
        const { errors } = toFormState(JSON.stringify({ title: 'T', items, sections: [{ title: 'A', items: ['mehr'] }] }), family, LIMITS);
        expect(errors).toContain('too_many_items');
    });
    it('neither items nor sections asks for items', () => {
        expect(toFormState('{"title":"T"}', family, LIMITS).errors).toContain('items_missing');
    });
    it('refuses sections of the wrong shape', () => {
        expect(toFormState('{"title":"T","sections":[{"title":"A"}]}', family, LIMITS).errors).toEqual(['import_bad_shape']);
        expect(toFormState('{"title":"T","sections":"A"}', family, LIMITS).errors).toEqual(['import_bad_shape']);
    });
    it('an empty imported section is flagged like a typed one', () => {
        const { errors } = toFormState('{"title":"T","items":["a"],"sections":[{"title":"Leer","items":[]}]}', family, LIMITS);
        expect(errors).toContain('section_empty');
    });
});
