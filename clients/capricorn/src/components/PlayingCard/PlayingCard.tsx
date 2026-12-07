import styles from "./PlayingCard.module.scss";
import type { CSSProperties, DragEvent } from "react";

const cardImages = import.meta.glob("../../assets/cards/*.png", {
    eager: true,
    query: "?url",
    import: "default",
}) as Record<string, string>;

const cardWidth = 431, cardHeight = 765

type Props = {
    imgSrc: string;
    name?: string;
    symbol?: string;
    selected?: boolean;
    onSelect?: () => void;
    onDragStart?: (event: DragEvent<HTMLButtonElement>) => void;
    className?: string;
    style?: CSSProperties;
};

export default function PlayingCard({ imgSrc, name, symbol, selected = false, onSelect, onDragStart, className: extraClass, style }: Props) {
    const aliasPath = imgSrc.replace(/^@assets\//, "assets/");
    const resolvedSrc = cardImages[`../../${aliasPath}`] ?? imgSrc;
    const className = [
        styles.playingCard,
        onSelect ? styles.selectable : "",
        selected ? styles.selected : "",
        extraClass ?? "",
    ].filter(Boolean).join(" ");

    const image = <img src={resolvedSrc} alt={symbol ?? name ?? "Playing card"} title={name} width={cardWidth} height={cardHeight} draggable={false} />;

    return onSelect ? (
        <button
            type="button"
            className={className}
            style={style}
            aria-pressed={selected}
            draggable={onDragStart !== undefined}
            onDragStart={onDragStart}
            onClick={onSelect}
        >
            {image}
        </button>
    ) : (
        <div className={className} style={style}>{image}</div>
    );
}
