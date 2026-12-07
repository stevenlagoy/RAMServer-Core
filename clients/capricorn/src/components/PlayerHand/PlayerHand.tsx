import { useEffect, useRef, useState } from "react";
import { useArrivedCards } from "../../hooks/useArrivedCards";
import woodRectangle from "@assets/wood_rectangle.png";
import PlayingCard from "../PlayingCard";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { cardForId, responseCardIds, sortCardIdsByRank } from "../../utils/gameHelpers";
import styles from "./PlayerHand.module.scss";

type Props = {
    hand?: number[];
    version: number;
    active: boolean;
    spectator: boolean;
    responseAction?: LegalActionSpec;
    selectedCardIds: number[];
    onSelectResponseCard: (cardId: number) => void;
    onRespond: () => void;
};

export function calculateCardOverlap(cardCount: number, cardWidth: number, availableWidth: number) {
    if (cardCount < 2 || cardWidth <= 1) return 0;

    const overlapNeeded = Math.max(0, (cardCount * cardWidth - availableWidth) / (cardCount - 1));
    return Math.min(cardWidth - 1, overlapNeeded);
}

export default function PlayerHand({
    hand,
    version,
    active,
    spectator,
    responseAction,
    selectedCardIds,
    onSelectResponseCard,
    onRespond,
}: Props) {
    const cardsRef = useRef<HTMLDivElement>(null);
    const [cardOverlap, setCardOverlap] = useState(0);
    const requestedCardIds = responseAction ? responseCardIds(responseAction.payload) : [];
    const requestedIds = new Set(requestedCardIds);
    const canRespond = responseAction !== undefined && (
        requestedCardIds.length === 0 || requestedCardIds.every((id) => selectedCardIds.includes(id))
    );
    const arrivedIds = useArrivedCards(hand, version);

    useEffect(() => {
        const cards = cardsRef.current;
        if (!cards) return;

        const updateOverlap = () => {
            const cardCount = cards.children.length;
            const firstCard = cards.firstElementChild as HTMLElement | null;
            const cardWidth = firstCard?.offsetWidth ?? 0;
            const nextOverlap = calculateCardOverlap(cardCount, cardWidth, cards.clientWidth);

            setCardOverlap((current) => Math.abs(current - nextOverlap) > 0.5 ? nextOverlap : current);
        };

        const observer = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(updateOverlap);
        observer?.observe(cards);
        window.addEventListener("resize", updateOverlap);
        updateOverlap();

        return () => {
            observer?.disconnect();
            window.removeEventListener("resize", updateOverlap);
        };
    }, [hand?.length, spectator]);

    return (
        <section className={`${styles.hand} ${active ? styles.active : ""}`} style={{ backgroundImage: `url(${woodRectangle})` }}>
            <div ref={cardsRef} className={styles.cards}>
                {spectator ? (
                    <span className={styles.message}>You are spectating this game.</span>
                ) : hand?.length ? sortCardIdsByRank(hand).map((id, index) => {
                    const card = cardForId(id);
                    if (!card) return null;

                    const selectable = requestedIds.has(id);
                    const selected = selectable && selectedCardIds.includes(id);
                    return (
                        <PlayingCard
                            key={id}
                            className={[
                                selectable ? styles.requestedCard : "",
                                arrivedIds.has(id) ? styles.arrived : "",
                            ].filter(Boolean).join(" ")}
                            imgSrc={card.imgSrc}
                            name={card.name}
                            symbol={card.symbol}
                            selected={selected}
                            style={{
                                zIndex: arrivedIds.has(id) ? hand.length + 1 : hand.length - index,
                                marginLeft: index > 0 ? -cardOverlap : undefined,
                            }}
                            onSelect={selectable ? () => onSelectResponseCard(id) : undefined}
                            onDragStart={selectable ? (event) => {
                                event.dataTransfer.setData("text/plain", String(id));
                                event.dataTransfer.effectAllowed = "move";
                            } : undefined}
                        />
                    );
                }) : (
                    <span className={styles.message}>
                        {hand === undefined ? "Waiting for your hand." : "Your cards will appear here after the deal."}
                    </span>
                )}
            </div>
            {responseAction && requestedCardIds.length > 0 && (
                <button
                    className={styles.sendButton}
                    disabled={!canRespond}
                    onClick={onRespond}
                >
                    {requestedCardIds.length === 0
                        ? "Tell them to Go Fish"
                        : `Send ${requestedCardIds.length} ${requestedCardIds.length === 1 ? "card" : "cards"}`}
                </button>
            )}
        </section>
    );
}
