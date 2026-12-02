import { useState } from "react";
import woodRectangle from "@assets/wood_rectangle.png";
import PlayingCard from "../PlayingCard";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { cardForId, responseCardIds } from "../../utils/gameHelpers";
import styles from "./PlayerHand.module.scss";

type Props = {
    displayName: string;
    role: string;
    hand?: number[];
    books: number[];
    responseAction?: LegalActionSpec;
    onAction: (payload: Uint8Array) => void;
};

export default function PlayerHand({ displayName, role, hand, books, responseAction, onAction }: Props) {
    const [selection, setSelection] = useState<{ action?: LegalActionSpec; ids: number[] }>({ ids: [] });
    const requestedCardIds = responseAction ? responseCardIds(responseAction.payload) : [];
    const requestedIds = new Set(requestedCardIds);
    const selectedIds = selection.action === responseAction ? selection.ids : [];
    const canRespond = responseAction !== undefined && (
        requestedCardIds.length === 0 || requestedCardIds.every((id) => selectedIds.includes(id))
    );

    return (
        <section className={styles.hand} style={{ backgroundImage: `url(${woodRectangle})` }}>
            <div className={styles.identity}>
                <strong>{displayName}</strong>
                <span>{role}{books.length > 0 ? ` · ${books.length} books` : ""}</span>
            </div>
            <div className={styles.cards}>
                {hand?.length ? hand.map((id) => {
                    const card = cardForId(id);
                    if (!card) return null;

                    const selectable = requestedIds.has(id);
                    const selected = selectable && selectedIds.includes(id);
                    return (
                        <PlayingCard
                            key={id}
                            imgSrc={card.imgSrc}
                            name={card.name}
                            symbol={card.symbol}
                            selected={selected}
                            onSelect={selectable ? () => setSelection((current) => {
                                const ids = current.action === responseAction ? current.ids : [];
                                return {
                                    action: responseAction,
                                    ids: selected ? ids.filter((cardId) => cardId !== id) : [...ids, id],
                                };
                            }) : undefined}
                        />
                    );
                }) : (
                    <span className={styles.message}>
                        {hand === undefined ? "Waiting for your hand." : "Your cards will appear here after the deal."}
                    </span>
                )}
            </div>
            {responseAction && (
                <button
                    className={styles.sendButton}
                    disabled={!canRespond}
                    onClick={() => onAction(responseAction.payload)}
                >
                    {requestedCardIds.length === 0 ? "Go Fish" : responseAction.description || "Send selected cards"}
                </button>
            )}
        </section>
    );
}