// Sections in the form: headings over the item (or pair) list, each starting at an index into it and running up to the
// next heading. They are kept as start markers, so the list itself stays as it was; moving an entry across a heading
// moves the heading's start instead (the entry keeps its place in the list and changes section).

// key: for React; position: the section's place in the round it came from (renames on an open round name it), null
// for a heading added here
export type FormSection = { key: string; position: number | null; title: string; start: number };
export type Group<S = FormSection> = { section: S | null; from: number; to: number };

let counter = 0;
const newKey = () => `section-${++counter}`;

export const addSection = (sections: FormSection[], length: number): FormSection[] => [
    ...sections,
    { key: newKey(), position: null, title: '', start: length },
];

export const renameSection = (sections: FormSection[], key: string, title: string): FormSection[] =>
    sections.map((s) => (s.key === key ? { ...s, title } : s));

// Its entries stay, under the heading above (or none)
export const removeSection = (sections: FormSection[], key: string): FormSection[] => sections.filter((s) => s.key !== key);

const bounds = (sections: FormSection[], length: number, i: number) => ({
    low: i > 0 ? sections[i - 1].start : 0,
    high: i < sections.length - 1 ? sections[i + 1].start : length,
});

// A heading moves past one entry at a time, never past another heading
export function moveSection(sections: FormSection[], length: number, key: string, by: -1 | 1): FormSection[] {
    const i = sections.findIndex((s) => s.key === key);
    if (i < 0) return sections;
    const { low, high } = bounds(sections, length, i);
    const start = sections[i].start + by;
    if (start < low || start > high) return sections;
    return sections.map((s, j) => (j === i ? { ...s, start } : s));
}

export const canMoveSection = (sections: FormSection[], length: number, i: number, by: -1 | 1): boolean => {
    const { low, high } = bounds(sections, length, i);
    const start = sections[i].start + by;
    return start >= low && start <= high;
};

// The heading an entry at `index` would cross moving by `by`: up, the last heading right above it; down, the first
// heading right below it. -1: none, the entry swaps with its neighbour
const crossed = (sections: FormSection[], index: number, by: -1 | 1): number => {
    if (by === -1) {
        for (let i = sections.length - 1; i >= 0; i--) if (sections[i].start === index) return i;
        return -1;
    }
    return sections.findIndex((s) => s.start === index + 1);
};

export const canMoveItem = (sections: FormSection[], length: number, index: number, by: -1 | 1): boolean =>
    crossed(sections, index, by) >= 0 || (index + by >= 0 && index + by < length);

export function moveItem<T>(items: T[], sections: FormSection[], index: number, by: -1 | 1): { items: T[]; sections: FormSection[] } {
    const heading = crossed(sections, index, by);
    if (heading >= 0) {
        // Up: the heading moves below the entry; down: above it
        const start = sections[heading].start - by;
        return { items, sections: sections.map((s, j) => (j === heading ? { ...s, start } : s)) };
    }
    if (index + by < 0 || index + by >= items.length) return { items, sections };
    const next = [...items];
    [next[index], next[index + by]] = [next[index + by], next[index]];
    return { items: next, sections };
}

// The entry at `index` is gone: the headings after it move up by one
export const onItemRemoved = (sections: FormSection[], index: number): FormSection[] =>
    sections.map((s) => (s.start > index ? { ...s, start: s.start - 1 } : s));

// The list cut at the headings: entries before the first heading (if any) without one, then each heading with its
// entries (none for an empty one)
// (also for a round's stored sections, which the answer page and the results show)
export function groups<S extends { start: number }>(sections: S[], length: number): Group<S>[] {
    const out: Group<S>[] = [];
    const first = sections.length ? sections[0].start : length;
    if (first > 0 || sections.length === 0) out.push({ section: null, from: 0, to: first });
    sections.forEach((section, i) => out.push({ section, from: section.start, to: i < sections.length - 1 ? sections[i + 1].start : length }));
    return out;
}

// From the round as stored ({position, title, start}) to the form's
export const fromRound = (sections: { position: number; title: string; start: number }[]): FormSection[] =>
    sections.map((s) => ({ key: newKey(), position: s.position, title: s.title, start: s.start }));
