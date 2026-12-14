import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { login, newPerson, otherPage, personButton } from './helpers';

async function noViolations(page: Page, state: string) {
    const { violations } = await new AxeBuilder({ page })
        .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'])
        .analyze();
    expect(violations.filter(v => v.impact === 'serious' || v.impact === 'critical').map(v => `${v.id}: ${v.nodes.map(n => n.target.join(' ')).join(', ')}`), state).toEqual([]);
}

// Headings group a survey's items; a section's shortcut answers all of its items at once
test('sections: created in the form, answered with the shortcut, shown in the results', async ({ browser, page, request }) => {
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const lenaPage = await otherPage(browser);
    const errors = await login(page, author.name);
    const lenaErrors = await login(lenaPage, lena.name);

    await page.getByRole('link', { name: 'New survey' }).click();
    await page.getByRole('textbox', { name: 'Title' }).fill('Holidays');
    await page.getByRole('button', { name: '+ Section' }).click();
    await page.getByRole('textbox', { name: 'Section 1' }).fill('Stay');
    await page.getByRole('textbox', { name: 'Item 1' }).fill('Hotel');
    // The heading went to the end: move it up past Hotel, so Hotel is under it
    await page.getByRole('button', { name: 'Move section 1 up' }).click();
    await page.getByRole('button', { name: '+ Add item' }).click();
    await page.getByRole('textbox', { name: 'Item 2' }).fill('Camping');
    await page.getByRole('button', { name: '+ Section' }).click();
    await page.getByRole('textbox', { name: 'Section 2' }).fill('Adventure');
    await page.getByRole('button', { name: '+ Add item' }).click();
    await page.getByRole('textbox', { name: 'Item 3' }).fill('Climbing');
    await personButton(page, lena.name).click();
    await noViolations(page, 'form with sections');
    await page.getByRole('button', { name: 'Start survey' }).click();
    await expect(page.getByRole('heading', { name: 'Holidays' })).toBeVisible();

    // Lena: yes to Stay one by one, then "All: No" for Adventure
    await lenaPage.goto('/');
    await lenaPage.getByRole('link', { name: /Holidays/ }).click();
    await expect(lenaPage.getByRole('heading', { name: 'Stay', level: 2 })).toBeVisible();
    await expect(lenaPage.getByRole('heading', { name: 'Adventure', level: 2 })).toBeVisible();
    await noViolations(lenaPage, 'answer page with sections');
    await lenaPage.getByRole('button', { name: 'All in “Stay”: Yes' }).click();
    await lenaPage.getByRole('group', { name: 'Camping', exact: true }).getByRole('button', { name: 'Maybe' }).click();
    await lenaPage.getByRole('button', { name: 'All in “Adventure”: No' }).click();
    await lenaPage.getByRole('button', { name: 'Submit' }).click();
    await expect(lenaPage.getByRole('status')).toContainText('Submitted.');

    // The author sees the headings in the results, with the answers under them
    await page.reload();
    const table = page.getByRole('table');
    await expect(table.getByRole('columnheader', { name: 'Stay' })).toBeVisible();
    await expect(table.getByRole('columnheader', { name: 'Adventure' })).toBeVisible();
    await expect(table.getByRole('row', { name: /Hotel/ })).toContainText('1·0·0');
    await expect(table.getByRole('row', { name: /Camping/ })).toContainText('0·1·0');
    await expect(table.getByRole('row', { name: /Climbing/ })).toContainText('0·0·1');

    expect(errors).toEqual([]);
    expect(lenaErrors).toEqual([]);
});
