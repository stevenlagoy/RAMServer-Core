import background from "@assets/background.png";
import PlayerRoster from "../../components/PlayerRoster";
import ReadyToggle from "../../components/ReadyToggle";
import type { Snapshot } from "../../network/connection";
import styles from "./WaitingRoomPage.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    error: string;
    onLeave: () => void;
    onSetReady: (ready: boolean) => void;
};

export default function WaitingRoomPage({ snapshot, playerId, error, onLeave, onSetReady }: Props) {
    const ownPlayer = snapshot.players.find((player) => player.playerId === playerId);
    const spectatorCount = snapshot.players.filter((player) => player.role.toLowerCase() === "spectator").length;
    const playerCount = snapshot.players.length - spectatorCount;

    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <header className={styles.header}>
                <button className={styles.textButton} onClick={onLeave}>Leave session</button>
            </header>
            <section className={styles.room}>
                <div className={styles.rosterHeader}>
                    <div>
                        <h2>Waiting room</h2>
                    </div>
                    <span>{playerCount} {playerCount === 1 ? "player" : "players"} · {spectatorCount} {spectatorCount === 1 ? "spectator" : "spectators"}</span>
                </div>
                <PlayerRoster players={snapshot.players} playerId={playerId} />
                <ReadyToggle ready={ownPlayer?.ready ?? false} onChange={onSetReady} />
            </section>
            {error && <p className={styles.error} role="alert">{error}</p>}
        </main>
    );
}