import type { ResultsOut, SurveyView } from '../surveys';
import { open } from './SurveyForm.test-helper';

// Test data lives in a .ts file: check-texts reads every .tsx for texts outside the locales, and names are data
const admin = { id: 1, name: 'Admin', color: '#38bdf8' };
const lena = { id: 2, name: 'Lena', color: '#f472b6' };
const tim = { id: 3, name: 'Tim', color: '#34d399' };
const mia = { id: 4, name: 'Mia', color: '#fbbf24' };

const answer = (person: typeof lena, item_id: number, value: 'yes' | 'maybe' | 'no', old_wording = false) => ({
    person,
    item_id,
    value,
    old_wording,
});

// Round 1: Wandern + Strand (Strand became See in round 2, Zoo was dropped); round 2 (open): Wandern, See, Kino (new)
export const results: ResultsOut = {
    rounds: [
        {
            number: 1,
            opened_at: '2026-12-01T10:00:00Z',
            closed_at: '2026-12-03T10:00:00Z',
            submitted: 3,
            total: 4,
            items: [
                { item_id: 10, text: 'Wandern', picture_a: null, picture_b: null, label_a: null, label_b: null },
                { item_id: 11, text: 'Strand', picture_a: null, picture_b: null, label_a: null, label_b: null },
                { item_id: 12, text: 'Zoo', picture_a: null, picture_b: null, label_a: null, label_b: null },
            ],
            sections: [],
            answers: [
                answer(lena, 10, 'yes'),
                answer(tim, 10, 'yes'),
                answer(mia, 10, 'maybe'),
                answer(lena, 11, 'no'),
                answer(tim, 11, 'no'),
                answer(mia, 11, 'yes'),
                answer(lena, 12, 'yes'),
                answer(tim, 12, 'no'),
                answer(mia, 12, 'no'),
            ],
        },
        {
            number: 2,
            opened_at: '2026-12-05T10:00:00Z',
            closed_at: null,
            submitted: 1,
            total: 4,
            items: [
                { item_id: 10, text: 'Wandern', picture_a: null, picture_b: null, label_a: null, label_b: null },
                { item_id: 11, text: 'See', picture_a: null, picture_b: null, label_a: null, label_b: null },
                { item_id: 13, text: 'Kino', picture_a: null, picture_b: null, label_a: null, label_b: null },
            ],
            sections: [],
            answers: [
                answer(lena, 10, 'yes'),
                answer(lena, 11, 'no', true),
                answer(lena, 13, 'maybe'),
            ],
        },
    ],
};

// The open round of the same survey as the author sees it: Lena submitted, Tim hasn't, Mia must check, Admin left the app
export const openView: SurveyView = {
    ...open,
    round: { ...open.round, number: 2, opened_at: '2026-12-05T10:00:00Z' },
    participants: [
        { person: lena, active: true, submitted: true, needs_check: false },
        { person: tim, active: true, submitted: false, needs_check: false },
        { person: mia, active: true, submitted: true, needs_check: true },
        { person: admin, active: false, submitted: false, needs_check: false },
    ],
};

export const closedView: SurveyView = {
    ...openView,
    round: { ...openView.round, closed_at: '2026-12-06T10:00:00Z' },
};

export const closedResults: ResultsOut = {
    rounds: [results.rounds[0], { ...results.rounds[1], closed_at: '2026-12-06T10:00:00Z', submitted: 3 }],
};

// Round 3 drops item 13 and brings 14; used to check row order
export const threeRounds: ResultsOut = {
    rounds: [
        ...results.rounds,
        {
            number: 3,
            opened_at: '2026-12-08T10:00:00Z',
            closed_at: null,
            submitted: 0,
            total: 4,
            items: [
                { item_id: 14, text: 'Pizza', picture_a: null, picture_b: null, label_a: null, label_b: null },
                { item_id: 10, text: 'Wandern', picture_a: null, picture_b: null, label_a: null, label_b: null },
            ],
            sections: [],
            answers: [],
        },
    ],
};

// Admin left the app but had submitted before: counted as submitted, listed as such
export const openViewInactiveSubmitted: SurveyView = {
    ...openView,
    participants: openView.participants!.map((p) => (p.person.id === admin.id ? { ...p, submitted: true } : p)),
};

// threeRounds with headings: round 3 puts both its items under "Essen"; in round 2 See and Kino were under "Draussen"
export const FOOD = 'Essen';
export const OUT = 'Draussen';
export const sectionedRounds: ResultsOut = {
    rounds: [
        threeRounds.rounds[0],
        { ...threeRounds.rounds[1], sections: [{ position: 0, title: OUT, start: 1 }] },
        { ...threeRounds.rounds[2], sections: [{ position: 0, title: FOOD, start: 0 }] },
    ],
};
