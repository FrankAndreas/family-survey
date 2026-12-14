import type { Limits } from './surveySchema';

// The shape /api/survey-schema has (backend schemas.SurveyImport), with the numbers given
export const sampleSchema = (limits: Limits = { maxTitle: 120, maxItem: 200, maxItems: 30, minItems: 1, maxSections: 10, maxSectionTitle: 60 }) => ({
    $id: 'family-survey/survey-import/v1',
    type: 'object',
    'x-min-entries': limits.minItems,
    properties: {
        title: { type: 'string', minLength: 1, maxLength: limits.maxTitle },
        items: {
            type: 'array',
            maxItems: limits.maxItems,
            items: { type: 'string', minLength: 1, maxLength: limits.maxItem },
        },
        sections: { type: 'array', maxItems: limits.maxSections, items: { $ref: '#/$defs/ImportSection' } },
        participants: { type: 'array', items: { type: 'string' } },
    },
    $defs: {
        ImportSection: {
            type: 'object',
            properties: {
                title: { type: 'string', minLength: 1, maxLength: limits.maxSectionTitle },
                items: { type: 'array', minItems: 1, maxItems: limits.maxItems, items: { type: 'string', minLength: 1, maxLength: limits.maxItem } },
            },
            required: ['title', 'items'],
        },
    },
    required: ['title'],
});

export const LIMITS: Limits = { maxTitle: 120, maxItem: 200, maxItems: 30, minItems: 1, maxSections: 10, maxSectionTitle: 60 };
