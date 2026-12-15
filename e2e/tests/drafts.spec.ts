import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { login, newPerson, otherPage, personButton } from './helpers';

async function noViolations(page: Page, state: string) {
    const { violations } = await new AxeBuilder({ page })
        .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'])
        .analyze();
    expect(violations.filter(v => v.impact === 'serious' || v.impact === 'critical').map(v => `${v.id}: ${v.nodes.map(n => n.target.join(' ')).join(', ')}`), state).toEqual([]);
}

// Prepared now, finished later: only the author sees the draft until it is started
test('a draft is saved, stays private, and is started later', async ({ browser, page, request }) => {
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const lenaPage = await otherPage(browser);
    const errors = await login(page, author.name);
    const lenaErrors = await login(lenaPage, lena.name);

    // Started and saved unfinished
    await page.getByRole('link', { name: 'New survey' }).click();
    await page.getByRole('textbox', { name: 'Title' }).fill('Summer holidays');
    await page.getByRole('textbox', { name: 'Item 1' }).fill('Beach');
    await page.getByRole('button', { name: 'Save draft' }).click();
    await expect(page.getByRole('heading', { name: 'Draft' })).toBeVisible();
    const id = new URL(page.url()).pathname.split('/')[2];
    await page.goto('/');
    await expect(page.getByRole('heading', { name: 'Drafts' })).toBeVisible();
    await expect(page.getByRole('link', { name: /Summer holidays/ })).toContainText('Draft · 1 item');
    await noViolations(page, 'start page with a draft');

    // Lena sees nothing of it, not even by its address
    await lenaPage.reload();
    await expect(lenaPage.getByText('No surveys yet')).toBeVisible();
    await lenaPage.goto(`/s/${id}`);
    await expect(lenaPage.getByRole('heading', { name: 'This survey no longer exists' })).toBeVisible();

    // Finished later and started for Lena
    await page.getByRole('link', { name: /Summer holidays/ }).click();
    await expect(page.getByRole('textbox', { name: 'Item 1' })).toHaveValue('Beach');
    await page.getByRole('button', { name: '+ Add item' }).click();
    await page.getByRole('textbox', { name: 'Item 2' }).fill('Mountains');
    await page.getByRole('button', { name: 'Save draft' }).click();
    await expect(page.getByRole('status').filter({ hasText: 'Saved.' })).toBeVisible();
    await page.getByRole('button', { name: 'Start survey' }).click();
    await expect(page.getByText('Choose who gets the survey.')).toBeVisible();
    await noViolations(page, 'draft asking for people');
    await personButton(page, lena.name).click();
    await page.getByRole('button', { name: 'Start survey' }).click();
    await expect(page.getByRole('heading', { name: 'Summer holidays' })).toBeVisible();
    await expect(page.getByText('0 of 1 submitted').first()).toBeVisible();

    // Lena answers it
    await lenaPage.goto('/');
    await lenaPage.getByRole('link', { name: /Summer holidays/ }).click();
    for (const item of ['Beach', 'Mountains'])
        await lenaPage.getByRole('group', { name: item, exact: true }).getByRole('button', { name: 'Yes' }).click();
    await lenaPage.getByRole('button', { name: 'Submit' }).click();
    await expect(lenaPage.getByRole('status')).toContainText('Submitted.');

    // No drafts left
    await page.goto('/');
    await expect(page.getByRole('heading', { name: 'Drafts' })).toHaveCount(0);

    expect(errors).toEqual([]);
    expect(lenaErrors.filter(e => !e.includes('404'))).toEqual([]);
});

// The author who takes part answers their own survey: they land on it after starting, and it shows once at home
test('an author who takes part lands on the answer page and finds it once at home', async ({ page, request }) => {
    const author = await newPerson(request);
    const errors = await login(page, author.name);

    await page.getByRole('link', { name: 'New survey' }).click();
    await page.getByRole('textbox', { name: 'Title' }).fill('Own weekend');
    await page.getByRole('textbox', { name: 'Item 1' }).fill('Hike');
    await page.getByRole('button', { name: 'Save draft' }).click();
    await expect(page.getByRole('heading', { name: 'Draft' })).toBeVisible();
    await page.getByRole('button', { name: 'Start survey' }).click();
    await personButton(page, author.name).click();
    await page.getByRole('button', { name: 'Start survey' }).click();

    await expect(page.getByRole('link', { name: 'View results' })).toBeVisible();
    expect(new URL(page.url()).pathname).not.toMatch(/results$/);

    await page.goto('/');
    await expect(page.getByRole('heading', { name: 'Open for you' })).toHaveCount(0);
    await expect(page.getByText('Own weekend')).toHaveCount(1);
    await expect(page.getByText('Your answer:')).toBeVisible();
    await page.getByRole('link', { name: 'Answer', exact: true }).click();
    await expect(page.getByRole('link', { name: 'View results' })).toBeVisible();
    await page.getByRole('link', { name: 'View results' }).click();
    await expect(page.getByRole('link', { name: 'Answer', exact: true })).toBeVisible();
    expect(errors).toEqual([]);
});
