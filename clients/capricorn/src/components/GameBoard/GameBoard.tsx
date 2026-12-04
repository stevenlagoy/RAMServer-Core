import dock from "@assets/dock.png";
import Player from "../Player";
import PlayingCard from "../PlayingCard";
import TextBox from "../TextBox";
import type { Snapshot } from "../../network/connection";
import { cardForId, describeRecentAction, type GoFishView } from "../../utils/gameHelpers";
import { useEffect, useState, type CSSProperties } from "react";
import styles from "./GameBoard.module.scss";

const ANNOUNCEMENT_MS = 4000;

type Props = {
    snapshot: Snapshot;
    playerId: string;
    view: GoFishView | null;
    targetPlayerId: string;
    canSelectPlayers: boolean;
    instruction: string;
    dropTargetPlayerId: string;
    onSelectPlayer: (playerId: string) => void;
    onDropCard: (cardId: number) => void;
};

export default function GameBoard({
    snapshot,
    playerId,
    view,
    targetPlayerId,
    canSelectPlayers,
    instruction,
    dropTargetPlayerId,
    onSelectPlayer,
    onDropCard,
}: Props) {
    const playerOrder = snapshot.seatOrder;
    const dealerId = snapshot.players.find((player) => player.role.toLowerCase() === "dealer")?.playerId;
    const gamePlayerOrder = dealerId && playerOrder.includes(dealerId)
        ? [...playerOrder.filter((id) => id !== dealerId), dealerId]
        : playerOrder;
    const participantCount = playerOrder.length;
    const ownOrder = Math.max(0, playerOrder.indexOf(playerId));
    const players = playerOrder
        .filter((id) => id !== playerId)
        .map((id) => ({
            player: snapshot.players.find((player) => player.playerId === id),
            order: playerOrder.indexOf(id),
            gameOrder: gamePlayerOrder.indexOf(id),
        }))
        .filter((entry) => entry.player !== undefined)
        .map(({ player, order, gameOrder }) => ({
            player: player!,
            order,
            angle: 180 + ((order - ownOrder + participantCount) % participantCount) * (360 / participantCount),
            cardCount: view?.players.find((viewPlayer) => viewPlayer.order === gameOrder)?.handSize,
            bookCount: view?.players.find((viewPlayer) => viewPlayer.order === gameOrder)?.books.length,
        }));
    const announcement = view ? describeRecentAction(view.recentAction, gamePlayerOrder, snapshot.players) : null;
    const announcementKey = `${snapshot.version}-${Array.from(view?.recentAction ?? []).join("-")}`;
    const [dismissedKey, setDismissedKey] = useState("");
    useEffect(() => {
        const timer = setTimeout(() => setDismissedKey(announcementKey), ANNOUNCEMENT_MS);
        return () => clearTimeout(timer);
    }, [announcementKey]);
    const visibleAnnouncement = announcement && dismissedKey !== announcementKey ? announcement : null;

    return (
        <section className={styles.board} aria-label="Go Fish game table">
            <img className={styles.dock} src={dock} alt="" draggable={false} />
            {players.map(({ player, angle, cardCount, bookCount }) => (
                <Player
                    key={player.playerId}
                    variant="seat"
                    displayName={player.displayName}
                    active={player.playerId === snapshot.activePlayerId}
                    selected={player.playerId === targetPlayerId}
                    cardCount={cardCount}
                    bookCount={bookCount}
                    disabled={!canSelectPlayers && player.playerId !== dropTargetPlayerId}
                    dropTarget={player.playerId === dropTargetPlayerId}
                    onDropCard={onDropCard}
                    style={{ "--seat-angle": `${angle}deg` } as CSSProperties}
                    onSelect={canSelectPlayers ? () => onSelectPlayer(player.playerId) : undefined}
                />
            ))}
            {view && (
                <div className={styles.pool} role="status" aria-label={`${view.poolSize} cards left in the pool`}>
                    <span className={styles.poolCount}>{view.poolSize} cards left</span>
                </div>
            )}
            {visibleAnnouncement && (
                <div
                    key={announcementKey}
                    className={`${styles.announcement} ${visibleAnnouncement.kind === "catch" ? styles.catchAnnouncement : ""}`}
                    aria-live="polite"
                >
                    <p>{visibleAnnouncement.text}</p>
                    {visibleAnnouncement.cardIds.length > 0 && (
                        <div className={styles.transferCards}>
                            {visibleAnnouncement.cardIds.map((id) => {
                                const card = cardForId(id);
                                return card ? (
                                    <PlayingCard key={id} imgSrc={card.imgSrc} name={card.name} symbol={card.symbol} />
                                ) : null;
                            })}
                        </div>
                    )}
                </div>
            )}
            {instruction && <div className={styles.dialogue}><TextBox id="game-message" text={instruction} /></div>}
        </section>
    );
}