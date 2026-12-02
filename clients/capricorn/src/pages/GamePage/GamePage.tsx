import { useEffect, useState } from "react";
import { Outlet } from "react-router-dom";
import background from "@assets/background.png";
import GameActions from "../../components/GameActions";
import GameBoard from "../../components/GameBoard";
import PlayerHand from "../../components/PlayerHand";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import {
    ActionType,
    actionsOfType,
    decodeGoFishView,
    describeInstruction,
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
    const isMyTurn = snapshot.activePlayerId === playerId;
    const gameView = decodeGoFishView(snapshot.view);
    const needsDeal = isMyTurn && actionsOfType(legalActions, ActionType.Deal).length > 0;
    const [responseAction] = actionsOfType(legalActions, ActionType.Send, ActionType.SendAndTopUp);
    const requestedCardIds = responseAction ? responseCardIds(responseAction.payload) : [];
    const responseKey = responseAction
        ? `${snapshot.version}-${Array.from(responseAction.payload).join("-")}`
        : "";
    const selectedResponseCardIds = responseSelection.key === responseKey ? responseSelection.cardIds : [];
    const responseTargetPlayerId = responseAction
        ? seatOrder[responseAction.payload[1]] ?? ""
        : "";
    const askActionAvailable = actionsOfType(legalActions, ActionType.Ask).length > 0;
    const requesterName = snapshot.players.find((player) => player.playerId === responseTargetPlayerId)?.displayName ?? "the requesting player";
    const instruction = describeInstruction(legalActions, { isMyTurn, requesterName });

    // Stale or rejected response is retryable
    useEffect(() => setSubmittedKey(""), [error]);

    function submitResponse() {
        if (!responseAction || submittedKey === responseKey) return;
        setSubmittedKey(responseKey);
        onAction(responseAction.payload);
    }

    function selectTarget(playerId: string) {
        if (import.meta.env.DEV && playerId) {
            console.debug("target selected", {
                playerId,
                seatOrder: snapshot.seatOrder,
                expectedOrder: snapshot.seatOrder.indexOf(playerId),
                askTargetsInLegalActions: [...new Set(
                    actionsOfType(legalActions, ActionType.Ask).map((action) => action.payload[2]),
                )],
            });
        }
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

    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <GameActions
                snapshot={snapshot}
                isMyTurn={isMyTurn}
                targetPlayerId={targetPlayerId}
                legalActions={legalActions}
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
                displayName={displayName}
                hand={gameView?.hand}
                books={gameView?.self.books ?? []}
                version={snapshot.version}
                active={isMyTurn}
                responseAction={responseAction}
                selectedCardIds={selectedResponseCardIds}
                onSelectResponseCard={selectResponseCard}
                onRespond={submitResponse}
            />
            <Outlet />
        </main>
    );
}
