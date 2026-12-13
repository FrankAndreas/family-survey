import { expect, test } from '@playwright/test';
import { login, newPerson } from './helpers';

// Nothing is wider than the screen
const sideways = () => document.documentElement.scrollWidth - document.documentElement.clientWidth;

test('the start page fits the phone', async ({ page, request }) => {
    const parent = await newPerson(request);
    const errors = await login(page, parent.name);
    await expect(page.getByRole('heading', { name: 'Surveys' })).toBeVisible();
    expect(await page.evaluate(sideways)).toBeLessThanOrEqual(0);
    expect(errors).toEqual([]);
});
