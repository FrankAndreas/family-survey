import { useRef, useState, type KeyboardEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { pictureUrl } from '../pictures';
import type { RoundItemOut } from '../surveys';
import { BUTTON_SECONDARY } from '../ui';
import Modal from './Modal';

type Side = 'a' | 'b';
type Props = { item: RoundItemOut; value: Side | undefined; onChange: (value: Side) => void; number: number };

const SIDES: Side[] = ['a', 'b'];

// One pair of a picture survey: two pictures side by side, one to choose (a radio group; a choice is required, so
// tapping the chosen one again keeps it). A magnifier in each picture's corner opens it full screen
export default function PairChoice({ item, value, onChange, number }: Props) {
    const { t } = useTranslation();
    const [enlarged, setEnlarged] = useState<Side | null>(null);
    const buttons = useRef<Record<Side, HTMLButtonElement | null>>({ a: null, b: null });
    const picture = { a: item.picture_a, b: item.picture_b };
    // The label, or "Bild A" / "Bild B" where there is none
    const name = (side: Side) => (side === 'a' ? item.label_a : item.label_b) || t('pictures.alt', { side: side.toUpperCase() });
    const named = Boolean(item.label_a || item.label_b);
    const groupName = named ? t('answer.pairName', { n: number, a: name('a'), b: name('b') }) : t('form.pair', { n: number });

    const move = (event: KeyboardEvent, from: Side) => {
        const forward = event.key === 'ArrowRight' || event.key === 'ArrowDown';
        if (!forward && event.key !== 'ArrowLeft' && event.key !== 'ArrowUp') return;
        event.preventDefault();
        const to: Side = forward ? 'b' : 'a';
        // At the end the choice stays where it is
        if (to === from && value === from) return;
        onChange(to);
        buttons.current[to]?.focus();
    };

    return (
        <div className="space-y-2">
            <div className="relative">
                <div role="radiogroup" aria-label={groupName} className="grid grid-cols-2 gap-3">
                    {SIDES.map((side) => {
                        const chosen = value === side;
                        return (
                            <button
                                key={side}
                                ref={(el) => void (buttons.current[side] = el)}
                                type="button"
                                role="radio"
                                aria-checked={chosen}
                                tabIndex={value === undefined || chosen ? 0 : -1}
                                onClick={() => onChange(side)}
                                onKeyDown={(event) => move(event, side)}
                                className={`relative flex flex-col gap-2 rounded-lg border-4 p-1 text-center focus:outline-none focus:ring-2 focus:ring-accent ${
                                    chosen ? 'border-accent' : 'border-line'
                                } ${value !== undefined && !chosen ? 'opacity-70' : ''}`}
                            >
                                <img src={pictureUrl(picture[side]!)} alt="" loading="lazy" className="aspect-square w-full rounded object-contain" />
                                <span className="font-medium">
                                    {chosen && <span aria-hidden>✓ </span>}
                                    {name(side)}
                                </span>
                            </button>
                        );
                    })}
                </div>
                {/* On each picture's corner, but outside the radio group: a button can't sit inside another */}
                <div className="pointer-events-none absolute inset-x-0 top-0 grid grid-cols-2 gap-3">
                    {SIDES.map((side) => (
                        <div key={side} className="flex justify-end p-2">
                            <button
                                type="button"
                                className="pointer-events-auto flex h-11 w-11 items-center justify-center rounded-full border border-line bg-card/90 hover:bg-hover focus:outline-none focus:ring-2 focus:ring-accent"
                                aria-label={t('answer.enlarge', { name: name(side) })}
                                onClick={() => setEnlarged(side)}
                            >
                                <span aria-hidden>🔍</span>
                            </button>
                        </div>
                    ))}
                </div>
            </div>
            {enlarged && (
                <Modal
                    label={name(enlarged)}
                    onClose={() => setEnlarged(null)}
                    overlayClassName="fixed inset-0 z-30 flex items-center justify-center bg-page/90 p-2"
                    className="flex max-h-full w-full max-w-4xl flex-col items-center gap-2"
                >
                    <img src={pictureUrl(picture[enlarged]!)} alt={name(enlarged)} className="min-h-0 max-w-full flex-1 rounded object-contain" />
                    <button type="button" className={BUTTON_SECONDARY} onClick={() => setEnlarged(null)}>
                        {t('pictures.close')}
                    </button>
                </Modal>
            )}
        </div>
    );
}
