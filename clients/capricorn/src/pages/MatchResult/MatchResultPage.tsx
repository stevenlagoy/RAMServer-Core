import PlayerRoster from "../../components/PlayerRoster";
import { CHESS_GAME_ID, TTT_GAME_ID, ULTIMATE_TTT_GAME_ID } from "../../games/catalog";
import type { Snapshot } from "../../network/connection";
import type { MatchResult } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import styles from "./MatchResultPage.module.scss";

type Props = {
    result: MatchResult;
    snapshot: Snapshot | null;
    onReturn: () => void;
    toWaitingRoom: () => void;
};

export default function MatchResultPage({ result, snapshot, onReturn, toWaitingRoom }: Props) {
    const winnerIds = new Set(result.winnerPlayerIds);
    const winners = result.winnerPlayerIds.map((winnerId) =>
        snapshot?.players.find((player) => player.playerId === winnerId)?.displayName ?? winnerId);

    return (
        <div className={styles.overlay} role="presentation">
            <section className={styles.result} role="dialog" aria-modal="true" aria-labelledby="result-title">
                <h1 id="result-title">Match complete</h1>
                <h2>{result.draw ? "It's a draw" : winners.length ? `${winners.join(" & ")} win${winners.length === 1 ? "s" : ""}!` : "The match is over"}</h2>
                <p className={styles.summary}>
                    {result.turns} turns played · {result.terminationReason || "Match complete"}
                </p>
                {snapshot && (
                    <PlayerRoster
                        className={styles.roster}
                        players={snapshot.players}
                        winnerIds={[...winnerIds]}
                    />
                )}
                <p className={styles.note}>
                    {snapshot?.gameId === CHESS_GAME_ID
                        ? "Chess results follow server-side match rules."
                        : snapshot?.gameId === TTT_GAME_ID
                            ? "Tic Tac Toe results follow server-side match rules."
                            : snapshot?.gameId === ULTIMATE_TTT_GAME_ID
                                ? "Ultimate Tic Tac Toe results follow server-side match rules."
                                : "Book totals are not included in the current client-facing match result."}
                </p>
                <div className={styles.returnActions}>
                    <button className={styles.returnButton} onClick={toWaitingRoom}>Return to the lobby</button>
                    <button className={styles.returnButton} onClick={onReturn}>Return to the harbor</button>
                </div>
            </section>
        </div>
    );
}
