import { AxiosError, type AxiosResponse } from 'axios';
import type { SurveyView } from '../surveys';

// Test data lives in a .ts file: check-texts reads every .tsx for texts outside the locales, and an item's wording is data
const admin = { id: 1, name: 'Admin', color: 'sky' };

export const survey: SurveyView = {
    id: 's1',
    title: 'Wochenende',
    kind: 'yes_no',
    question: null,
    only_here_pictures: null,
    author: admin,
    is_author: false,
    is_participant: true,
    draft: false,
    round: {
        number: 1,
        opened_at: '2026-12-01T10:00:00Z',
        closed_at: null,
        items: [
            { item_id: 10, text: 'Wandern', changed_at: '2026-12-01T10:00:00Z', previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
            { item_id: 11, text: 'See', changed_at: '2026-12-01T10:00:00Z', previous_text: null, changed_since_my_submit: false, picture_a: null, picture_b: null, label_a: null, label_b: null },
        ],
        sections: [],
    },
    my_answers: null,
    my_submitted_at: null,
    participants: null,
    default_participants: null,
};

export const submitted: SurveyView = {
    ...survey,
    my_answers: { '10': 'yes', '11': 'no' },
    my_submitted_at: '2026-12-02T10:00:00Z',
};

// Item 11 was reworded from "Strand" after the person's submit; the earlier answer stays
export const reworded: SurveyView = {
    ...submitted,
    round: {
        ...survey.round,
        items: [
            survey.round.items[0],
            { ...survey.round.items[1], previous_text: 'Strand', changed_since_my_submit: true },
        ],
    },
};

export const asAuthor: SurveyView = { ...survey, is_author: true, is_participant: false };
export const authorAndParticipant: SurveyView = { ...survey, is_author: true, is_participant: true };

// What axios throws for an answer with this status and detail
export function failure(status: number, detail: unknown): AxiosError {
    const response = { status, data: { detail }, statusText: '', headers: {}, config: {} } as AxiosResponse;
    return new AxiosError('failed', 'ERR_BAD_REQUEST', undefined, undefined, response);
}

// Item 11 was reworded after this page was loaded: the reload shows the new wording with a new changed_at
export const rewordedLater: SurveyView = {
    ...submitted,
    round: {
        ...survey.round,
        items: [
            survey.round.items[0],
            { ...survey.round.items[1], text: 'Badesee', changed_at: '2026-12-03T10:00:00Z', previous_text: 'See', changed_since_my_submit: true },
        ],
    },
};

export const closedForAuthor: SurveyView = {
    ...authorAndParticipant,
    round: { ...survey.round, closed_at: '2026-12-05T10:00:00Z' },
};

// Wandern before any heading, See under "Draussen", Kino under "Drinnen"
export const OUTSIDE = 'Draussen';
export const INSIDE = 'Drinnen';
export const sectioned: SurveyView = {
    ...survey,
    round: {
        ...survey.round,
        items: [...survey.round.items, { ...survey.round.items[1], item_id: 12, text: 'Kino' }],
        sections: [
            { position: 0, title: OUTSIDE, start: 1 },
            { position: 1, title: INSIDE, start: 2 },
        ],
    },
};
