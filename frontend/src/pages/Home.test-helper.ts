import type { HomeOut } from '../surveys';

// Test data lives in a .ts file: check-texts reads every .tsx for texts outside the locales, and a survey's title is data
const admin = { id: 1, name: 'Admin', color: 'sky' };

export const toAnswer: HomeOut = {
    to_answer: [
        { id: 'a1', title: 'Wochenende', author: admin, round: 1, status: 'new' },
        { id: 'a2', title: 'Ferien', author: admin, round: 1, status: 'submitted' },
        { id: 'a3', title: 'Ausflug', author: admin, round: 2, status: 'check' },
    ],
    mine: [],
    drafts: [],
};

export const mine: HomeOut = {
    to_answer: [],
    mine: [
        { id: 'm1', title: 'Wochenende', round: 3, open: true, submitted: 2, total: 4 },
        { id: 'm2', title: 'Geburtstag', round: 1, open: false, submitted: 4, total: 4 },
    ],
    drafts: [],
};

export const withDrafts: HomeOut = {
    to_answer: [],
    mine: [],
    drafts: [
        { id: 'd1', title: '', kind: 'yes_no', size: 2 },
        { id: 'd2', title: 'Ferien', kind: 'pictures', size: 1 },
    ],
};

// A survey the person wrote and takes part in: in both lists from the server
export const ownAndAnswering: HomeOut = {
    to_answer: [
        { id: 'm1', title: 'Wochenende', author: admin, round: 3, status: 'new' },
        { id: 'a2', title: 'Ferien', author: { id: 2, name: 'Lena', color: 'pink' }, round: 1, status: 'submitted' },
    ],
    mine: [
        { id: 'm1', title: 'Wochenende', round: 3, open: true, submitted: 2, total: 4 },
        { id: 'm2', title: 'Geburtstag', round: 1, open: false, submitted: 4, total: 4 },
    ],
    drafts: [],
};
