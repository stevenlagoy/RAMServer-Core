import { useState } from "react";
import { Outlet } from "react-router-dom";
import background from "@assets/background.png";
import gopher from "@assets/gopher.png";
import bishopBlack from "@assets/pieces/bishop-b.svg";
import bishopWhite from "@assets/pieces/bishop-w.svg";
import kingBlack from "@assets/pieces/king-b.svg";
import kingWhite from "@assets/pieces/king-w.svg";
import knightBlack from "@assets/pieces/knight-b.svg";
import knightWhite from "@assets/pieces/knight-w.svg";
import pawnBlack from "@assets/pieces/pawn-b.svg";
import pawnWhite from "@assets/pieces/pawn-w.svg";
import queenBlack from "@assets/pieces/queen-b.svg";
import queenWhite from "@assets/pieces/queen-w.svg";
import rookBlack from "@assets/pieces/rook-b.svg";
import rookWhite from "@assets/pieces/rook-w.svg";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { decodeChessPosition, encodeChessMove, isDrawAcceptanceAction, parseChessMoveActions, type ChessColor, type ChessMoveAction, type ChessPiece } from "./chess";
import styles from "./ChessGame.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    displayName: string;
    legalActions: LegalActionSpec[];
    error: string;
    onLeave: () => void;
    onAction: (payload: Uint8Array) => void;
};

const pieceImages: Record<ChessColor, Record<ChessPiece["type"], string>> = {
    w: { king: kingWhite, queen: queenWhite, rook: rookWhite, bishop: bishopWhite, knight: knightWhite, pawn: pawnWhite },
    b: { king: kingBlack, queen: queenBlack, rook: rookBlack, bishop: bishopBlack, knight: knightBlack, pawn: pawnBlack },
};

const pieceNames: Record<ChessPiece["type"], string> = {
    king: "King",
    queen: "Queen",
    rook: "Rook",
    bishop: "Bishop",
    knight: "Knight",
    pawn: "Pawn",
};

const promotionNames: Record<NonNullable<ChessMoveAction["promotion"]>, string> = {
    q: "Queen",
    r: "Rook",
    b: "Bishop",
    n: "Knight",
};

