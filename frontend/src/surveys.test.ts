import { AxiosError, AxiosHeaders } from 'axios';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import type { SurveyView } from './surveys';
import { stubBrowser } from './browserStubs.test-helper';

stubBrowser('en');
let surveys: typeof import('./surveys');
let api: typeof import('./api').default;
beforeAll(async () => {
    surveys = await import('./surveys');
    api = (await import('./api')).default;
});

const failure = (data: unknown) =>
    new AxiosError('failed', '400', undefined, undefined, {
        status: 400,
        statusText: '',
        headers: {},
        config: { headers: new AxiosHeaders() },
        data,
    });

describe('submitAnswers', () => {
    it('sends the list with the round and each changed_at', async () => {
        const put = vi.spyOn(api, 'put').mockResolvedValue({ data: {} });
        const view = {
            round: { number: 3, items: [{ item_id: 1, changed_at: '2026-12-01T10:00:00' }] },
        } as unknown as SurveyView;
        await surveys.submitAnswers('abc', view, { 1: 'yes' });
        expect(put).toHaveBeenCalledWith('/api/surveys/abc/answers', {
            round: 3,
            answers: [{ item_id: 1, value: 'yes', changed_at: '2026-12-01T10:00:00' }],
        });
    });
});

describe('errorCode', () => {
    it('finds the code alone or with values, else null', () => {
        expect(surveys.errorCode(failure({ detail: 'round_closed' }))).toBe('round_closed');
        expect(surveys.errorCode(failure({ detail: { code: 'items_locked', n: 2 } }))).toBe('items_locked');
        expect(surveys.errorCode(new Error('x'))).toBeNull();
    });
});

describe('deleteSurvey', () => {
    it('keeps the pictures by default and deletes the survey-only ones when asked', async () => {
        const del = vi.spyOn(api, 'delete').mockResolvedValue({ data: null });
        await surveys.deleteSurvey('abc');
        expect(del).toHaveBeenLastCalledWith('/api/surveys/abc', { params: undefined });
        await surveys.deleteSurvey('abc', true);
        expect(del).toHaveBeenLastCalledWith('/api/surveys/abc', { params: { pictures: 'delete' } });
    });
});
