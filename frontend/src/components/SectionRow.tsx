import { canMoveSection, moveSection, removeSection, renameSection, type FormSection } from '../sections';
import SectionHeading from './SectionHeading';

type Props = {
    // This row's heading, and all of them (moving and removing need its neighbours)
    section: FormSection;
    sections: FormSection[];
    // The list's length (entries or pairs)
    length: number;
    onChange: (sections: FormSection[]) => void;
    fixed?: boolean;
};

// One heading as a list row. The editors put these straight into their list beside the entries' rows, each keyed by
// its section, so React keeps every row by its key when one moves
export default function SectionRow({ section, sections, length, onChange, fixed }: Props) {
    const i = sections.indexOf(section);
    return (
        <li>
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
    );
}
