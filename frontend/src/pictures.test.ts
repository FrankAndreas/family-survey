// @vitest-environment jsdom
import axios from 'axios';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import api from './api';
import i18n from './i18n';
import { megabytes, pictureError, sizeText, pictureUrl, uploadPicture } from './pictures';
import { PICTURE_LIMITS } from './pictures.test-helper';

const failure = (status: number, data: unknown) =>
    new axios.AxiosError('x', 'ERR', undefined, undefined, { status, data, statusText: '', headers: {}, config: {} as never });

describe('pictureUrl', () => {
    it('full size and thumbnail', () => {
        expect(pictureUrl('abc')).toBe('/api/pictures/abc');
        expect(pictureUrl('abc', 'thumb')).toBe('/api/pictures/abc?size=thumb');
    });
});

describe('uploadPicture', () => {
    it('sends no label for a chosen file and an empty one when given', async () => {
        const post = vi.spyOn(api, 'post').mockResolvedValue({ data: {} });
        await uploadPicture(new File(['x'], 'a.png', { type: 'image/png' }));
        await uploadPicture(new Blob(['x'], { type: 'image/png' }), '');
        const [first, second] = post.mock.calls.map((c) => c[1] as FormData);
        expect(first.has('label')).toBe(false);
        expect(second.get('label')).toBe('');
        expect(second.has('file')).toBe(true);
    });
});

describe('pictureError', () => {
    it('a 413 page that is no JSON and the backend code both name the size in MB', () => {
        expect(pictureError(failure(413, '<html>'), PICTURE_LIMITS)).toBe(i18n.t('errors.picture_too_big', { max: 15 }));
        expect(pictureError(failure(413, { detail: { code: 'picture_too_big', max: 15728640 } }), PICTURE_LIMITS)).toBe(
            i18n.t('errors.picture_too_big', { max: 15 }),
        );
    });

    it('other codes use their own text', () => {
        expect(pictureError(failure(422, { detail: 'link_not_allowed' }), PICTURE_LIMITS)).toBe(i18n.t('errors.link_not_allowed'));
    });

});

describe('sizes', () => {
    beforeEach(() => i18n.changeLanguage('en'));
    afterEach(() => i18n.changeLanguage('de'));

    it('sizeText: MB with one decimal, KB below 1 MB', () => {
        expect(sizeText(9 * 1024 * 1024)).toBe('9 MB');
        expect(sizeText(9.44 * 1024 * 1024)).toBe('9.4 MB');
        expect(sizeText(512 * 1024)).toBe('512 KB');
    });

    it('sizeText: nothing is 0 KB, a few bytes 1 KB, just under 1 MB already 1 MB', () => {
        expect(sizeText(0)).toBe('0 KB');
        expect(sizeText(10)).toBe('1 KB');
        expect(sizeText(1024 * 1024 - 100)).toBe('1 MB');
    });

    it('megabytes', () => expect(megabytes(15 * 1024 * 1024)).toBe(15));
});

describe('loadPictureLimits', () => {
    // A fresh module each time: it keeps the limits for the page's lifetime
    async function fresh() {
        vi.resetModules();
        const freshApi = (await import('./api')).default;
        const { loadPictureLimits } = await import('./pictures');
        return { get: vi.spyOn(freshApi, 'get'), loadPictureLimits };
    }
    afterEach(() => vi.restoreAllMocks());

    it('asks once per page load', async () => {
        const { get, loadPictureLimits } = await fresh();
        get.mockResolvedValue({ data: { picture_limits: PICTURE_LIMITS } });
        expect(await loadPictureLimits()).toEqual(PICTURE_LIMITS);
        expect(await loadPictureLimits()).toEqual(PICTURE_LIMITS);
        expect(get).toHaveBeenCalledTimes(1);
        expect(get).toHaveBeenCalledWith('/api/config');
    });

    it('a failed load is forgotten: the next call asks again', async () => {
        const { get, loadPictureLimits } = await fresh();
        get.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ data: { picture_limits: PICTURE_LIMITS } });
        await expect(loadPictureLimits()).rejects.toThrow('offline');
        expect(await loadPictureLimits()).toEqual(PICTURE_LIMITS);
        expect(get).toHaveBeenCalledTimes(2);
    });
});