export default function ChessGame({ snapshot, playerId, displayName, legalActions, error, onLeave, onAction }: Props) {
    const position = decodeChessPosition(snapshot.view);
    const players = snapshot.seatOrder
        .map((id) => snapshot.players.find((player) => player.playerId === id))
        .filter((player) => player?.role.toLowerCase() !== "spectator");
    const whitePlayer = players[0];
    const blackPlayer = players[1];
    const playerColor: ChessColor | null = playerId === whitePlayer?.playerId ? "w" : playerId === blackPlayer?.playerId ? "b" : null;
    const isMyTurn = playerColor !== null && snapshot.activePlayerId === playerId;
    const activePlayer = snapshot.players.find((player) => player.playerId === snapshot.activePlayerId);
    const moves = parseChessMoveActions(legalActions);
    const drawAcceptance = legalActions.find(isDrawAcceptanceAction);
    const [selection, setSelection] = useState<{ version: number; square: string } | null>(null);
    const [promotionSelection, setPromotionSelection] = useState<{ version: number; moves: ChessMoveAction[] } | null>(null);
    const [drawOffer, setDrawOffer] = useState({ version: -1, enabled: false });
    const [confirmingResign, setConfirmingResign] = useState(false);

    const selectedSquare = selection?.version === snapshot.version ? selection.square : "";
    const destinations = new Set(moves.filter((move) => move.from === selectedSquare).map((move) => move.to));
    const promotions = promotionSelection?.version === snapshot.version ? promotionSelection.moves : [];
    const offeringDraw = drawOffer.version === snapshot.version && drawOffer.enabled;
    const whiteAtBottom = playerColor !== "b";
    const ranks = whiteAtBottom ? [8, 7, 6, 5, 4, 3, 2, 1] : [1, 2, 3, 4, 5, 6, 7, 8];
    const files = whiteAtBottom ? "abcdefgh" : "hgfedcba";

    function submitMove(move: ChessMoveAction) {
        onAction(encodeChessMove(move, offeringDraw));
        setSelection(null);
        setPromotionSelection(null);
    }

    function selectSquare(square: string) {
        if (!position || !isMyTurn) return;

        if (selectedSquare) {
            const targetMoves = moves.filter((move) => move.from === selectedSquare && move.to === square);
            if (targetMoves.length === 1) {
                submitMove(targetMoves[0]);
                return;
            }
            if (targetMoves.length > 1) {
                setPromotionSelection({ version: snapshot.version, moves: targetMoves });
                return;
            }
        }

        const piece = position.pieces[square];
        if (piece?.color === position.activeColor) {
            setSelection({ version: snapshot.version, square });
            setPromotionSelection(null);
        } else {
            setSelection(null);
            setPromotionSelection(null);
        }
    }

    const currentTurn = position?.activeColor === "w" ? "White" : "Black";
    const turnDescription = isMyTurn
        ? "Your turn"
        : `${activePlayer?.displayName || currentTurn} to move`;

    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <header className={styles.header}>
                <div className={styles.players}>
                    <div className={`${styles.player} ${snapshot.activePlayerId === whitePlayer?.playerId ? styles.activePlayer : ""}`}>
                        <span>White</span><strong>{whitePlayer?.displayName || "Waiting for player"}</strong>
                    </div>
                    <div className={`${styles.player} ${snapshot.activePlayerId === blackPlayer?.playerId ? styles.activePlayer : ""}`}>
                        <span>Black</span><strong>{blackPlayer?.displayName || "Waiting for player"}</strong>
                    </div>
                    <div className={styles.turnFlag} aria-live="polite">{turnDescription}</div>
                </div>
                <div className={styles.toolbar}>
                    {snapshot.sessionJoinToken && <span className={styles.joinToken}>Invite: {snapshot.sessionJoinToken}</span>}
                    <button className={styles.secondaryButton} onClick={onLeave}>Leave match</button>
                </div>
            </header>

            <section className={styles.boardArea} aria-label="Chess game board">
                {position ? (
                    <div className={styles.board} role="group" aria-label="Chess board">
                        {ranks.flatMap((rank) => [...files].map((file) => {
                            const square = `${file}${rank}`;
                            const piece = position.pieces[square];
                            const isSelected = selectedSquare === square;
                            const isDestination = destinations.has(square);
                            const isCapture = isDestination && piece !== undefined;
                            const shade = ("abcdefgh".indexOf(file) + rank) % 2 === 1 ? styles.darkSquare : styles.lightSquare;
                            const className = [
                                styles.square,
                                shade,
                                isSelected ? styles.selectedSquare : "",
                                isDestination ? styles.destinationSquare : "",
                                isCapture ? styles.captureSquare : "",
                            ].filter(Boolean).join(" ");

                            return (
                                <button
                                    type="button"
                                    key={square}
                                    className={className}
                                    aria-label={piece ? `${piece.color === "w" ? "White" : "Black"} ${pieceNames[piece.type].toLowerCase()} ${square}` : square}
                                    aria-pressed={isSelected}
                                    disabled={!isMyTurn}
                                    onClick={() => selectSquare(square)}
                                >
                                    {piece && (
                                        <span className={styles.chessPiece} aria-hidden="true">
                                            <img className={styles.gopherMascot} src={gopher} alt="" draggable={false} />
                                            <img className={styles.pieceOverlay} src={pieceImages[piece.color][piece.type]} alt="" draggable={false} />
                                        </span>
                                    )}
                                    {isDestination && !piece && <span className={styles.moveDot} aria-hidden="true" />}
                                </button>
                            );
                        }))}
                    </div>
                ) : (
                    <p className={styles.invalidView} role="alert">The Chess position from the server could not be read.</p>
                )}
            </section>

            <div className={styles.moveInfo} aria-live="polite">
                {position ? `Move ${position.fullmove} · ${currentTurn} to move` : "Waiting for a valid position"}
                {isMyTurn && <span>Select one of your pieces, then choose a highlighted square.</span>}
            </div>

            {promotions.length > 0 && (
                <section className={styles.promotion} role="group" aria-label="Choose promotion piece">
                    <span>Promote pawn to</span>
                    {promotions.map((move) => (
                        <button key={move.uci} className={styles.secondaryButton} onClick={() => submitMove(move)}>
                            {promotionNames[move.promotion!]}
                        </button>
                    ))}
                </section>
            )}

            <footer className={styles.actions}>
                {isMyTurn && !drawAcceptance && (
                    <label className={styles.drawOffer}>
                        <input
                            type="checkbox"
                            checked={offeringDraw}
                            onChange={(event) => setDrawOffer({ version: snapshot.version, enabled: event.currentTarget.checked })}
                        />
                        Offer draw with next move
                    </label>
                )}
                {drawAcceptance && <button className={styles.primaryButton} onClick={() => onAction(drawAcceptance.payload)}>Accept draw</button>}
                {confirmingResign ? (
                    <>
                        <span>Resign this game?</span>
                        <button className={styles.primaryButton} onClick={() => onAction(new TextEncoder().encode("resign"))}>Confirm resignation</button>
                        <button className={styles.secondaryButton} onClick={() => setConfirmingResign(false)}>Cancel</button>
                    </>
                ) : (
                    playerColor && <button className={styles.secondaryButton} onClick={() => setConfirmingResign(true)}>Resign</button>
                )}
            </footer>

            {error && <p className={styles.error} role="alert">{error}</p>}
            <span className={styles.playerName} aria-label="You are playing as">{displayName}</span>
            <Outlet />
        </main>
    );
}