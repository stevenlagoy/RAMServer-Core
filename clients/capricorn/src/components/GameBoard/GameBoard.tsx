import dock from "@assets/dock.png";
import Player from "../Player";
import TextBox from "../TextBox";
import type { Snapshot } from "../../network/connection";
import styles from "./GameBoard.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    targetPlayerId: string;
    onSelectPlayer: (playerId: string) => void;
};

export default function GameBoard({ snapshot, playerId, targetPlayerId, onSelectPlayer }: Props) {
    const players = snapshot.players.filter((player) => player.playerId !== playerId);
    const activePlayer = snapshot.players.find((player) => player.playerId === snapshot.activePlayerId);

    return (
        <section className={styles.board} aria-label="Go Fish game table">
            <img className={styles.dock} src={dock} alt="" />
            <div className={styles.pool} aria-label="Card pool">
                <span className={styles.poolLabel}>The pool</span>
                <div className={styles.poolStack}><span /><span /><span /></div>
                <span className={styles.poolNote}>Draw when asked to go fish</span>
            </div>
            {players.map((player, index) => (
                <Player
                    key={player.playerId}
                    variant="seat"
                    displayName={player.displayName}
                    role={player.role}
                    active={player.playerId === snapshot.activePlayerId}
                    selected={player.playerId === targetPlayerId}
                    seatPosition={index}
                    onSelect={() => onSelectPlayer(player.playerId)}
                />
            ))}
            <div className={styles.dialogue}>
                <TextBox
                    id="game-message"
                    text={activePlayer ? `${activePlayer.displayName}'s turn` : "The dealer is getting the cards ready."}
                />
            </div>
        </section>
    );
}