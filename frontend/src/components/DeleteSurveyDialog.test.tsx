// @vitest-environment jsdom
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import i18n from '../i18n';
import DeleteSurveyDialog from './DeleteSurveyDialog';

beforeAll(() => i18n.changeLanguage('de'));

const BOX = 'Auch die Bilder löschen, die nur diese Umfrage verwendet (2)';

describe('DeleteSurveyDialog', () => {
    it('offers an unticked box for the pictures only this survey uses', async () => {
        const onConfirm = vi.fn();
        const user = userEvent.setup();
        render(<DeleteSurveyDialog onlyHere={2} onConfirm={onConfirm} onCancel={vi.fn()} />);
        const box = screen.getByRole('checkbox', { name: BOX });
        expect(box).not.toBeChecked();
        await user.click(screen.getByRole('button', { name: 'Endgültig löschen' }));
        expect(onConfirm).toHaveBeenLastCalledWith(false);
        await user.click(box);
        await user.click(screen.getByRole('button', { name: 'Endgültig löschen' }));
        expect(onConfirm).toHaveBeenLastCalledWith(true);
    });

    it('has no box when no picture is only used here', () => {
        render(<DeleteSurveyDialog onlyHere={0} onConfirm={vi.fn()} onCancel={vi.fn()} />);
        expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    });

    it('Abbrechen and Escape cancel', async () => {
        const onCancel = vi.fn();
        const user = userEvent.setup();
        render(<DeleteSurveyDialog onlyHere={null} onConfirm={vi.fn()} onCancel={onCancel} />);
        await user.click(screen.getByRole('button', { name: 'Abbrechen' }));
        await user.keyboard('{Escape}');
        expect(onCancel).toHaveBeenCalledTimes(2);
    });
});
