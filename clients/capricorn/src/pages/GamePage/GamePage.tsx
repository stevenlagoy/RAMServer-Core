import { useEffect, useState } from "react";
import { Outlet } from "react-router-dom";
import background from "@assets/background.png";
import GameActions from "../../components/GameActions";
import GameBoard from "../../components/GameBoard";
import PlayerHand from "../../components/PlayerHand";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { CHESS_GAME_ID, TTT_GAME_ID, ULTIMATE_TTT_GAME_ID } from "../../games/catalog";
import ChessGame from "../../games/chess/ChessGame";
import TicTacToeGame from "../../games/tictactoe/TicTacToeGame";
import UltimateTicTacToeGame from "../../games/ultimatetictactoe/UltimateTicTacToeGame";
import {
    ActionType,
    actionsOfType,
    decodeGoFishView,
    describeInstruction,
    goFishPlayerOrder,
    responseCardIds,
} from "../../utils/gameHelpers";
import styles from "./GamePage.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    displayName: string;
    legalActions: LegalActionSpec[];
    error: string;
    onLeave: () => void;
    onAction: (payload: Uint8Array) => void;
};

export default function GamePage({ snapshot, playerId, displayName, legalActions, error, onLeave, onAction }: Props) {
    const [targetSelection, setTargetSelection] = useState({ version: -1, playerId: "" });
    const [submittedKey, setSubmittedKey] = useState("");
    const [responseSelection, setResponseSelection] = useState<{ key: string; cardIds: number[] }>({ key: "", cardIds: [] });
    const targetPlayerId = targetSelection.version === snapshot.version ? targetSelection.playerId : "";
    const seatOrder = snapshot.seatOrder;
    const gamePlayerOrder = goFishPlayerOrder(seatOrder, snapshot.players);
    const isMyTurn = snapshot.activePlayerId === playerId;
    const isSpectator = snapshot.players.some(
        (player) => player.playerId === playerId && player.role.toLowerCase() === "spectator",
    );
    const gameView = decodeGoFishView(snapshot.view);
    const needsDeal = isMyTurn && actionsOfType(legalActions, ActionType.Deal).length > 0;
    const [responseAction] = actionsOfType(legalActions, ActionType.Send, ActionType.SendAndTopUp);
    const requestedCardIds = responseAction ? responseCardIds(responseAction.payload) : [];
    const responseKey = responseAction
        ? `${snapshot.version}-${Array.from(responseAction.payload).join("-")}`
        : "";
    const selectedResponseCardIds = responseSelection.key === responseKey ? responseSelection.cardIds : [];
    const responseTargetPlayerId = responseAction
        ? gamePlayerOrder[responseAction.payload[2]] ?? ""
        : "";
    const askActionAvailable = actionsOfType(legalActions, ActionType.Ask).length > 0;
    const requesterName = snapshot.players.find((player) => player.playerId === responseTargetPlayerId)?.displayName ?? "the requesting player";
    const instruction = describeInstruction(legalActions, { isMyTurn, requesterName, poolSize: gameView?.poolSize });

    // Stale or rejected response is retryable
    useEffect(() => setSubmittedKey(""), [error]);

    function submitResponse() {
        if (!responseAction || submittedKey === responseKey) return;
        setSubmittedKey(responseKey);
        onAction(responseAction.payload);
    }

    function selectTarget(playerId: string) {
        setTargetSelection({ version: snapshot.version, playerId });
    }

    function selectResponseCard(cardId: number) {
        setSubmittedKey("");
        const selected = responseSelection.key === responseKey ? responseSelection.cardIds : [];
        const cardIds = selected.includes(cardId)
            ? selected.filter((selectedId) => selectedId !== cardId)
            : [...selected, cardId];
        setResponseSelection({ key: responseKey, cardIds });
    }

    function dropResponseCard(cardId: number) {
        if (!responseAction || !requestedCardIds.includes(cardId)) return;
        const selected = responseSelection.key === responseKey ? responseSelection.cardIds : [];
        const cardIds = selected.includes(cardId) ? selected : [...selected, cardId];
        setResponseSelection({ key: responseKey, cardIds });
        if (requestedCardIds.every((requestedId) => cardIds.includes(requestedId))) {
            submitResponse();
        }
    }

    if (snapshot.gameId === TTT_GAME_ID) {
        return (
            <TicTacToeGame
                snapshot={snapshot}
                playerId={playerId}
                legalActions={legalActions}
                error={error}
                onLeave={onLeave}
                onAction={onAction}
            />
        );
    }

    if (snapshot.gameId === ULTIMATE_TTT_GAME_ID) {
        return (
            <UltimateTicTacToeGame
                snapshot={snapshot}
                playerId={playerId}
                legalActions={legalActions}
                error={error}
                onLeave={onLeave}
                onAction={onAction}
            />
        );
    }

    if (snapshot.gameId === CHESS_GAME_ID) {
        return (
            <ChessGame
                snapshot={snapshot}
                playerId={playerId}
                displayName={displayName}
                legalActions={legalActions}
                error={error}
                onLeave={onLeave}
                onAction={onAction}
            />
        );
    }

    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <GameActions
                snapshot={snapshot}
                playerName={displayName}
                bookCount={gameView?.self.books.length ?? 0}
                poolSize={gameView?.poolSize}
                isMyTurn={isMyTurn}
                targetPlayerId={targetPlayerId}
                legalActions={legalActions}
                responseAction={responseAction}
                error={error}
                onTargetSelect={selectTarget}
                onLeave={onLeave}
                onAction={onAction}
            />
            <GameBoard
                snapshot={snapshot}
                playerId={playerId}
                view={gameView}
                targetPlayerId={targetPlayerId}
                canSelectPlayers={isMyTurn && askActionAvailable && !responseAction && !needsDeal}
                instruction={instruction}
                dropTargetPlayerId={responseTargetPlayerId}
                onSelectPlayer={selectTarget}
                onDropCard={dropResponseCard}
            />
            <PlayerHand
                hand={gameView?.hand}
                version={snapshot.version}
                active={isMyTurn}
                spectator={isSpectator}
                responseAction={responseAction}
                selectedCardIds={selectedResponseCardIds}
                onSelectResponseCard={selectResponseCard}
                onRespond={submitResponse}
            />
            <Outlet />
        </main>
    );
}
