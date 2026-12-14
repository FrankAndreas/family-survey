import type { FormSection } from './sections';

// A heading for the component tests
export const SECTION_TITLE = 'Essen';
export const heading = (start: number, position: number | null = null, title = SECTION_TITLE): FormSection => ({ key: `h-${start}-${title}`, position, title, start });
