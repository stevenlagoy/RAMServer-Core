import { useState, type FormEvent } from "react";
import { rankLabels } from "../../protocol/gofish";
import styles from "./RankPickerDialog.module.scss";

type Props = {
    open: boolean;
    playerName: string;
    ranks: number[];
    onChoose: (rank: number) => void;
    onClose: () => void;
};

export default function RankPickerDialog({ open, playerName, ranks, onChoose, onClose }: Props) {
    const [rank, setRank] = useState(ranks[0] ?? 1);

    if (!open) return null;

    function submit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (ranks.includes(rank)) onChoose(rank);
    }

    return (
        <div className={styles.backdrop} role="presentation" onClick={onClose}>
            <form
                className={styles.dialog}
                role="dialog"
                aria-modal="true"
                aria-labelledby="rank-picker-title"
                onSubmit={submit}
                onClick={(event) => event.stopPropagation()}
            >
                <button className={styles.close} type="button" aria-label="Close" onClick={onClose}>×</button>
                <h2 id="rank-picker-title">Ask {playerName}</h2>
                <label htmlFor="requested-rank">Which rank?</label>
                <select id="requested-rank" value={rank} onChange={(event) => setRank(Number(event.target.value))}>
                    {ranks.map((value) => (
                        <option key={value} value={value}>{rankLabels[value - 1]}</option>
                    ))}
                </select>
                <div className={styles.buttons}>
                    <button className={styles.cancel} type="button" onClick={onClose}>Cancel</button>
                    <button className={styles.confirm} type="submit">Ask</button>
                </div>
            </form>
        </div>
    );
}