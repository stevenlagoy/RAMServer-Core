import { useState } from "react";
import background from "@assets/background.png";
import PlayerRoster from "../../components/PlayerRoster";
import ReadyToggle from "../../components/ReadyToggle";
import { gameById } from "../../games/catalog";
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
    const [copyStatus, setCopyStatus] = useState("");
    const gameName = gameById(snapshot.gameId)?.name
    const ownPlayer = snapshot.players.find((player) => player.playerId === playerId);
    const spectatorCount = snapshot.players.filter((player) => player.role.toLowerCase() === "spectator").length;
    const playerCount = snapshot.players.length - spectatorCount;
    const readyPlayerCount = snapshot.players.filter((player) => player.role.toLowerCase() !== "spectator" && player.ready).length;
    const startRequirements = gameById(snapshot.gameId)?.startRequirements;
    const joinToken = snapshot.sessionJoinToken;

    async function copyJoinToken() {
        if (!joinToken) return;

        if (!navigator.clipboard?.writeText) {
            setCopyStatus("Copying is unavailable. Select the token to copy it.");
            return;
        }

        try {
            await navigator.clipboard.writeText(joinToken);
            setCopyStatus("Join token copied.");
        } catch {
            setCopyStatus("Copy failed. Select the token to copy it.");
        }
    }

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
                <div className={styles.invite}>
                    <div className={styles.inviteDetails}>
                        <span className={styles.inviteLabel}>Invite friends to play {gameName} with this token</span>
                        <code className={styles.joinToken}>{joinToken || "Unavailable"}</code>
                    </div>
                    <button
                        className={styles.copyButton}
                        type="button"
                        aria-label="Copy join token"
                        disabled={!joinToken}
                        onClick={() => void copyJoinToken()}
                    >
                        Copy token
                    </button>
                </div>
                {copyStatus && <p className={styles.copyStatus} role="status">{copyStatus}</p>}
                <div className={styles.playerList} role="region" aria-label="Player list" tabIndex={0}>
                    <PlayerRoster players={snapshot.players} playerId={playerId} />
                </div>
                <ReadyToggle
                    ready={ownPlayer?.ready ?? false}
                    playerCount={playerCount}
                    readyPlayerCount={readyPlayerCount}
                    minimumReadyPlayers={startRequirements?.minimumReadyPlayers}
                    maximumReadyPlayers={startRequirements?.maximumReadyPlayers}
                    onChange={onSetReady}
                />
            </section>
            {error && <p className={styles.error} role="alert">{error}</p>}
        </main>
    );
}
