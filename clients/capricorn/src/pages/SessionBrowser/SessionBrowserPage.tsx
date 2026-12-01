import background from "@assets/background.png";
import SessionList from "../../components/SessionList";
import CreateSessionForm from "../../components/CreateSessionForm";
import type { SessionInfo } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import styles from "./SessionBrowserPage.module.scss";

type Props = {
    displayName: string;
    connected: boolean;
    sessions: SessionInfo[];
    error: string;
    onRefresh: () => void;
    onQuickJoin: () => void;
    onCreate: (privateSession: boolean) => void;
    onJoin: (sessionIdOrToken: string) => void;
    onDisconnect: () => void;
};

export default function SessionBrowserPage(props: Props) {
    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <header className={styles.header}>
                <div>
                    <h1>{props.displayName}</h1>
                </div>
                <span className={props.connected ? styles.online : styles.offline}>
                    {props.connected ? "Connected" : "Connecting"}
                </span>
            </header>
            <div className={styles.content}>
                <SessionList
                    sessions={props.sessions}
                    onRefresh={props.onRefresh}
                    onQuickJoin={props.onQuickJoin}
                    onJoin={props.onJoin}
                />
                <CreateSessionForm onCreate={props.onCreate} onJoin={props.onJoin} />
            </div>
            {props.error && <p className={styles.error} role="alert">{props.error}</p>}
            <footer className={styles.footer}>
                <button className={styles.textButton} onClick={props.onDisconnect}>Disconnect</button>
            </footer>
        </main>
    );
}