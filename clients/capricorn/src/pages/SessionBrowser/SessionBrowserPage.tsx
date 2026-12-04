import background from "@assets/background.png";
import SessionList from "../../components/SessionList";
import CreateSessionForm from "../../components/CreateSessionForm";
import type { GameDefinition } from "../../games/catalog";
import type { SessionInfo } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import styles from "./SessionBrowserPage.module.scss";

type Props = {
    game: GameDefinition;
    displayName: string;
    connected: boolean;
    sessions: SessionInfo[];
    error: string;
    onRefresh: () => void;
    onQuickJoin: () => void;
    onCreate: (privateSession: boolean) => void;
    onJoin: (sessionIdOrToken: string) => void;
    onChangeGame: () => void;
    onDisconnect: () => void;
};

export default function SessionBrowserPage({
    game,
    displayName,
    connected,
    sessions,
    error,
    onRefresh,
    onQuickJoin,
    onCreate,
    onJoin,
    onChangeGame,
    onDisconnect,
}: Props) {
    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <header className={styles.header}>
                <div>
                    <h1>{game.name}</h1>
                    <p className={styles.welcome}>Welcome, {displayName}</p>
                </div>
                <span className={connected ? styles.online : styles.offline}>
                    {connected ? "Connected" : "Connecting"}
                </span>
            </header>
            <div className={styles.content}>
                <SessionList
                    sessions={sessions}
                    onRefresh={onRefresh}
                    onQuickJoin={onQuickJoin}
                    onJoin={onJoin}
                />
                <CreateSessionForm
                    onCreate={onCreate}
                    onJoin={onJoin}
                />
            </div>
            {error && <p className={styles.error} role="alert">{error}</p>}
            <footer className={styles.footer}>
                <button className={styles.textButton} onClick={onChangeGame}>Change game</button>
                <button className={styles.textButton} onClick={onDisconnect}>Disconnect</button>
            </footer>
        </main>
    );
}