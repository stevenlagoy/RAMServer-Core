import { useState } from "react";
import { Outlet } from "react-router-dom";
import background from "@assets/background.png";
import GameActions from "../../components/GameActions";
import GameBoard from "../../components/GameBoard";
import PlayerHand from "../../components/PlayerHand";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
import { decodeGoFishView } from "../../utils/gameHelpers";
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
    const targetPlayerId = targetSelection.version === snapshot.version ? targetSelection.playerId : "";
    const isMyTurn = snapshot.activePlayerId === playerId;
    const gameView = decodeGoFishView(snapshot.view);
    const needsDeal = isMyTurn && legalActions.some((action) => action.payload[0] === 8);
    const responseAction = legalActions.find((action) => action.payload[0] === 2 || action.payload[0] === 3);
    const drawAction = legalActions.some((action) => action.payload[0] === 5);
    const askActionAvailable = legalActions.some((action) => action.payload[0] === 1);
    const bookActionAvailable = legalActions.some((action) => action.payload[0] === 4);
    const endTurnAvailable = legalActions.some((action) => action.payload[0] === 7);
    const instruction = !isMyTurn
        ? ""
        : needsDeal
            ? "Deal the cards to start the game."
            : responseAction
                ? "Select every requested card in your hand, then send them."
                : drawAction
                    ? "Go fish: draw a card from the pool."
                    : askActionAvailable
                        ? "Choose a player to ask for a rank in your hand."
                        : bookActionAvailable
                            ? "Place a completed book or end your turn."
                            : endTurnAvailable
                                ? "End your turn."
                                : "";

    function selectTarget(playerId: string) {
        setTargetSelection({ version: snapshot.version, playerId });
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
                onSelectPlayer={selectTarget}
            />
            <PlayerHand
                displayName={displayName}
                role={snapshot.players.find((player) => player.playerId === playerId)?.role ?? "Player"}
                hand={gameView?.hand}
                books={gameView?.self.books ?? []}
                responseAction={responseAction}
                onAction={onAction}
            />
            <Outlet />
        </main>
    );
}
