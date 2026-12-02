import type { SessionInfo } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import styles from "./SessionList.module.scss";

type Props = {
    sessions: SessionInfo[];
    onRefresh: () => void;
    onQuickJoin: () => void;
    onJoin: (sessionIdOrToken: string) => void;
};

export default function SessionList({ sessions, onRefresh, onQuickJoin, onJoin }: Props) {
    const openSessions = sessions.filter((session) => session.joinable);

    return (
        <section className={styles.panel}>
            <div className={styles.heading}>
                <div>
                    <h2>Open sessions</h2>
                </div>
                <button className={styles.refreshButton} onClick={onRefresh} title="Refresh tables" aria-label="Refresh tables">
                    ↻
                </button>
            </div>
            <div className={styles.list}>
                {openSessions.map((session) => (
                    <article className={styles.session} key={session.sessionId}>
                        <div>
                            <strong>{session.sessionId.slice(0, 10)}</strong>
                            <span>
                                {session.players.filter((player) => player.role.toLowerCase() !== "spectator").length} players ·{" "}
                                {session.players.filter((player) => player.role.toLowerCase() === "spectator").length} spectators
                            </span>
                        </div>
                        <button className={styles.joinButton} onClick={() => onJoin(session.sessionId)}>
                            Join
                        </button>
                    </article>
                ))}
                {openSessions.length === 0 && (
                    <p className={styles.emptyState}>There are no joinable sessions. Create a new lobby to play.</p>
                )}
            </div>
            <button className={styles.quickJoin} onClick={onQuickJoin}>Quick join</button>
        </section>
    );
}