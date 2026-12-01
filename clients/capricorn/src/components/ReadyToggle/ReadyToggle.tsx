import styles from "./ReadyToggle.module.scss";

type Props = {
    ready: boolean;
    onChange: (ready: boolean) => void;
};

export default function ReadyToggle({ ready, onChange }: Props) {
    return (
        <div className={styles.actions}>
            <p>3 to 6 players must be ready in order to begin the match.</p>
            <button
                className={ready ? styles.unreadyButton : styles.readyButton}
                onClick={() => onChange(!ready)}
            >
                {ready ? "Unready" : "Ready up"}
            </button>
        </div>
    );
}