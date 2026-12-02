import dock from "@assets/dock.png";
import net from "@assets/net.png";
import Player from "../Player";
import TextBox from "../TextBox";
import type { Snapshot } from "../../network/connection";
import type { GoFishView } from "../../utils/gameHelpers";
import type { CSSProperties } from "react";
import styles from "./GameBoard.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    view: GoFishView | null;
    targetPlayerId: string;
    canSelectPlayers: boolean;
    instruction: string;
    onSelectPlayer: (playerId: string) => void;
};

export default function GameBoard({ snapshot, playerId, view, targetPlayerId, canSelectPlayers, instruction, onSelectPlayer }: Props) {
    const playerOrder = snapshot.playerOrder.length
        ? snapshot.playerOrder
        : snapshot.players.map((player) => player.playerId);
    const participantCount = playerOrder.length;
    const ownOrder = Math.max(0, playerOrder.indexOf(playerId));
    const players = playerOrder
        .filter((id) => id !== playerId)
        .map((id) => ({
            player: snapshot.players.find((player) => player.playerId === id),
            order: playerOrder.indexOf(id),
        }))
        .filter((entry) => entry.player !== undefined)
        .map(({ player, order }) => ({
            player,
            angle: 180 + ((order - ownOrder + participantCount) % participantCount) * (360 / participantCount),
            cardCount: view?.players.find((viewPlayer) => viewPlayer.order === order)?.handSize,
        }));
    return (
        <section className={styles.board} aria-label="Go Fish game table">
            <img className={styles.dock} src={dock} alt="" />
            {players.map(({ player, angle, cardCount }) => (
                <Player
                    key={player!.playerId}
                    variant="seat"
                    displayName={player!.displayName}
                    role={player!.role}
                    active={player!.playerId === snapshot.activePlayerId}
                    selected={player!.playerId === targetPlayerId}
                    cardCount={cardCount}
                    disabled={!canSelectPlayers}
                    style={{ "--seat-angle": `${angle}deg` } as CSSProperties}
                    onSelect={canSelectPlayers ? () => onSelectPlayer(player!.playerId) : undefined}
                />
            ))}
            {instruction && <div className={styles.dialogue}><TextBox id="game-message" text={instruction} /></div>}
        </section>
    );
}