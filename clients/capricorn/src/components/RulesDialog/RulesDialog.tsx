import styles from "./RulesDialog.module.scss";

type Props = {
    open: boolean;
    onClose: () => void;
};

export default function RulesDialog({ open, onClose }: Props) {
    if (!open) return null;

    return (
        <div className={styles.backdrop} role="presentation" onClick={onClose}>
            <section
                className={styles.dialog}
                role="dialog"
                aria-modal="true"
                aria-labelledby="rules-title"
                onClick={(event) => event.stopPropagation()}
            >
                <button className={styles.close} aria-label="Close rules" onClick={onClose}>×</button>
                <p className={styles.eyebrow}>A quick refresher</p>
                <h2 id="rules-title">How to play</h2>
                <ol>
                    <li>Ask another player for a rank you hold.</li>
                    <li>If they have cards of that rank, take them and keep your turn.</li>
                    <li>If they do not, go fish from the pool.</li>
                    <li>Collect all four suits of a rank to make a book.</li>
                    <li>The player with the most books wins.</li>
                </ol>
            </section>
        </div>
    );
}