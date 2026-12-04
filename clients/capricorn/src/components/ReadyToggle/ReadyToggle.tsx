import styles from "./ReadyToggle.module.scss";

type Props = {
    ready: boolean;
    playerCount: number;
    readyPlayerCount: number;
    minimumReadyPlayers?: number;
    maximumReadyPlayers?: number;
    onChange: (ready: boolean) => void;
};

export default function ReadyToggle({ ready, playerCount, readyPlayerCount, minimumReadyPlayers, maximumReadyPlayers, onChange }: Props) {
    const requiredPlayers = minimumReadyPlayers !== undefined && maximumReadyPlayers !== undefined
        ? minimumReadyPlayers === maximumReadyPlayers
            ? `${minimumReadyPlayers} ${minimumReadyPlayers === 1 ? "player" : "players"} must be ready in order to begin the match.`
            : `${minimumReadyPlayers} to ${maximumReadyPlayers} players must be ready in order to begin the match.`
        : "Start requirements are managed by this game.";
    const currentPlayers = `${readyPlayerCount} / ${playerCount} players ready.`;

    return (
        <div className={styles.actions}>
            <p aria-live="polite">
                {currentPlayers} {requiredPlayers}
            </p>
            <button
                className={ready ? styles.unreadyButton : styles.readyButton}
                onClick={() => onChange(!ready)}
            >
                {ready ? "Unready" : "Ready up"}
            </button>
        </div>
    );
}