import styles from "./Player.module.scss";
import gopher from "@assets/gopher.png";
import bucket from "@assets/bucket.png";

type Props = {
    displayName: string;
    role?: string;
    cardCount?: number;
    ready?: boolean;
    connected?: boolean;
    active?: boolean;
    selected?: boolean;
    isSelf?: boolean;
    variant?: "seat" | "roster";
    seatPosition?: number;
    onSelect?: () => void;
};

export default function Player({
    displayName,
    role = "Player",
    cardCount,
    ready,
    connected = true,
    active = false,
    selected = false,
    isSelf = false,
    variant = "seat",
    seatPosition = 0,
    onSelect,
}: Props) {
    const className = [
        styles.player,
        styles[variant],
        variant === "seat" ? styles[`seat${seatPosition % 4}`] : "",
        active ? styles.active : "",
        selected ? styles.selected : "",
        !connected ? styles.disconnected : "",
    ].filter(Boolean).join(" ");

    const details = (
        <>
            <span className={styles.name}>{displayName}{isSelf ? " (you)" : ""}</span>
            <img className={styles.avatar} src={gopher} alt="" />
            {variant === "seat" && (
                <span className={styles.bucket}>
                    <img src={bucket} alt="" />
                    <b>{cardCount ?? "?"}</b>
                </span>
            )}
            <span className={styles.role}>{role}</span>
            {ready !== undefined && (
                <span className={ready ? styles.ready : styles.notReady}>
                    {ready ? "Ready" : "Not ready"}
                </span>
            )}
        </>
    );

    if (variant === "seat") {
        return (
            <button
                type="button"
                className={className}
                onClick={onSelect}
                aria-pressed={selected}
                aria-label={`${displayName}, ${role}${active ? ", current turn" : ""}`}
            >
                {details}
            </button>
        );
    }

    return <article className={className}>{details}</article>;
}