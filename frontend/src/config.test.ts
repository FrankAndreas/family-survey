// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import api, { hubLinks } from './api';
import { forgetConfig } from './config';
import { guestLanguage } from './language';
import { loadPictureLimits } from './pictures';
import { PICTURE_LIMITS } from './pictures.test-helper';

const CONFIG = { hub_public_url: 'https://hub.example', logout_url: 'https://hub.example/logout', default_language: 'de', picture_limits: PICTURE_LIMITS };

afterEach(() => {
    vi.restoreAllMocks();
    forgetConfig();
});

describe('the app settings (/api/config)', () => {
    it('are fetched once per page load, whoever asks', async () => {
        const get = vi.spyOn(api, 'get').mockResolvedValue({ data: CONFIG });
        vi.spyOn(navigator, 'language', 'get').mockReturnValue('fr-CH');
        const [links, language, limits] = await Promise.all([hubLinks(), guestLanguage(), loadPictureLimits()]);
        await hubLinks();
        expect(get).toHaveBeenCalledTimes(1);
        expect(get).toHaveBeenCalledWith('/api/config');
        expect(links).toEqual({ login_url: CONFIG.hub_public_url, logout_url: CONFIG.logout_url });
        expect(language).toBe('de');
        expect(limits).toEqual(PICTURE_LIMITS);
    });
    it('a failed fetch is asked again next time', async () => {
        const get = vi.spyOn(api, 'get').mockRejectedValueOnce(new Error('down')).mockResolvedValue({ data: CONFIG });
        await expect(hubLinks()).rejects.toThrow('down');
        await expect(hubLinks()).resolves.toMatchObject({ login_url: CONFIG.hub_public_url });
        expect(get).toHaveBeenCalledTimes(2);
    });
});
