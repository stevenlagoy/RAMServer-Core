import { useState } from "react";
import RankPickerDialog from "../RankPickerDialog";
import RulesDialog from "../RulesDialog";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { rankLabels } from "../../protocol/gofish";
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
    const askActions = legalActions.filter((action) => action.payload[0] === 1);
    const availableRanks = [...new Set(askActions
        .filter((action) => snapshot.playerOrder[action.payload[2]] === targetPlayerId)
        .map((action) => action.payload[3]))].sort((first, second) => first - second);
    const drawAction = legalActions.find((action) => action.payload[0] === 5);
    const dealAction = legalActions.find((action) => action.payload[0] === 8);
    const bookActions = legalActions.filter((action) => action.payload[0] === 4);
    const endTurnAction = legalActions.find((action) => action.payload[0] === 7);
    const needsDeal = isMyTurn && dealAction !== undefined;
    const showRankPicker = isMyTurn && !needsDeal && targetPlayerId !== "" && availableRanks.length > 0;
    const hasTurnActions = isMyTurn && (
        needsDeal || drawAction !== undefined || bookActions.length > 0 || endTurnAction !== undefined
    );

    function askForRank(rank: number) {
        const action = askActions.find((candidate) =>
            snapshot.playerOrder[candidate.payload[2]] === targetPlayerId && candidate.payload[3] === rank);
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
                </div>
                <div className={styles.toolbar}>
                    <button className={styles.secondaryButton} onClick={() => setRulesOpen(true)}>Rules</button>
                    <button className={styles.secondaryButton} onClick={onLeave}>Leave match</button>
                </div>
            </header>
            {hasTurnActions && (
                <section className={styles.actions} aria-label="Available actions">
                    {needsDeal && dealAction && (
                        <button className={styles.primaryButton} onClick={() => onAction(dealAction.payload)}>
                            Deal the cards
                        </button>
                    )}
                    {!needsDeal && drawAction && (
                        <button className={styles.primaryButton} onClick={() => onAction(drawAction.payload)}>Go fish</button>
                    )}
                    {bookActions.map((action, index) => (
                        <button className={styles.secondaryButton} key={`book-${index}`} onClick={() => onAction(action.payload)}>
                            {action.description || `Place ${rankLabels[action.payload[2] - 1]?.toLowerCase()} book`}
                        </button>
                    ))}
                    {endTurnAction && (
                        <button className={styles.secondaryButton} onClick={() => onAction(endTurnAction.payload)}>
                            {endTurnAction.description || "End turn"}
                        </button>
                    )}
                </section>
            )}
            {error && <span className={styles.error} role="alert">{error}</span>}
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