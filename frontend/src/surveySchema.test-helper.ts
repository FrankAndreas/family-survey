import type { Limits } from './surveySchema';

// The shape /api/survey-schema has (backend schemas.SurveyImport), with the numbers given
export const sampleSchema = (limits: Limits = { maxTitle: 120, maxItem: 200, maxItems: 30, minItems: 1 }) => ({
    $id: 'family-survey/survey-import/v1',
    type: 'object',
    properties: {
        title: { type: 'string', minLength: 1, maxLength: limits.maxTitle },
        items: {
            type: 'array',
            minItems: limits.minItems,
            maxItems: limits.maxItems,
            items: { type: 'string', minLength: 1, maxLength: limits.maxItem },
        },
        participants: { type: 'array', items: { type: 'string' } },
    },
    required: ['title', 'items'],
});

export const LIMITS: Limits = { maxTitle: 120, maxItem: 200, maxItems: 30, minItems: 1 };
