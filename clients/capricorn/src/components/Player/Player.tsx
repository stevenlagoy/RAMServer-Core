import styles from "./Player.module.scss";
import gopher from "@assets/gopher.png";
import bucket from "@assets/bucket.png";
import { useState, type CSSProperties } from "react";

type Props = {
    displayName: string;
    cardCount?: number;
    bookCount?: number;
    ready?: boolean;
    connected?: boolean;
    active?: boolean;
    selected?: boolean;
    isSelf?: boolean;
    variant?: "seat" | "roster";
    disabled?: boolean;
    dropTarget?: boolean;
    onDropCard?: (cardId: number) => void;
    style?: CSSProperties;
    onSelect?: () => void;
};

export default function Player({
    displayName,
    cardCount,
    bookCount,
    ready,
    connected = true,
    active = false,
    selected = false,
    isSelf = false,
    variant = "seat",
    disabled = false,
    dropTarget = false,
    onDropCard,
    style,
    onSelect,
}: Props) {
    const [dragOver, setDragOver] = useState(false);
    const className = [
        styles.player,
        styles[variant],
        active ? styles.active : "",
        selected ? styles.selected : "",
        !connected ? styles.disconnected : "",
    ].filter(Boolean).join(" ");

    const details = (
        <>
            <span className={styles.name}>{displayName}{isSelf ? " (you)" : ""}</span>
            {variant === "seat" && bookCount !== undefined && (
                <span className={styles.bookCount}>{bookCount} {bookCount === 1 ? "book" : "books"}</span>
            )}
            <img className={styles.avatar} src={gopher} alt="" draggable={false} />
            {variant === "seat" && (
                <span className={styles.bucket}>
                    <img src={bucket} alt="" draggable={false} />
                    <b>{cardCount ?? "?"}</b>
                </span>
            )}
            {ready !== undefined && (
                <span className={ready ? styles.ready : styles.notReady}>
                    {ready ? "Ready" : "Not ready"}
                </span>
            )}
            {dropTarget && <span className={styles.dropHint}>Drop cards here</span>}
        </>
    );

    if (variant === "seat") {
        return (
            <button
                type="button"
                className={`${className} ${dropTarget ? styles.dropTarget : ""} ${dragOver ? styles.dragOver : ""}`}
                style={style}
                onClick={() => onSelect && console.log(`clicked ${displayName}`)}
                disabled={disabled || (!onSelect && !dropTarget)}
                onDragOver={dropTarget ? (event) => event.preventDefault() : undefined}
                onDragEnter={dropTarget ? () => setDragOver(true) : undefined}
                onDragLeave={dropTarget ? (event) => {
                    if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDragOver(false);
                } : undefined}
                onDrop={dropTarget ? (event) => {
                    event.preventDefault();
                    setDragOver(false);
                    const cardId = Number(event.dataTransfer.getData("text/plain"));
                    if (Number.isInteger(cardId) && cardId >= 1 && cardId <= 52) onDropCard?.(cardId);
                } : undefined}
                aria-pressed={selected}
                aria-label={`${displayName}${active ? ", current turn" : ""}${dropTarget ? ", drop requested cards here" : ""}`}
            >
                {details}
            </button>
        );
    }

    return <article className={className}>{details}</article>;
}