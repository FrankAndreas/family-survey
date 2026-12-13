import { AxiosError, AxiosHeaders } from 'axios';
import { beforeAll, describe, expect, it, vi } from 'vitest';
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
    it('sends a list', async () => {
        const put = vi.spyOn(api, 'put').mockResolvedValue({ data: {} });
        await surveys.submitAnswers('abc', { 1: 'yes' });
        expect(put).toHaveBeenCalledWith('/api/surveys/abc/answers', { answers: [{ item_id: 1, value: 'yes' }] });
    });
});

describe('errorCode', () => {
    it('finds the code alone or with values, else null', () => {
        expect(surveys.errorCode(failure({ detail: 'round_closed' }))).toBe('round_closed');
        expect(surveys.errorCode(failure({ detail: { code: 'items_locked', n: 2 } }))).toBe('items_locked');
        expect(surveys.errorCode(new Error('x'))).toBeNull();
    });
});
