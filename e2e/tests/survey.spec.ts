import { expect, test, type Page } from '@playwright/test';
import { answerAll, login, newPerson, openStarted, otherPage, personButton, sentHome, withTheme } from './helpers';

const answer = (page: Page, item: string, value: 'Yes' | 'Maybe' | 'No') =>
    page.getByRole('group', { name: item, exact: true }).getByRole('button', { name: value }).click();

// The whole life of a survey: asked, answered, reworded, closed, sent again, compared
for (const theme of ['aurora', 'light']) test(`a survey through two rounds (${theme})`, async ({ browser, page, request }) => {
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const tim = await newPerson(request);
    const lenaPage = await otherPage(browser);
    await withTheme(page, theme);
    await withTheme(lenaPage, theme);
    const errors = await login(page, author.name);
    const lenaErrors = await login(lenaPage, lena.name);

    // The author asks Lena and Tim
    await page.getByRole('link', { name: 'New survey' }).click();
    await page.getByRole('textbox', { name: 'Title' }).fill('Weekend');
    await page.getByRole('textbox', { name: 'Item 1' }).fill('Zoo');
    await page.getByRole('button', { name: '+ Add item' }).click();
    await page.getByRole('textbox', { name: 'Item 2' }).fill('Cinema');
    await personButton(page, lena.name).click();
    await personButton(page, tim.name).click();
    await page.getByRole('button', { name: 'Start survey' }).click();
    await openStarted(page, 'Weekend');
    await expect(page.getByText('0 of 2 submitted').first()).toBeVisible();
    const id = new URL(page.url()).pathname.split('/')[2];

    // Lena answers
    await lenaPage.reload();
    await lenaPage.getByRole('link', { name: /Weekend/ }).click();
    await expect(lenaPage.getByRole('button', { name: 'Submit' })).toBeDisabled();
    await answer(lenaPage, 'Zoo', 'Yes');
    await answer(lenaPage, 'Cinema', 'Maybe');
    await lenaPage.getByRole('button', { name: 'Submit' }).click();
    await sentHome(lenaPage, 'Weekend');

    // The author sees one of two, and rewords Zoo
    await page.reload();
    await expect(page.getByText('1 of 2 submitted').first()).toBeVisible();
    await page.getByRole('link', { name: 'Edit' }).click();
    await page.getByRole('textbox', { name: 'Item 1' }).fill('Animal park');
    await expect(page.getByText('1 has already answered')).toBeVisible();
    await page.getByRole('button', { name: 'Save changes' }).click();
    await expect(page.getByText('1 of 2 submitted').first()).toBeVisible();
    await expect(page.getByText('answered the old wording')).toBeVisible();

    // Lena is asked to check, and submits again
    await lenaPage.reload();
    await expect(lenaPage.getByText('changed, please check')).toBeVisible();
    await lenaPage.getByRole('link', { name: /Weekend/ }).click();
    await expect(lenaPage.getByText('Changed, before: «Zoo»')).toBeVisible();
    await lenaPage.getByRole('button', { name: 'Submit' }).click();
    await sentHome(lenaPage, 'Weekend');
    await expect(lenaPage.getByText('changed, please check')).toHaveCount(0);

    // Closed: nothing is left for Lena
    await page.getByRole('button', { name: 'Close', exact: true }).click();
    await expect(page.getByRole('link', { name: 'Send again' })).toBeVisible();
    await lenaPage.goto('/');
    await expect(lenaPage.getByText('No surveys yet')).toBeVisible();

    // Sent again with a new item: Lena and Tim answer
    await page.getByRole('link', { name: 'Send again' }).click();
    await page.getByRole('button', { name: '+ Add item' }).click();
    await page.getByRole('textbox', { name: 'Item 3' }).fill('Swimming');
    await page.getByRole('button', { name: 'Start new round' }).click();
    await openStarted(page, 'Weekend');
    await expect(page.getByText('Round 2 · 0 of 2 submitted')).toBeVisible();
    await answerAll(request, lena, id);
    await answerAll(request, tim, id, 'no');
    await page.reload();
    await expect(page.getByText('2 of 2 submitted').first()).toBeVisible();
    await page.getByRole('button', { name: 'Close', exact: true }).click();
    await expect(page.getByRole('link', { name: 'Send again' })).toBeVisible();

    // Two columns; Swimming did not exist in round 1
    await expect(page.getByRole('columnheader', { name: /^Round \d/ })).toHaveCount(2);
    await expect(page.getByRole('row', { name: /Swimming/ }).getByTitle('not in this round')).toHaveCount(1);
    await page.getByRole('row', { name: /Swimming/ }).getByRole('button').click();
    await expect(page.getByRole('dialog')).toContainText(tim.name);

    expect(errors).toEqual([]);
    expect(lenaErrors).toEqual([]);
});
