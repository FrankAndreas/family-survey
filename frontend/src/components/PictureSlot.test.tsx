// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SlotValue } from '../surveyForm';
import i18n from '../i18n';
import * as pictures from '../pictures';
import { nameless, pizza, strand, KATZE, MEER, PICTURE_LIMITS } from '../pictures.test-helper';
import { failure } from '../pages/Answer.test-helper';
import PictureSlot from './PictureSlot';

vi.mock('../pictures', async (original) => ({
    ...(await original<typeof import('../pictures')>()),
    uploadPicture: vi.fn(),
    pictureFromLink: vi.fn(),
    patchPicture: vi.fn(),
    listPictures: vi.fn(),
    pictureCategories: vi.fn(),
}));
const uploadPicture = vi.mocked(pictures.uploadPicture);
const pictureFromLink = vi.mocked(pictures.pictureFromLink);
const patchPicture = vi.mocked(pictures.patchPicture);

beforeAll(() => i18n.changeLanguage('de'));
beforeEach(() => {
    vi.resetAllMocks();
    vi.mocked(pictures.pictureCategories).mockResolvedValue({ categories: [{ name: 'Ferien', count: 1 }], uncategorised: 0 });
    vi.mocked(pictures.listPictures).mockResolvedValue([pizza]);
});

const asSlot = (p: pictures.PictureOut): SlotValue => ({ pictureId: p.id, label: p.label, category: p.category });
const onChange = vi.fn();
function Harness({ start = null, carried = false, locked = false }: { start?: SlotValue | null; carried?: boolean; locked?: boolean }) {
    const [value, setValue] = useState<SlotValue | null>(start);
    return (
        <PictureSlot
            value={value}
            onChange={(v) => {
                onChange(v);
                setValue(v);
            }}
            limits={PICTURE_LIMITS}
            side="A"
            pairNumber={1}
            carried={carried}
            locked={locked}
        />
    );
}
const png = (name = 'strand.png', size?: number) => {
    const file = new File(['x'], name, { type: 'image/png' });
    if (size !== undefined) Object.defineProperty(file, 'size', { value: size });
    return file;
};
const paste = (target: HTMLElement, files: File[]) =>
    fireEvent.paste(target, { clipboardData: { items: files.map((f) => ({ kind: 'file', type: f.type, getAsFile: () => f })), files } });

