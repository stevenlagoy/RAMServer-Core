import { useEffect } from "react";
import { Navigate, useNavigate, useParams } from "react-router-dom";
import { useGameSession } from "../../hooks/useGameSession";
import { gameById } from "../../games/catalog";
import SessionBrowserPage from "./SessionBrowserPage";

type Props = {
    game: ReturnType<typeof useGameSession>;
};

export default function SessionBrowserRoute({ game }: Props) {
    const { gameId } = useParams();
    const navigate = useNavigate();
    const selectedGame = gameById(gameId);
    const refreshSessions = game.refreshSessions;

    useEffect(() => {
        if (selectedGame?.available) {
            refreshSessions(selectedGame.id);
        }
    }, [refreshSessions, selectedGame?.available, selectedGame?.id]);

    if (!selectedGame?.available) {
        return <Navigate to="/games" replace />;
    }

    return (
        <SessionBrowserPage
            game={selectedGame}
            displayName={game.displayName}
            connected={game.connected}
            sessions={game.sessions}
            error={game.error}
            onRefresh={() => refreshSessions(selectedGame.id)}
            onQuickJoin={() => game.quickJoin(selectedGame.id)}
            onCreate={(privateSession) => game.createSession(privateSession, selectedGame.id)}
            onJoin={(sessionIdOrToken) => game.joinSession(sessionIdOrToken, selectedGame.id)}
            onChangeGame={() => navigate("/games")}
            onDisconnect={game.disconnect}
        />
    );
}