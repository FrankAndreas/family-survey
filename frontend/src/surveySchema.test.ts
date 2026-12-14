import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { stubBrowser } from './browserStubs.test-helper';
import { sampleSchema } from './surveySchema.test-helper';

stubBrowser('en');
let mod: typeof import('./surveySchema');
let api: typeof import('./api').default;
beforeAll(async () => {
    mod = await import('./surveySchema');
    api = (await import('./api')).default;
});
afterEach(() => {
    vi.restoreAllMocks();
    mod.forgetSchema();
});

describe('limitsOf', () => {
    it('reads the limits from the schema, the section ones from its $defs', () => {
        const limits = { maxTitle: 50, maxItem: 80, maxItems: 7, minItems: 2, maxSections: 4, maxSectionTitle: 25 };
        expect(mod.limitsOf(sampleSchema(limits))).toEqual(limits);
    });
    it('refuses a schema without the section title limit', () => {
        const broken = sampleSchema() as { $defs: { ImportSection: { properties: Record<string, unknown> } } };
        delete broken.$defs.ImportSection.properties.title;
        expect(() => mod.limitsOf(broken)).toThrow();
    });
    it('refuses a schema without maxItems, instead of giving undefined limits', () => {
        const broken = sampleSchema() as { properties: { items: Record<string, unknown> } };
        delete broken.properties.items.maxItems;
        expect(() => mod.limitsOf(broken)).toThrow();
    });
});

describe('loadSchema', () => {
    it('fetches once for two calls', async () => {
        const get = vi.spyOn(api, 'get').mockResolvedValue({ data: sampleSchema() });
        const [a, b] = await Promise.all([mod.loadSchema(), mod.loadSchema()]);
        expect(get).toHaveBeenCalledTimes(1);
        expect(get).toHaveBeenCalledWith('/api/survey-schema');
        expect(a.limits.maxItems).toBe(30);
        expect(b).toBe(a);
        expect(JSON.parse(a.text).$id).toBe('family-survey/survey-import/v1');
    });
    it('fetches again after a failed load', async () => {
        const get = vi.spyOn(api, 'get').mockRejectedValueOnce(new Error('down')).mockResolvedValue({ data: sampleSchema() });
        await expect(mod.loadSchema()).rejects.toThrow('down');
        await expect(mod.loadSchema()).resolves.toMatchObject({ limits: { maxTitle: 120 } });
        expect(get).toHaveBeenCalledTimes(2);
    });
});
