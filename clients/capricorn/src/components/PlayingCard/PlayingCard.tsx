import styles from "./PlayingCard.module.scss";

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
};

export default function PlayingCard({ imgSrc, name, symbol, selected = false, onSelect }: Props) {
    const aliasPath = imgSrc.replace(/^@assets\//, "assets/");
    const resolvedSrc = cardImages[`../../${aliasPath}`] ?? imgSrc;
    const className = [
        styles.playingCard,
        onSelect ? styles.selectable : "",
        selected ? styles.selected : "",
    ].filter(Boolean).join(" ");

    const image = <img src={resolvedSrc} alt={symbol ?? name ?? "Playing card"} title={name} width={cardWidth} height={cardHeight} />;

    return onSelect ? (
        <button type="button" className={className} aria-pressed={selected} onClick={onSelect}>
            {image}
        </button>
    ) : (
        <div className={className}>{image}</div>
    );
}