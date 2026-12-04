import background from "@assets/background.png";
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

export default function GameSelectorPage({ displayName, connected, games, onSelect, onQuickPlay, onDisconnect }: Props) {
    const surpriseMe = () => {
        const game = randomAvailableGame(games);
        if (game) {
            onQuickPlay(game.id);
        }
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
            <section className={styles.games} aria-label="Available games">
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