import { useEffect } from "react";
import { BrowserRouter, Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import EntryPage from "@pages/EntryPage";
import GamePage from "@pages/GamePage";
import MatchResultPage from "@pages/MatchResult";
import SessionBrowserPage from "@pages/SessionBrowser";
import WaitingRoomPage from "@pages/WaitingRoom";
import { useGameSession } from "./hooks/useGameSession";

export function AppRoutes() {
  const game = useGameSession();
  const { pathname } = useLocation();
  const screen = pathname.split("/")[1] || "entry";
  const navigate = useNavigate();

  useEffect(() => {
    let path = "/";

    if (game.playerId && game.matchResult) {
      path = "/game/results";
    } else if (game.snapshot?.inProgress) {
      path = "/game";
    } else if (game.snapshot) {
      path = "/waiting-room";
    } else if (game.playerId) {
      path = "/sessions";
    }

    if (pathname !== path) {
      navigate(path, { replace: true });
    }
  }, [game.matchResult, game.playerId, game.snapshot, navigate, pathname]);

  return (
    <div className="screen" key={screen}>
      <Routes>
        <Route
          path="/"
          element={game.playerId
            ? <Navigate to="/sessions" replace />
            : <EntryPage onConnect={game.connect} connecting={game.connected} error={game.error} />}
        />
        <Route
          path="/sessions"
          element={game.playerId
            ? <SessionBrowserPage
                displayName={game.displayName}
                connected={game.connected}
                sessions={game.sessions}
                error={game.error}
                onRefresh={game.refreshSessions}
                onQuickJoin={game.quickJoin}
                onCreate={game.createSession}
                onJoin={game.joinSession}
                onDisconnect={game.disconnect}
              />
            : <Navigate to="/" replace />}
        />
        <Route
          path="/waiting-room"
          element={game.snapshot && !game.snapshot.inProgress
            ? <WaitingRoomPage
                snapshot={game.snapshot}
                playerId={game.playerId}
                error={game.error}
                onLeave={game.leaveSession}
                onSetReady={game.setReady}
              />
            : <Navigate to={game.playerId ? "/sessions" : "/"} replace />}
        />
        <Route
          path="/game"
          element={game.snapshot && (game.snapshot.inProgress || game.matchResult)
            ? <GamePage
                snapshot={game.snapshot}
                playerId={game.playerId}
                displayName={game.displayName}
                legalActions={game.legalActions}
                error={game.error}
                onLeave={game.leaveSession}
                onAction={game.sendAction}
              />
            : <Navigate to={game.playerId ? "/sessions" : "/"} replace />}
        >
          <Route
            path="results"
            element={game.matchResult
              ? <MatchResultPage result={game.matchResult} snapshot={game.snapshot} onReturn={game.leaveSession} />
              : null}
          />
        </Route>
        <Route path="*" element={<Navigate to={game.playerId ? "/sessions" : "/"} replace />} />
      </Routes>
    </div>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <AppRoutes />
    </BrowserRouter>
  );
}
