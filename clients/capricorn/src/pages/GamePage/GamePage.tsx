import { useState } from "react";
import { Outlet } from "react-router-dom";
import background from "@assets/background.png";
import GameActions from "../../components/GameActions";
import GameBoard from "../../components/GameBoard";
import PlayerHand from "../../components/PlayerHand";
import type { Snapshot } from "../../network/connection";
import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";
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
    const [targetPlayerId, setTargetPlayerId] = useState("");
    const responseAction = legalActions.find((action) => action.payload[0] === 2 || action.payload[0] === 3);

    return (
        <main className={styles.page} style={{ backgroundImage: `url(${background})` }}>
            <GameActions
                snapshot={snapshot}
                playerId={playerId}
                targetPlayerId={targetPlayerId}
                legalActions={legalActions}
                error={error}
                onTargetSelect={setTargetPlayerId}
                onLeave={onLeave}
                onAction={onAction}
            />
            <GameBoard
                snapshot={snapshot}
                playerId={playerId}
                targetPlayerId={targetPlayerId}
                onSelectPlayer={setTargetPlayerId}
            />
            <PlayerHand
                displayName={displayName}
                role={snapshot.players.find((player) => player.playerId === playerId)?.role ?? "Player"}
                hasCards={snapshot.view.length > 0}
                responseAction={responseAction}
                onAction={onAction}
            />
            <Outlet />
        </main>
    );
}