describe('PictureSlot', () => {
    it('a picture that arrives after the page changed meanwhile goes to the newest onChange', async () => {
        const user = userEvent.setup();
        let arrive: (p: pictures.PictureOut) => void = () => undefined;
        uploadPicture.mockReturnValue(new Promise((resolve) => (arrive = resolve)));
        const first = vi.fn();
        const second = vi.fn();
        const slot = (change: typeof first) => (
            <PictureSlot value={null} onChange={change} limits={PICTURE_LIMITS} side="A" pairNumber={1} />
        );
        const { rerender } = render(slot(first));
        await user.upload(screen.getByLabelText('Datei wählen'), png());
        // The other slot of the pair delivered its picture first, so the form (and onChange) is new
        rerender(slot(second));
        arrive(strand);
        await waitFor(() => expect(second).toHaveBeenCalledWith(asSlot(strand)));
        expect(first).not.toHaveBeenCalled();
    });

    it('a chosen file uploads without a label and shows the picture with its label', async () => {
        const user = userEvent.setup();
        uploadPicture.mockResolvedValue(strand);
        render(<Harness />);
        const file = png();
        await user.upload(screen.getByLabelText('Datei wählen'), file);
        expect(uploadPicture).toHaveBeenCalledWith(file);
        expect(await screen.findByDisplayValue('Strand')).toBeInTheDocument();
        expect(onChange).toHaveBeenLastCalledWith(asSlot(strand));
        expect(screen.getByRole('img', { name: 'Bild A' })).toHaveAttribute('src', '/api/pictures/p-strand?size=thumb');
    });

    it('a file past the limit is refused in the browser, without a request', async () => {
        const user = userEvent.setup();
        render(<Harness />);
        await user.upload(screen.getByLabelText('Datei wählen'), png('big.png', PICTURE_LIMITS.max_upload_bytes + 1));
        expect(await screen.findByRole('alert')).toHaveTextContent('höchstens 15 MB');
        expect(uploadPicture).not.toHaveBeenCalled();
    });

    it('a pasted image uploads with an empty label', async () => {
        uploadPicture.mockResolvedValue(nameless);
        render(<Harness />);
        const file = png('image.png');
        paste(screen.getByRole('group', { name: 'Bild A, Paar 1' }), [file]);
        await screen.findByRole('img', { name: 'Bild A' });
        expect(uploadPicture).toHaveBeenCalledWith(file, '');
    });

    it('a paste into a locked slot does nothing: no upload, the picture stays', () => {
        render(<Harness start={asSlot(strand)} carried locked />);
        paste(screen.getByRole('group', { name: 'Bild A, Paar 1' }), [png()]);
        expect(uploadPicture).not.toHaveBeenCalled();
        expect(onChange).not.toHaveBeenCalled();
        expect(screen.getByRole('img', { name: 'Bild A' })).toHaveAttribute('src', '/api/pictures/p-strand?size=thumb');
    });

    it('a paste while an upload is still running does nothing', async () => {
        const user = userEvent.setup();
        let arrive: (p: pictures.PictureOut) => void = () => undefined;
        uploadPicture.mockReturnValueOnce(new Promise((resolve) => (arrive = resolve)));
        render(<Harness />);
        await user.upload(screen.getByLabelText('Datei wählen'), png());
        expect(await screen.findByRole('status')).toBeInTheDocument();
        paste(screen.getByRole('group', { name: 'Bild A, Paar 1' }), [png('image.png')]);
        expect(uploadPicture).toHaveBeenCalledTimes(1);
        arrive(strand);
        expect(await screen.findByDisplayValue('Strand')).toBeInTheDocument();
        expect(onChange).toHaveBeenCalledTimes(1);
    });

    it('pasted text is left alone', () => {
        render(<Harness />);
        fireEvent.paste(screen.getByRole('textbox', { name: 'Link zu einem Bild' }), {
            clipboardData: { items: [{ kind: 'string', type: 'text/plain', getAsFile: () => null }], files: [] },
        });
        expect(uploadPicture).not.toHaveBeenCalled();
    });

    it('a link uploads through the backend', async () => {
        const user = userEvent.setup();
        pictureFromLink.mockResolvedValue(strand);
        render(<Harness />);
        await user.type(screen.getByRole('textbox', { name: 'Link zu einem Bild' }), 'https://example.org/a.jpg');
        await user.click(screen.getByRole('button', { name: 'Von Link holen' }));
        expect(pictureFromLink).toHaveBeenCalledWith('https://example.org/a.jpg');
        expect(await screen.findByDisplayValue('Strand')).toBeInTheDocument();
    });

    it('a refused link shows its error text', async () => {
        const user = userEvent.setup();
        pictureFromLink.mockRejectedValue(failure(422, 'link_not_allowed'));
        render(<Harness />);
        await user.type(screen.getByRole('textbox', { name: 'Link zu einem Bild' }), 'http://192.168.1.1/');
        await user.click(screen.getByRole('button', { name: 'Von Link holen' }));
        expect(await screen.findByRole('alert')).toHaveTextContent(i18n.t('errors.link_not_allowed'));
        expect(screen.queryByRole('img')).not.toBeInTheDocument();
    });

    it('"Aus meinen Bildern" opens the picker, and a picked picture fills the slot', async () => {
        const user = userEvent.setup();
        render(<Harness />);
        await user.click(screen.getByRole('button', { name: 'Aus meinen Bildern' }));
        await user.click(await screen.findByRole('button', { name: 'Pizza' }));
        expect(onChange).toHaveBeenLastCalledWith(asSlot(pizza));
        expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
        expect(screen.getByDisplayValue('Pizza')).toBeInTheDocument();
    });

    it('a category typed in is saved to the picture', async () => {
        const user = userEvent.setup();
        patchPicture.mockResolvedValue({ ...pizza, category: 'Essen' });
        render(<Harness start={asSlot(pizza)} />);
        await user.type(screen.getByRole('combobox', { name: 'Kategorie A' }), ' Essen');
        await user.tab();
        await waitFor(() => expect(patchPicture).toHaveBeenCalledWith('p-pizza', { category: 'Essen' }));
    });

    it('a label typed for a picture without one is saved to the picture too', async () => {
        const user = userEvent.setup();
        uploadPicture.mockResolvedValue(nameless);
        patchPicture.mockResolvedValue({ ...nameless, label: KATZE });
        render(<Harness />);
        paste(screen.getByRole('group', { name: 'Bild A, Paar 1' }), [png()]);
        await user.type(await screen.findByRole('textbox', { name: 'Beschriftung A' }), KATZE);
        await user.tab();
        await waitFor(() => expect(patchPicture).toHaveBeenCalledWith('p-nameless', { label: KATZE }));
        expect(onChange).toHaveBeenLastCalledWith({ ...asSlot(nameless), label: KATZE });
    });

    it('a label changed for a picture that has one stays in the slot only', async () => {
        const user = userEvent.setup();
        uploadPicture.mockResolvedValue(strand);
        render(<Harness />);
        await user.upload(screen.getByLabelText('Datei wählen'), png());
        const label = await screen.findByRole('textbox', { name: 'Beschriftung A' });
        await user.clear(label);
        await user.type(label, MEER);
        await user.tab();
        expect(patchPicture).not.toHaveBeenCalled();
        expect(onChange).toHaveBeenLastCalledWith({ ...asSlot(strand), label: MEER });
    });

    it('"Bild ändern" empties the slot again', async () => {
        const user = userEvent.setup();
        render(<Harness start={asSlot(strand)} />);
        await user.click(screen.getByRole('button', { name: 'Bild ändern' }));
        expect(onChange).toHaveBeenLastCalledWith(null);
        expect(screen.getByRole('button', { name: 'Aus meinen Bildern' })).toBeInTheDocument();
    });

    it('a picture that came with the round: its label is never saved to the picture, no category field', async () => {
        const user = userEvent.setup();
        render(<Harness start={asSlot(nameless)} carried />);
        expect(screen.queryByRole('combobox', { name: 'Kategorie A' })).not.toBeInTheDocument();
        await user.type(screen.getByRole('textbox', { name: 'Beschriftung A' }), KATZE);
        await user.tab();
        expect(patchPicture).not.toHaveBeenCalled();
        expect(onChange).toHaveBeenLastCalledWith({ ...asSlot(nameless), label: KATZE });
    });

    it('a carried slot that is replaced behaves like a new one', async () => {
        const user = userEvent.setup();
        uploadPicture.mockResolvedValue(nameless);
        patchPicture.mockResolvedValue({ ...nameless, label: KATZE });
        render(<Harness start={asSlot(strand)} carried />);
        await user.click(screen.getByRole('button', { name: 'Bild ändern' }));
        await user.upload(screen.getByLabelText('Datei wählen'), png());
        await user.type(await screen.findByRole('textbox', { name: 'Beschriftung A' }), KATZE);
        await user.tab();
        await waitFor(() => expect(patchPicture).toHaveBeenCalledWith('p-nameless', { label: KATZE }));
        expect(screen.getByRole('combobox', { name: 'Kategorie A' })).toBeInTheDocument();
    });

    it('a locked slot keeps its picture: no change button, the label stays editable', async () => {
        const user = userEvent.setup();
        render(<Harness start={asSlot(strand)} carried locked />);
        expect(screen.queryByRole('button', { name: 'Bild ändern' })).not.toBeInTheDocument();
        await user.type(screen.getByRole('textbox', { name: 'Beschriftung A' }), '!');
        expect(onChange).toHaveBeenLastCalledWith({ ...asSlot(strand), label: `${strand.label}!` });
    });
    it('a paste into a slot that already has a picture does nothing', () => {
        render(<Harness start={asSlot(strand)} />);
        paste(screen.getByRole('group', { name: 'Bild A, Paar 1' }), [png('image.png')]);
        expect(uploadPicture).not.toHaveBeenCalled();
        expect(onChange).not.toHaveBeenCalled();
    });

    it('Enter in the link field while an upload is running starts no second request', async () => {
        const user = userEvent.setup();
        let arrive: (p: pictures.PictureOut) => void = () => undefined;
        uploadPicture.mockReturnValueOnce(new Promise((resolve) => (arrive = resolve)));
        render(<Harness />);
        const field = screen.getByRole('textbox', { name: 'Link zu einem Bild' });
        await user.type(field, 'https://example.org/a.jpg');
        await user.upload(screen.getByLabelText('Datei wählen'), png());
        await user.type(field, '{Enter}');
        expect(pictureFromLink).not.toHaveBeenCalled();
        arrive(strand);
        expect(await screen.findByDisplayValue('Strand')).toBeInTheDocument();
    });

    it('Enter in the link field takes the link', async () => {
        const user = userEvent.setup();
        pictureFromLink.mockResolvedValue(strand);
        render(<Harness />);
        await user.type(screen.getByRole('textbox', { name: 'Link zu einem Bild' }), 'https://example.org/a.jpg{Enter}');
        expect(pictureFromLink).toHaveBeenCalledWith('https://example.org/a.jpg');
        expect(await screen.findByDisplayValue('Strand')).toBeInTheDocument();
    });

    it('the same file chosen again after a refusal is tried again', async () => {
        const user = userEvent.setup();
        uploadPicture.mockRejectedValueOnce(failure(422, 'picture_unreadable')).mockResolvedValueOnce(strand);
        render(<Harness />);
        const file = png();
        await user.upload(screen.getByLabelText('Datei wählen'), file);
        expect(await screen.findByRole('alert')).toHaveTextContent(i18n.t('errors.picture_unreadable'));
        await user.upload(screen.getByLabelText('Datei wählen'), file);
        expect(await screen.findByDisplayValue('Strand')).toBeInTheDocument();
        expect(uploadPicture).toHaveBeenCalledTimes(2);
    });

    it('a category saved for a picture that was swapped meanwhile leaves the new picture alone', async () => {
        const user = userEvent.setup();
        let answer: (p: pictures.PictureOut) => void = () => undefined;
        patchPicture.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
        render(<Harness start={asSlot(pizza)} />);
        await user.type(screen.getByRole('combobox', { name: 'Kategorie A' }), ' Essen');
        await user.tab();
        await waitFor(() => expect(patchPicture).toHaveBeenCalledWith('p-pizza', { category: 'Essen' }));
        await user.click(screen.getByRole('button', { name: 'Bild ändern' }));
        vi.mocked(pictures.listPictures).mockResolvedValue([strand]);
        await user.click(screen.getByRole('button', { name: 'Aus meinen Bildern' }));
        await user.click(await screen.findByRole('button', { name: 'Strand' }));
        onChange.mockClear();
        answer({ ...pizza, category: 'Essen' });
        await new Promise((resolve) => setTimeout(resolve, 0));
        expect(onChange).not.toHaveBeenCalled();
        expect(screen.getByRole('combobox', { name: 'Kategorie A' })).toHaveValue('Ferien');
    });
});
