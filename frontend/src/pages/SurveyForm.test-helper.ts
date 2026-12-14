import type { PersonOut, SurveyView } from '../surveys';

// Test data lives in a .ts file: check-texts reads every .tsx for texts outside the locales, and names are data
export const people: PersonOut[] = [
    { id: 1, name: 'Admin', color: '#38bdf8' },
    { id: 2, name: 'Lena', color: '#f472b6' },
    { id: 3, name: 'Tim', color: '#34d399' },
    { id: 4, name: 'Mia', color: '#fbbf24' },
];
const by = (id: number) => people.find((p) => p.id === id)!;

export const open: SurveyView = {
    id: 's1',
    title: 'Wochenende',
    kind: 'yes_no',
    question: null,
    only_here_pictures: 0,
    author: by(1),
    is_author: true,
    is_participant: false,
    draft: false,
    round: {
        number: 1,
        opened_at: '2026-12-01T10:00:00Z',
        closed_at: null,
        items: [
            { item_id: 10, text: 'Wandern', changed_at: null, previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
            { item_id: 11, text: 'See', changed_at: null, previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
        ],
        sections: [],
    },
    my_answers: null,
    my_submitted_at: null,
    participants: [
        { person: by(2), active: true, submitted: true, needs_check: false },
        { person: by(3), active: true, submitted: true, needs_check: false },
        { person: by(4), active: true, submitted: false, needs_check: false },
    ],
    default_participants: [2, 3, 4],
};

export const closed: SurveyView = { ...open, round: { ...open.round, closed_at: '2026-12-02T10:00:00Z' } };

// What the forms in the tests send
export const newBody = { title: 'Ferien', kind: 'yes_no', items: ['Berge', 'Meer'], pairs: [], sections: [], participants: [2] };
export const againBody = {
    title: 'Wochenende',
    items: [
        { item_id: 10, text: 'Wandern' },
        { item_id: 11, text: 'See' },
        { item_id: null, text: 'Museum' },
    ],
    sections: [],
    pairs: [],
    participants: [2, 3],
};

// The same survey as a participant gets it: no lists of people
export const participantOnly = (view: SurveyView): SurveyView => ({
    ...view,
    is_author: false,
    is_participant: true,
    participants: null,
    default_participants: null,
});

// A draft: not sent, nobody in it, one item so far, no title yet
export const draftView: SurveyView = {
    ...open,
    id: 'd1',
    title: '',
    draft: true,
    only_here_pictures: 0,
    round: { ...open.round, opened_at: null, items: [open.round.items[0]] },
    participants: [],
    default_participants: [],
};
export const DRAFT_TITLE = 'Ausflug';
