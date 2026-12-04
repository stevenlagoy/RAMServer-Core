import { useState } from "react";
import { Outlet } from "react-router-dom";
import background from "@assets/background.png";
import capricorn from "@assets/capricorn.png";
import gopher from "@assets/gopher.png";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import {
    decodeUltimateTicTacToeView,
    parseUltimateTicTacToeActions,
    parseUltimateWinningLine,
    type UltimateTicTacToeMark,
} from "./ultimateTicTacToe";
import styles from "./UltimateTicTacToeGame.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    legalActions: LegalActionSpec[];
    error: string;
    onLeave: () => void;
    onAction: (payload: Uint8Array) => void;
};

const markImages: Record<UltimateTicTacToeMark, string> = { X: gopher, O: capricorn };
const boardNames = [
    "top-left", "top-center", "top-right",
    "middle-left", "center", "middle-right",
    "bottom-left", "bottom-center", "bottom-right",
];
const cellNames = [
    "top-left", "top-center", "top-right",
    "middle-left", "center", "middle-right",
    "bottom-left", "bottom-center", "bottom-right",
];

function localBoardOutcome(status: string): string {
    if (status === "X" || status === "O") return `won by ${status}`;
    if (status === "D") return "drawn";
    return "unfinished";
}

export default function UltimateTicTacToeGame({ snapshot, playerId, legalActions, error, onLeave, onAction }: Props) {
    const position = decodeUltimateTicTacToeView(snapshot.view);
    const { moves, resign } = parseUltimateTicTacToeActions(legalActions);
    const [confirmingResign, setConfirmingResign] = useState(false);
    const [boardSelection, setBoardSelection] = useState<{ version: number; board: number | null }>({
        version: snapshot.version,
        board: position?.nextBoard ?? null,
    });
    const focusedBoard = boardSelection.version === snapshot.version
        ? boardSelection.board
        : position?.nextBoard ?? null;
    const xPlayerId = snapshot.annotations.x_player ?? "";
    const oPlayerId = snapshot.annotations.o_player ?? "";
    const xPlayer = snapshot.players.find((player) => player.playerId === xPlayerId);
    const oPlayer = snapshot.players.find((player) => player.playerId === oPlayerId);
    const xPlayerName = xPlayer?.displayName || "X player";
    const oPlayerName = oPlayer?.displayName || "O player";
    const winningBoards = new Set(parseUltimateWinningLine(snapshot.annotations.winning_line));
    const currentMark = position?.status === "X" || position?.status === "O" ? position.status : null;
    const currentPlayerName = currentMark === "X" ? xPlayerName : currentMark === "O" ? oPlayerName : "";
    const isMyTurn = currentMark !== null && position?.playerMark === currentMark && playerId === (currentMark === "X" ? xPlayerId : oPlayerId);

    let statusMessage = "The Ultimate Tic Tac Toe board from the server could not be read.";
    if (position) {
        if (position.status === "x") statusMessage = `${xPlayerName} wins as X!`;
        else if (position.status === "o") statusMessage = `${oPlayerName} wins as O!`;
        else if (position.status === "D") statusMessage = "It's a draw!";
        else if (position.status === "-") statusMessage = "The match ended without a result.";
        else if (isMyTurn) {
            statusMessage = position.nextBoard === null
                ? `Your turn as ${currentMark}. Choose any unfinished board.`
                : `Your turn as ${currentMark}. Play in the ${boardNames[position.nextBoard]} board.`;
        } else {
            statusMessage = `${currentPlayerName} to move as ${currentMark}.`;
        }
    }

    function selectBoard(board: number | null) {
        setBoardSelection({ version: snapshot.version, board });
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

            <section className={styles.boardArea} aria-label="Ultimate Tic Tac Toe game board">
                {position ? (focusedBoard === null ? (
                    <div className={styles.overviewArea}>
                        <p className={styles.boardCaption}>{position.nextBoard === null ? "Choose a local board" : "Full board view"}</p>
                        <div className={styles.overview} role="group" aria-label="Ultimate Tic Tac Toe full board">
                            {position.boards.map((boardCells, board) => {
                                const outcome = localBoardOutcome(position.localStatus[board]);
                                const winner = position.localStatus[board] === "X" || position.localStatus[board] === "O"
                                    ? position.localStatus[board]
                                    : null;
                                const restricted = position.nextBoard !== null && position.nextBoard !== board;
                                const completed = position.localStatus[board] !== ".";
                                const className = [
                                    styles.overviewBoard,
                                    winningBoards.has(board) ? styles.winningBoard : "",
                                    completed ? styles.completedBoard : "",
                                ].filter(Boolean).join(" ");

                                return (
                                    <button
                                        type="button"
                                        key={board}
                                        className={className}
                                        aria-label={`View ${boardNames[board]} board, ${outcome}`}
                                        aria-pressed={false}
                                        data-winning-board={winningBoards.has(board) || undefined}
                                        disabled={restricted || (position.status === "X" || position.status === "O") && completed}
                                        onClick={() => selectBoard(board)}
                                    >
                                        <span className={styles.overviewGrid} aria-hidden="true">
                                            {boardCells.map((mark, cell) => (
                                                <span className={styles.overviewCell} key={cell}>
                                                    {mark && <img className={styles.overviewMark} src={markImages[mark]} alt="" draggable={false} />}
                                                </span>
                                            ))}
                                        </span>
                                        {winner && <img className={styles.localWinner} src={markImages[winner]} alt="" draggable={false} />}
                                        {position.localStatus[board] === "D" && <span className={styles.localDraw}>Draw</span>}
                                    </button>
                                );
                            })}
                        </div>
                    </div>
                ) : (
                    <div className={styles.focusArea}>
                        <div className={styles.boardHeading}>
                            <h2>{boardNames[focusedBoard]} board</h2>
                            <button className={styles.secondaryButton} onClick={() => selectBoard(null)}>View full board</button>
                        </div>
                        <div className={styles.focusOverview} role="group" aria-label="Ultimate Tic Tac Toe focused board view">
                            {position.boards.map((boardCells, board) => {
                                const outcome = localBoardOutcome(position.localStatus[board]);
                                const winner = position.localStatus[board] === "X" || position.localStatus[board] === "O"
                                    ? position.localStatus[board]
                                    : null;
                                const restricted = position.nextBoard !== null && position.nextBoard !== board;
                                const completed = position.localStatus[board] !== ".";

                                if (board === focusedBoard) {
                                    return (
                                        <div className={styles.zoomedBoard} key={board} role="group" aria-label={`${boardNames[board]} local board`}>
                                            {boardCells.map((mark, cell) => {
                                                const legalMove = moves.get(board)?.get(cell);
                                                return (
                                                    <button
                                                        type="button"
                                                        key={cell}
                                                        className={styles.cell}
                                                        aria-label={`${boardNames[board]} board, ${cellNames[cell]}, ${mark ?? "empty"}`}
                                                        disabled={!isMyTurn || mark !== null || !legalMove}
                                                        onClick={() => legalMove && onAction(legalMove)}
                                                    >
                                                        {mark && <img className={styles.mark} src={markImages[mark]} alt="" draggable={false} />}
                                                    </button>
                                                );
                                            })}
                                        </div>
                                    );
                                }

                                const className = [
                                    styles.overviewBoard,
                                    styles.contextBoard,
                                    winningBoards.has(board) ? styles.winningBoard : "",
                                    completed ? styles.completedBoard : "",
                                ].filter(Boolean).join(" ");

                                return (
                                    <button
                                        type="button"
                                        key={board}
                                        className={className}
                                        aria-label={`View ${boardNames[board]} board, ${outcome}`}
                                        aria-pressed={false}
                                        data-winning-board={winningBoards.has(board) || undefined}
                                        disabled={restricted || (position.status === "X" || position.status === "O") && completed}
                                        onClick={() => selectBoard(board)}
                                    >
                                        <span className={styles.overviewGrid} aria-hidden="true">
                                            {boardCells.map((mark, cell) => (
                                                <span className={styles.overviewCell} key={cell}>
                                                    {mark && <img className={styles.overviewMark} src={markImages[mark]} alt="" draggable={false} />}
                                                </span>
                                            ))}
                                        </span>
                                        {winner && <img className={styles.localWinner} src={markImages[winner]} alt="" draggable={false} />}
                                        {position.localStatus[board] === "D" && <span className={styles.localDraw}>Draw</span>}
                                    </button>
                                );
                            })}
                        </div>
                    </div>
                )) : (
                    <p className={styles.invalidView} role="alert">The Ultimate Tic Tac Toe board from the server could not be read.</p>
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