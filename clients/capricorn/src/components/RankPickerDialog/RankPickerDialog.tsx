import { useEffect, useRef } from "react";
import { rankLabels, rankSymbols } from "../../protocol/gofish";
import styles from "./RankPickerDialog.module.scss";

type Props = {
    open: boolean;
    playerName: string;
    ranks: number[];
    onChoose: (rank: number) => void;
    onClose: () => void;
};

export default function RankPickerDialog({ open, playerName, ranks, onChoose, onClose }: Props) {
    const firstRank = useRef<HTMLButtonElement>(null);

    useEffect(() => {
        if (open) firstRank.current?.focus();
    }, [open]);

    useEffect(() => {
        if (!open) return;
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === "Escape") onClose();
        };
        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, [open, onClose]);

    if (!open) return null;

    return (
        <div className={styles.backdrop} role="presentation" onClick={onClose}>
            <section
                className={styles.dialog}
                role="dialog"
                aria-modal="true"
                aria-labelledby="rank-picker-title"
                onClick={(event) => event.stopPropagation()}
            >
                <button className={styles.close} type="button" aria-label="Close" onClick={onClose}>×</button>
                <h2 id="rank-picker-title">Ask {playerName}</h2>
                <p>Choose a rank from your hand to request.</p>
                <div className={styles.ranks} aria-label="Available ranks">
                    {ranks.map((value) => (
                        <button
                            className={styles.rankButton}
                            key={value}
                            type="button"
                            aria-label={`Ask for ${rankLabels[value-1]}`}
                            onClick={() => onChoose(value)}
                        >
                            <span className={styles.rankSymbol} aria-hidden="true">{rankSymbols[value - 1]}</span>
                            <span className={styles.rankName}>{rankLabels[value - 1]}</span>
                        </button>
                    ))}
                </div>
                <button className={styles.cancel} type="button" onClick={onClose}>Cancel</button>
            </section>
        </div>
    );
}