import Player from "../Player";
import styles from "./PlayerRoster.module.scss";

type RosterPlayer = {
    playerId: string;
    displayName: string;
    role: string;
    ready: boolean;
    connected: boolean;
};

type Props = {
    players: RosterPlayer[];
    playerId?: string;
    winnerIds?: string[];
    className?: string;
};

export default function PlayerRoster({ players, playerId, winnerIds, className = "" }: Props) {
    const winners = winnerIds ? new Set(winnerIds) : null;

    return (
        <div className={`${styles.roster} ${className}`}>
            {players.map((player) => {
                const winner = winners?.has(player.playerId) ?? false;

                return (
                    <Player
                        key={player.playerId}
                        variant="roster"
                        displayName={player.displayName}
                        role={winner ? "Winner" : player.role || "Player"}
                        connected={player.connected}
                        ready={winners ? undefined : player.ready}
                        active={winner}
                        isSelf={player.playerId === playerId}
                    />
                );
            })}
        </div>
    );
}