import background from "@assets/background.png";
import { useRef, useState } from "react";
import { randomAvailableGame, type GameDefinition } from "../../games/catalog";
import styles from "./GameSelectorPage.module.scss";

type Props = {
    displayName: string;
    connected: boolean;
    games: readonly GameDefinition[];
    onSelect: (gameId: string) => void;
    onQuickPlay: (gameId: string) => void;
    onDisconnect: () => void;
};

function closestGameIndex(container: HTMLElement): number {
    const center = container.getBoundingClientRect().left + container.clientWidth / 2;
    let closestIndex = 0;
    let closestDistance = Number.POSITIVE_INFINITY;

    Array.from(container.children).forEach((child, index) => {
        const slide = child as HTMLElement;
        const rect = slide.getBoundingClientRect();
        const distance = Math.abs(rect.left + rect.width / 2 - center);
        if (distance < closestDistance) {
            closestIndex = index;
            closestDistance = distance;
        }
    });

    return closestIndex;
}

export default function GameSelectorPage({
    displayName,
    connected,
    games,
    onSelect,
    onQuickPlay,
    onDisconnect,
}: Props) {
    const gamesRef = useRef<HTMLElement>(null);
    const [currentGameIndex, setCurrentGameIndex] = useState(0);

    const surpriseMe = () => {
        const game = randomAvailableGame(games);
        if (game) onQuickPlay(game.id);
    };

    const scrollToGame = (index: number) => {
        const container = gamesRef.current;
        const slide = container?.children.item(index) as HTMLElement | null;
        if (!container || !slide) {
            return;
        }

        const containerRect = container.getBoundingClientRect();
        const slideRect = slide.getBoundingClientRect();
        const targetLeft = container.scrollLeft + slideRect.left + slideRect.width / 2
            - containerRect.left - container.clientWidth / 2;
        container.scrollTo({ left: targetLeft, behavior: "smooth" });
        setCurrentGameIndex(index);
    };

    const handleScroll = () => {
        const container = gamesRef.current;
        if (container?.children.length) setCurrentGameIndex(closestGameIndex(container));
    };

    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <header className={styles.header}>
                <div className={styles.heading}>
                    <h1>Choose a game</h1>
                    <p>Welcome, {displayName}. Select a game to find or create a session.</p>
                </div>
                <span className={connected ? styles.online : styles.offline}>
                    {connected ? "Connected" : "Connecting"}
                </span>
            </header>
            <div className={styles.carousel}>
                {games.length > 1 && (
                    <button
                        className={`${styles.carouselArrow} ${styles.previousArrow}`}
                        type="button"
                        aria-label="Previous game"
                        disabled={currentGameIndex === 0}
                        onClick={() => scrollToGame(currentGameIndex - 1)}
                    >
                        ‹
                    </button>
                )}
                <section
                    ref={gamesRef}
                    className={styles.games}
                    aria-label="Available games"
                    tabIndex={0}
                    onScroll={handleScroll}
                >
                    {games.map((game) => (
                        <article className={styles.gameCard} key={game.id}>
                            <div className={styles.gameHeader}>
                                <h2>{game.name}</h2>
                                <span className={game.available ? styles.available : styles.comingSoon}>
                                    {game.available ? "Available" : "Coming soon"}
                                </span>
                            </div>
                            <p className={styles.description}>{game.description}</p>
                            <span className={styles.playerCount}>{game.playerCount}</span>
                            <button
                                className={styles.selectButton}
                                type="button"
                                disabled={!game.available}
                                onClick={() => onSelect(game.id)}
                            >
                                {game.available ? `Play ${game.name}` : "Coming soon"}
                            </button>
                        </article>
                    ))}
                </section>
                {games.length > 1 && (
                    <button
                        className={`${styles.carouselArrow} ${styles.nextArrow}`}
                        type="button"
                        aria-label="Next game"
                        disabled={currentGameIndex === games.length - 1}
                        onClick={() => scrollToGame(currentGameIndex + 1)}
                    >
                        ›
                    </button>
                )}
            </div>
            <footer className={styles.footer}>
                <button
                    className={styles.selectButton}
                    type="button"
                    disabled={!games.some((game) => game.available)}
                    onClick={surpriseMe}
                >
                    Surprise me
                </button>
                <button className={styles.textButton} type="button" onClick={onDisconnect}>Disconnect</button>
            </footer>
        </main>
    );
}