import { useState } from "react";
import RankPickerDialog from "../RankPickerDialog";
import RulesDialog from "../RulesDialog";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { rankLabels } from "../../protocol/gofish";
import { ActionType, actionsOfType, askActionsForTarget } from "../../utils/gameHelpers";
import styles from "./GameActions.module.scss";

type Props = {
    snapshot: Snapshot;
    isMyTurn: boolean;
    targetPlayerId: string;
    legalActions: LegalActionSpec[];
    error: string;
    onTargetSelect: (playerId: string) => void;
    onLeave: () => void;
    onAction: (payload: Uint8Array) => void;
};

export default function GameActions({
    snapshot,
    isMyTurn,
    targetPlayerId,
    legalActions,
    error,
    onTargetSelect,
    onLeave,
    onAction,
}: Props) {
    const [rulesOpen, setRulesOpen] = useState(false);
    const activePlayer = snapshot.players.find((player) => player.playerId === snapshot.activePlayerId);
    const spectatorCount = snapshot.players.filter((player) => player.role.toLowerCase() === "spectator").length;
    const targetAskActions = askActionsForTarget(legalActions, snapshot.seatOrder, targetPlayerId);
    const availableRanks = [...new Set(targetAskActions.map((action) => action.payload[3]))]
        .sort((first, second) => first - second);
    const [drawAction] = actionsOfType(legalActions, ActionType.Draw);
    const [dealAction] = actionsOfType(legalActions, ActionType.Deal);
    const bookActions = actionsOfType(legalActions, ActionType.PlaceBook);
    const topUpActions = actionsOfType(legalActions, ActionType.TopUp);
    const catchActions = actionsOfType(legalActions, ActionType.Catch);
    const [endTurnAction] = actionsOfType(legalActions, ActionType.EndTurn);
    const needsDeal = isMyTurn && dealAction !== undefined;
    const showRankPicker = isMyTurn && !needsDeal && targetPlayerId !== "" && availableRanks.length > 0;
    const targetName = snapshot.players.find((player) => player.playerId === targetPlayerId)?.displayName ?? "that player";
    const askingBlocked = isMyTurn && !needsDeal && targetPlayerId == "" && availableRanks.length === 0 && actionsOfType(legalActions, ActionType.Ask).length > 0;
    const knownActionTypes = new Set<number>(Object.values(ActionType));
    const otherActions = legalActions.filter((action) => !knownActionTypes.has(action.payload[0]));
    const hasTurnActions = isMyTurn && legalActions.length > 0;

    function askForRank(rank: number) {
        const action = targetAskActions.find((candidate) => candidate.payload[3] === rank);
        if (action) {
            onAction(action.payload);
            onTargetSelect("");
        }
    }

    return (
        <>
            <header className={styles.header}>
                <div className={styles.headerDetails}>
                    <div className={styles.turnFlag} aria-live="polite">
                        <span className={styles.turnDot} />
                        {isMyTurn ? "Your turn" : `${activePlayer?.displayName ?? "Waiting"}'s turn`}
                    </div>
                    <div className={styles.joinToken} title="Session join token">
                        <span>Join token</span>
                        <strong>{snapshot.sessionJoinToken || "Unavailable"}</strong>
                    </div>
                    {spectatorCount > 0 && (
                        <div className={styles.spectatorCount} aria-label={`${spectatorCount} spectators`}>
                            {spectatorCount} {spectatorCount === 1 ? "spectator" : "spectators"}
                        </div>
                    )}
                </div>
                <div className={styles.toolbar}>
                    <button className={styles.secondaryButton} onClick={() => setRulesOpen(true)}>Rules</button>
                    <button className={styles.secondaryButton} onClick={onLeave}>Leave match</button>
                </div>
            </header>
            <section className={styles.actions} aria-label="Available actions">
                {hasTurnActions && <>
                    {needsDeal && dealAction && (
                        <button className={styles.primaryButton} onClick={() => onAction(dealAction.payload)}>
                            Deal the cards
                        </button>
                    )}
                    {!needsDeal && drawAction && (
                        <button className={styles.primaryButton} onClick={() => onAction(drawAction.payload)}>Go fish</button>
                    )}
                    {!needsDeal && topUpActions.map((action, index) => (
                        <button className={styles.primaryButton} key={`top-up-${index}`} onClick={() => onAction(action.payload)}>
                            {action.description || "Draw a card"}
                        </button>
                    ))}
                    {bookActions.map((action, index) => (
                        <button className={styles.secondaryButton} key={`book-${index}`} onClick={() => onAction(action.payload)}>
                            {action.description || `Place ${rankLabels[action.payload[2] - 1]?.toLowerCase()} book`}
                        </button>
                    ))}
                    {catchActions.map((action, index) => (
                        <button className={styles.primaryButton} key={`catch-${index}`} onClick={() => onAction(action.payload)}>
                            {action.description || "Make a catch"}
                        </button>
                    ))}
                    {endTurnAction && (
                        <button className={styles.secondaryButton} onClick={() => onAction(endTurnAction.payload)}>
                            {endTurnAction.description || "End turn"}
                        </button>
                    )}
                    {otherActions.map((action, index) => (
                        <button className={styles.primaryButton} key={`action-${index}`} onClick={() => onAction(action.payload)}>
                            {action.description || "Continue"}
                        </button>
                    ))}
                </>}
            </section>
            <span className={styles.error} role="alert">
                {error || (askingBlocked ? `No legal request found for ${targetName}.` : "")}
            </span>
            <RankPickerDialog
                key={`${snapshot.version}-${targetPlayerId}`}
                open={showRankPicker}
                playerName={snapshot.players.find((player) => player.playerId === targetPlayerId)?.displayName ?? "player"}
                ranks={availableRanks}
                onChoose={askForRank}
                onClose={() => onTargetSelect("")}
            />
            <RulesDialog open={rulesOpen} onClose={() => setRulesOpen(false)} />
        </>
    );
}