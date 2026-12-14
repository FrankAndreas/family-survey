import { canMoveSection, moveSection, removeSection, renameSection, type FormSection } from '../sections';
import SectionHeading from './SectionHeading';

type Props = {
    sections: FormSection[];
    // The list's length (entries or pairs)
    length: number;
    // The headings shown here: those starting at this index of the list
    at: number;
    onChange: (sections: FormSection[]) => void;
    fixed?: boolean;
};

// The headings that start at one place in the list, as list rows
export default function SectionHeadings({ sections, length, at, onChange, fixed }: Props) {
    return sections.map((section, i) =>
        section.start === at ? (
            <li key={section.key}>
                <SectionHeading
                    section={section}
                    n={i + 1}
                    fixed={fixed}
                    canMoveUp={canMoveSection(sections, length, i, -1)}
                    canMoveDown={canMoveSection(sections, length, i, 1)}
                    onRename={(title) => onChange(renameSection(sections, section.key, title))}
                    onMove={(by) => onChange(moveSection(sections, length, section.key, by))}
                    onRemove={() => onChange(removeSection(sections, section.key))}
                />
            </li>
        ) : null,
    );
}
