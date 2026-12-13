import { expect, test } from '@playwright/test';
import { login, newPerson, personButton } from './helpers';

// A survey planned in the family chat: the AI's answer (with prose and a code fence) is pasted, the form is filled,
// and Save creates it
test('a survey imported from a chat answer', async ({ page, request }) => {
    const author = await newPerson(request);
    const lena = await newPerson(request);
    const errors = await login(page, author.name);

    await page.getByRole('link', { name: 'New survey' }).click();
    await page.getByRole('button', { name: 'Import JSON' }).click();
    const json = JSON.stringify({ title: 'Holidays', items: ['Sea', 'Mountains'], participants: [lena.name.toLowerCase(), 'Grandma'] });
    await page.getByRole('textbox', { name: "The AI's answer or JSON" }).fill(`Here you go:\n\n\`\`\`json\n${json}\n\`\`\`\nHave fun!`);
    await page.getByRole('button', { name: 'Take it' }).click();

    await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue('Holidays');
    await expect(page.getByRole('textbox', { name: 'Item 1' })).toHaveValue('Sea');
    await expect(page.getByRole('textbox', { name: 'Item 2' })).toHaveValue('Mountains');
    await expect(personButton(page, lena.name)).toHaveAttribute('aria-pressed', 'true');
    await expect(page.getByText('Not found: Grandma')).toBeVisible();

    await page.getByRole('button', { name: 'Start survey' }).click();
    await expect(page.getByRole('heading', { name: 'Holidays' })).toBeVisible();
    await expect(page.getByText('0 of 1 submitted').first()).toBeVisible();
    expect(errors).toEqual([]);
});
