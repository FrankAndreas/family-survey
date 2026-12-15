import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { answerAll, login, newPerson, sentHome, startPictureSurvey, startSurvey, withTheme } from './helpers';

async function noViolations(page: Page, state: string) {
    const { violations } = await new AxeBuilder({ page })
        .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'])
        .analyze();
    expect(violations.filter(v => v.impact === 'serious' || v.impact === 'critical').map(v => `${v.id}: ${v.nodes.map(n => n.target.join(' ')).join(', ')}`), state).toEqual([]);
}

// Every theme the hub offers (only the person's theme in the answer the page sees is changed)
for (const theme of ['aurora', 'light', 'pastel']) test(`no serious accessibility violations (${theme})`, async ({ page, request }) => {
    await withTheme(page, theme);
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const id = await startSurvey(request, author, 'Weekend', ['Zoo', 'Cinema'], [lena]);
    await answerAll(request, lena, id, 'maybe');
    const errors = await login(page, author.name);
    await expect(page.getByRole('heading', { name: 'Surveys', exact: true })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
    await noViolations(page, '/');

    await page.goto('/new');
    await expect(page.getByRole('heading', { name: 'New survey' })).toBeVisible();
    await noViolations(page, '/new');

    // The results, with the table and a cell's names open
    await page.goto(`/s/${id}/results`);
    await expect(page.getByRole('heading', { name: 'Weekend' })).toBeVisible();
    await noViolations(page, 'results');
    await page.getByRole('row', { name: /Zoo/ }).getByRole('button').click();
    await expect(page.getByRole('dialog')).toBeVisible();
    await noViolations(page, 'names');

    // The answer page of a participant, unanswered and then answered
    const second = await newPerson(request);
    const other = await startSurvey(request, author, 'Barbecue', ['Saturday'], [second]);
    await login(page, second.name);
    await page.goto(`/s/${other}`);
    await expect(page.getByRole('heading', { name: 'Barbecue' })).toBeVisible();
    await noViolations(page, 'answer');
    await page.getByRole('group', { name: 'Saturday' }).getByRole('button', { name: 'Yes' }).click();
    await page.getByRole('button', { name: 'Submit' }).click();
    await sentHome(page, 'Barbecue');
    await noViolations(page, 'start page after sending');
    await page.goto(`/s/${other}`);
    await expect(page.getByRole('status')).toContainText('Submitted.');
    await noViolations(page, 'answer submitted');

    // The answer page of a picture survey, and "Meine Bilder"
    const pictureSurvey = await startPictureSurvey(request, author, 'Colours', [second]);
    await page.goto(`/s/${pictureSurvey}`);
    await expect(page.getByRole('heading', { name: 'Colours' })).toBeVisible();
    await expect(page.getByRole('radiogroup')).toBeVisible();
    await noViolations(page, 'picture answer');
    await page.getByRole('radio').first().click();
    await noViolations(page, 'picture answer chosen');
    await login(page, author.name);
    await page.goto('/pictures');
    await expect(page.getByRole('heading', { name: 'My pictures' })).toBeVisible();
    await page.getByRole('button', { name: 'Blue' }).click();
    await expect(page.getByRole('dialog')).toBeVisible();
    await noViolations(page, 'my pictures');
    expect(errors).toEqual([]);
});
