import api from './api';

// The limits the form and the import check, read from the backend's import schema (/api/survey-schema): the backend
// keeps them in one place (limits.py), so the page keeps no copy of its own
export type Limits = { maxTitle: number; maxItem: number; maxItems: number; minItems: number };
export type LoadedSchema = { schema: object; text: string; limits: Limits };

const number = (value: unknown, where: string): number => {
    if (typeof value !== 'number') throw new Error(`survey schema without ${where}`);
    return value;
};

type Shape = { properties?: { title?: { maxLength?: unknown }; items?: { maxItems?: unknown; minItems?: unknown; items?: { maxLength?: unknown } } } };

// A schema that lost a limit is an error, never limits of undefined (which would let every form through)
export function limitsOf(schema: object): Limits {
    const props = (schema as Shape).properties;
    return {
        maxTitle: number(props?.title?.maxLength, 'title.maxLength'),
        maxItem: number(props?.items?.items?.maxLength, 'items.items.maxLength'),
        maxItems: number(props?.items?.maxItems, 'items.maxItems'),
        minItems: number(props?.items?.minItems, 'items.minItems'),
    };
}

let loading: Promise<LoadedSchema> | null = null;

// Once per page load; a failed load is forgotten, so a retry asks again
export function loadSchema(): Promise<LoadedSchema> {
    if (!loading) {
        loading = api.get<object>('/api/survey-schema').then(({ data }) => ({
            schema: data,
            text: JSON.stringify(data, null, 2),
            limits: limitsOf(data),
        }));
        loading.catch(() => {
            loading = null;
        });
    }
    return loading;
}

// Tests start without a remembered schema
export function forgetSchema(): void {
    loading = null;
}
