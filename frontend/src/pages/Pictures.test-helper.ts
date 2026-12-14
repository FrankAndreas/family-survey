import type { ResultsOut, RoundItemOut, SurveyView } from '../surveys';
import { open, people } from './SurveyForm.test-helper';

// Test data lives in a .ts file: check-texts reads every .tsx for texts outside the locales, and labels are data
export const QUESTION = 'Welches gefällt dir besser?';

export const pairItem = (item_id: number, a: string, b: string, label_a: string, label_b: string, more: Partial<RoundItemOut> = {}): RoundItemOut => ({
    item_id,
    text: label_a || label_b ? `${label_a} / ${label_b}` : '',
    changed_at: null,
    previous_text: null,
    changed_since_my_submit: false,
    picture_a: a,
    picture_b: b,
    label_a,
    label_b,
    ...more,
});

// Pair 1: Strand / Berge; pair 2 has no labels at all
export const strandBerge = pairItem(20, 'p-strand', 'p-berge', 'Strand', 'Berge');
export const unlabelled = pairItem(21, 'p-katze', 'p-hund', '', '');

// The open round of a picture survey as its author sees it (2 pairs, 2 pictures used nowhere else)
export const pictureOpen: SurveyView = {
    ...open,
    kind: 'pictures',
    question: QUESTION,
    only_here_pictures: 2,
    round: { ...open.round, items: [strandBerge, unlabelled] },
};
export const pictureClosed: SurveyView = { ...pictureOpen, round: { ...pictureOpen.round, closed_at: '2026-12-02T10:00:00Z' } };

// The same survey for someone who answers it
export const pictureAsParticipant: SurveyView = {
    ...pictureOpen,
    is_author: false,
    is_participant: true,
    only_here_pictures: null,
    participants: null,
    default_participants: null,
};

// Pair 1 had its labels changed after this person submitted
export const pictureChanged: SurveyView = {
    ...pictureAsParticipant,
    my_answers: { '20': 'a', '21': 'b' },
    my_submitted_at: '2026-12-02T10:00:00Z',
    round: {
        ...pictureOpen.round,
        items: [pairItem(20, 'p-strand', 'p-berge', 'Meer', 'Berge', { previous_text: 'Strand / Berge', changed_since_my_submit: true }), unlabelled],
    },
};

const lena = people[1];
const tim = people[2];
const mia = people[3];
const answer = (person: typeof lena, item_id: number, value: 'a' | 'b', old_wording = false) => ({ person, item_id, value, old_wording });

// Round 1: pair 20 (3 : 1) and pair 22 (even); round 2: pair 20 again, pair 22 replaced by pair 23
export const pictureResults: ResultsOut = {
    rounds: [
        {
            number: 1,
            opened_at: '2026-12-01T10:00:00Z',
            closed_at: '2026-12-03T10:00:00Z',
            submitted: 4,
            total: 4,
            items: [
                { item_id: 20, text: 'Strand / Berge', picture_a: 'p-strand', picture_b: 'p-berge', label_a: 'Strand', label_b: 'Berge' },
                { item_id: 22, text: '', picture_a: 'p-katze', picture_b: 'p-hund', label_a: '', label_b: '' },
            ],
            sections: [],
            answers: [
                answer(lena, 20, 'a'),
                answer(tim, 20, 'a'),
                answer(mia, 20, 'a'),
                answer(people[0], 20, 'b'),
                answer(lena, 22, 'a'),
                answer(tim, 22, 'b'),
            ],
        },
        {
            number: 2,
            opened_at: '2026-12-05T10:00:00Z',
            closed_at: null,
            submitted: 1,
            total: 4,
            items: [
                { item_id: 20, text: 'Meer / Berge', picture_a: 'p-strand', picture_b: 'p-berge', label_a: 'Meer', label_b: 'Berge' },
                { item_id: 23, text: 'Pizza / Pasta', picture_a: 'p-pizza', picture_b: 'p-pasta', label_a: 'Pizza', label_b: 'Pasta' },
            ],
            sections: [],
            answers: [answer(lena, 20, 'b', true), answer(lena, 23, 'a')],
        },
    ],
};
