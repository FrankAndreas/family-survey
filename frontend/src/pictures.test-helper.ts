import type { PictureLimits, PictureOut } from './pictures';

// Test data lives in a .ts file: check-texts reads every .tsx for texts outside the locales
export const PICTURE_LIMITS: PictureLimits = { max_question: 120, max_label: 40, max_category: 30, max_pairs: 20, max_upload_bytes: 15 * 1024 * 1024 };

export const picture = (id: string, label: string, category = ''): PictureOut => ({ id, label, category, width: 800, height: 600, uses: 0 });

export const strand = picture('p-strand', 'Strand', 'Ferien');
export const berge = picture('p-berge', 'Berge', 'Ferien');
export const pizza = picture('p-pizza', 'Pizza');
export const nameless = picture('p-nameless', '');

// Labels typed in the tests
export const KATZE = 'Katze';
export const MEER = 'Meer';

// A picture used by surveys (the page shows "in N Umfragen" and cannot delete it)
export const used = (id: string, label: string, uses: number) => ({ ...picture(id, label, 'Ferien'), uses });
export const strandUsed = used('p-strand', 'Strand', 2);
export const PASTA = 'Pasta';
export const ESSEN = 'Essen';
