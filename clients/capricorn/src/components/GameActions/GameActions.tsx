import { useState } from "react";
import RulesDialog from "../RulesDialog";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { encodeDeal, rankLabels } from "../../protocol/gofish";
import styles from "./GameActions.module.scss";

type Props = {
    snapshot: Snapshot;
    playerId: string;
    targetPlayerId: string;
    legalActions: LegalActionSpec[];
    error: string;
    onTargetSelect: (playerId: string) => void;
    onLeave: () => void;
    onAction: (payload: Uint8Array) => void;
};

export default function GameActions({ snapshot, playerId, targetPlayerId, legalActions, error, onTargetSelect, onLeave, onAction }: Props) {
    const [selectedRank, setSelectedRank] = useState(1);
    const [rulesOpen, setRulesOpen] = useState(false);
    const ownPlayer = snapshot.players.find((player) => player.playerId === playerId);
    const activePlayer = snapshot.players.find((player) => player.playerId === snapshot.activePlayerId);
    const otherPlayers = snapshot.players.filter((player) => player.playerId !== playerId);
    const askActions = legalActions.filter((action) => action.payload[0] === 1);
    const availableRanks = new Set(askActions
        .filter((action) => snapshot.playerOrder[action.payload[2]] === targetPlayerId)
        .map((action) => action.payload[3]));
    const askAction = askActions.find((action) =>
        snapshot.playerOrder[action.payload[2]] === targetPlayerId && action.payload[3] === selectedRank);
    const drawAction = legalActions.find((action) => action.payload[0] === 5);
    const bookActions = legalActions.filter((action) => action.payload[0] === 4);
    const endTurnAction = legalActions.find((action) => action.payload[0] === 7);
    const isDealer = ownPlayer?.role.toLowerCase() === "dealer";

    function deal() {
        const dealerOrder = snapshot.playerOrder.indexOf(playerId);
        const firstPlayerOrder = snapshot.playerOrder.findIndex((id) => id !== playerId);
        if (dealerOrder >= 0 && firstPlayerOrder >= 0) {
            onAction(encodeDeal(dealerOrder, firstPlayerOrder));
        }
    }

    return (
        <>
            <header className={styles.header}>
                <div className={styles.turnFlag} aria-live="polite">
                    <span className={styles.turnDot} />
                    {activePlayer ? `${activePlayer.displayName}'s turn` : "Waiting for the dealer"}
                </div>
                <div className={styles.toolbar}>
                    <span className={styles.tableId}>Table {snapshot.sessionId.slice(0, 8)}</span>
                    <button className={styles.secondaryButton} onClick={() => setRulesOpen(true)}>Rules</button>
                    <button className={styles.secondaryButton} onClick={onLeave}>Leave match</button>
                </div>
            </header>
            <section className={styles.actions} aria-label="Game actions">
                {isDealer && snapshot.view.length === 0 ? (
                    <button className={styles.primaryButton} disabled={snapshot.activePlayerId !== playerId} onClick={deal}>
                        Deal the cards
                    </button>
                ) : (
                    <>
                        <label className={styles.actionField}>
                            Ask
                            <select value={targetPlayerId} onChange={(event) => onTargetSelect(event.target.value)}>
                                <option value="">Choose player</option>
                                {otherPlayers.map((player) => (
                                    <option key={player.playerId} value={player.playerId}>{player.displayName}</option>
                                ))}
                            </select>
                        </label>
                        <label className={styles.actionField}>
                            for
                            <select value={selectedRank} onChange={(event) => setSelectedRank(Number(event.target.value))}>
                                {rankLabels.map((rank, index) => (
                                    <option key={rank} value={index + 1} disabled={!availableRanks.has(index + 1)}>
                                        {rank}
                                    </option>
                                ))}
                            </select>
                        </label>
                        <button className={styles.primaryButton} disabled={!askAction} onClick={() => askAction && onAction(askAction.payload)}>
                            Ask for cards
                        </button>
                        <button className={styles.secondaryButton} disabled={!drawAction} onClick={() => drawAction && onAction(drawAction.payload)}>
                            Go fish
                        </button>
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
                    </>
                )}
                {error && <span className={styles.error} role="alert">{error}</span>}
            </section>
            <RulesDialog open={rulesOpen} onClose={() => setRulesOpen(false)} />
        </>
    );
}