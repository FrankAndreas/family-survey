import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { login, newPerson } from './helpers';

async function noViolations(page: Page, state: string) {
    const { violations } = await new AxeBuilder({ page })
        .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'])
        .analyze();
    expect(violations.filter(v => v.impact === 'serious' || v.impact === 'critical').map(v => `${v.id}: ${v.nodes.map(n => n.target.join(' ')).join(', ')}`), state).toEqual([]);
}

// Every theme the hub offers (only the person's theme in the answer the page sees is changed)
for (const theme of ['aurora', 'light', 'pastel']) test(`no serious accessibility violations (${theme})`, async ({ page, request }) => {
    await page.route('**/api/me', async route => {
        if (route.request().method() !== 'GET') return route.fallback();
        const response = await route.fetch();
        await route.fulfill({ response, json: { ...(await response.json()), theme } });
    });
    const parent = await newPerson(request);
    const errors = await login(page, parent.name);
    await expect(page.getByRole('heading', { name: 'Surveys' })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
    await noViolations(page, '/');
    expect(errors).toEqual([]);
});
