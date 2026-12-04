import { useState } from "react";
import { Outlet } from "react-router-dom";
import background from "@assets/background.png";
import capricorn from "@assets/capricorn.png";
import gopher from "@assets/gopher.png";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { decodeTicTacToeView, parseTicTacToeActions, parseWinningLine, type TicTacToeMark } from "./tictactoe";
import styles from "./TicTacToeGame.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    legalActions: LegalActionSpec[];
    error: string;
    onLeave: () => void;
    onAction: (payload: Uint8Array) => void;
};

const markImages: Record<TicTacToeMark, string> = { X: gopher, O: capricorn };
const cellNames = [
    "top-left", "top-center", "top-right",
    "middle-left", "center", "middle-right",
    "bottom-left", "bottom-center", "bottom-right",
];

export default function TicTacToeGame({ snapshot, playerId, legalActions, error, onLeave, onAction }: Props) {
    const position = decodeTicTacToeView(snapshot.view);
    const { moves, resign } = parseTicTacToeActions(legalActions);
    const [confirmingResign, setConfirmingResign] = useState(false);
    const xPlayerId = snapshot.annotations.x_player ?? "";
    const oPlayerId = snapshot.annotations.o_player ?? "";
    const xPlayer = snapshot.players.find((player) => player.playerId === xPlayerId);
    const oPlayer = snapshot.players.find((player) => player.playerId === oPlayerId);
    const xPlayerName = xPlayer?.displayName || "X player";
    const oPlayerName = oPlayer?.displayName || "O player";
    const winningCells = new Set(parseWinningLine(snapshot.annotations.winning_line));
    const currentMark = position?.status === "X" || position?.status === "O" ? position.status : null;
    const currentPlayerName = currentMark === "X" ? xPlayerName : currentMark === "O" ? oPlayerName : "";
    const isMyTurn = currentMark !== null && position?.playerMark === currentMark && playerId === (currentMark === "X" ? xPlayerId : oPlayerId);

    let statusMessage = "The Tic Tac Toe board from the server could not be read.";
    if (position) {
        if (position.status === "x") statusMessage = `${xPlayerName} wins as X!`;
        else if (position.status === "o") statusMessage = `${oPlayerName} wins as O!`;
        else if (position.status === "D") statusMessage = "It's a draw!";
        else if (position.status === "-") statusMessage = "The match ended without a result.";
        else statusMessage = isMyTurn ? `Your turn as ${currentMark}.` : `${currentPlayerName} to move as ${currentMark}.`;
    }

    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <header className={styles.header}>
                <div className={styles.players}>
                    <div className={`${styles.player} ${currentMark === "X" ? styles.activePlayer : ""}`}>
                        <span><img src={gopher} alt="" /> X</span><strong>{xPlayerName}</strong>
                    </div>
                    <div className={`${styles.player} ${currentMark === "O" ? styles.activePlayer : ""}`}>
                        <span><img src={capricorn} alt="" /> O</span><strong>{oPlayerName}</strong>
                    </div>
                    <div className={styles.turnFlag} aria-live="polite">{statusMessage}</div>
                </div>
                <div className={styles.toolbar}>
                    {snapshot.sessionJoinToken && <span className={styles.joinToken}>Invite: {snapshot.sessionJoinToken}</span>}
                    <button className={styles.secondaryButton} onClick={onLeave}>Leave match</button>
                </div>
            </header>

            <section className={styles.boardArea} aria-label="Tic Tac Toe game board">
                {position ? (
                    <div className={styles.board} role="group" aria-label="Tic Tac Toe board">
                        {position.cells.map((mark, cell) => {
                            const legalMove = moves.get(cell);
                            const isWinningCell = winningCells.has(cell);
                            const className = [styles.cell, isWinningCell ? styles.winningCell : ""].filter(Boolean).join(" ");

                            return (
                                <button
                                    type="button"
                                    key={cell}
                                    className={className}
                                    aria-label={`${cellNames[cell]}${mark ? `, ${mark}` : ", empty"}`}
                                    data-winning-cell={isWinningCell || undefined}
                                    disabled={!isMyTurn || mark !== null || !legalMove}
                                    onClick={() => legalMove && onAction(legalMove)}
                                >
                                    {mark && <img className={styles.mark} src={markImages[mark]} alt="" draggable={false} />}
                                </button>
                            );
                        })}
                    </div>
                ) : (
                    <p className={styles.invalidView} role="alert">The Tic Tac Toe board from the server could not be read.</p>
                )}
            </section>

            <footer className={styles.actions}>
                {confirmingResign && resign ? (
                    <>
                        <span>Resign this game?</span>
                        <button className={styles.primaryButton} onClick={() => onAction(resign)}>Confirm resignation</button>
                        <button className={styles.secondaryButton} onClick={() => setConfirmingResign(false)}>Cancel</button>
                    </>
                ) : (
                    resign && <button className={styles.secondaryButton} onClick={() => setConfirmingResign(true)}>Resign</button>
                )}
            </footer>

            {error && <p className={styles.error} role="alert">{error}</p>}
            <Outlet />
        </main>
    );
}