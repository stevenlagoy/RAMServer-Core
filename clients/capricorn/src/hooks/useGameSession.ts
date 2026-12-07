import { useCallback, useEffect, useState } from "react";
import { NetworkClient, goFishGameId, type Snapshot } from "../network/connection";
import type { LegalActionSpec, MatchResult, SessionInfo } from "../protocol/gen/ramserver/v1/ramserver_pb";

type SessionState = {
    connected: boolean;
    displayName: string;
    playerId: string;
    snapshot: Snapshot | null;
    sessions: SessionInfo[];
    legalActions: LegalActionSpec[];
    matchResult: MatchResult | null;
    error: string;
};

const initialState: SessionState = {
    connected: false,
    displayName: "",
    playerId: "",
    snapshot: null,
    sessions: [],
    legalActions: [],
    matchResult: null,
    error: "",
};

export function useGameSession() {
    const [client] = useState(() => new NetworkClient());
    const [state, setState] = useState(initialState);

    useEffect(() => {
        const unsubscribe = client.subscribe((event) => {
            switch (event.type) {
                case "connected":
                    setState((current) => ({ ...current, connected: true, error: "" }));
                    break;
                case "authenticated":
                    setState((current) => {
                        const sameSession = Boolean(event.sessionId && current.snapshot?.sessionId === event.sessionId);
                        return {
                            ...current,
                            playerId: event.playerId,
                            snapshot: sameSession ? current.snapshot : null,
                            legalActions: sameSession ? current.legalActions : [],
                            matchResult: sameSession ? current.matchResult : null,
                            error: "",
                        };
                    });
                    break;
                case "state":
                    setState((current) => ({
                        ...current,
                        snapshot: event.snapshot,
                        legalActions: [],
                        matchResult: event.snapshot.inProgress ? null : current.matchResult,
                        error: "",
                    }));
                    break;
                case "sessions":
                    setState((current) => ({ ...current, sessions: event.response.sessions }));
                    break;
                case "legalActions":
                    setState((current) => ({ ...current, legalActions: event.response.legalActions }));
                    break;
                case "matchEnded":
                    setState((current) => ({ ...current, matchResult: event.match }));
                    break;
                case "left":
                    setState((current) => ({ ...current, snapshot: null, matchResult: null, legalActions: [] }));
                    break;
                case "error":
                    setState((current) => ({
                        ...current,
                        connected: event.code === "ERROR_CODE_AUTH_FAILED" ? false : current.connected,
                        playerId: event.code === "ERROR_CODE_AUTH_FAILED" ? "" : current.playerId,
                        snapshot: event.code === "ERROR_CODE_AUTH_FAILED" ? null : current.snapshot,
                        legalActions: event.code === "ERROR_CODE_AUTH_FAILED" ? [] : current.legalActions,
                        matchResult: event.code === "ERROR_CODE_AUTH_FAILED" ? null : current.matchResult,
                        error: event.message || event.code,
                    }));
                    break;
                case "disconnected":
                    setState((current) => ({ ...current, connected: false, error: event.reason }));
                    break;
            }
        });
        return () => {
            unsubscribe();
            client.close();
        };
    }, [client]);

    useEffect(() => {
        if (state.snapshot?.inProgress && state.snapshot.activePlayerId === state.playerId) {
            client.requestLegalActions();
        }
    }, [client, state.playerId, state.snapshot?.activePlayerId, state.snapshot?.inProgress, state.snapshot?.version]);

    function connect(displayName: string, address: string) {
        setState((current) => ({
            ...current,
            connected: false,
            displayName: displayName.trim(),
            error: "",
        }));
        client.connect(address.trim(), displayName.trim());
    }

    function sendAction(payload: Uint8Array) {
        client.sendAction(payload, state.snapshot?.version ?? 0);
    }

    function disconnect() {
        client.close();
        setState(initialState);
    }

    function clearMatchResult() {
        setState((current) => ({ ...current, matchResult: null }));
    }

    const refreshSessions = useCallback((gameId = goFishGameId) => {
        setState((current) => ({ ...current, sessions: [] }));
        client.requestSessions(gameId);
    }, [client]);
    const quickJoin = useCallback((gameId = goFishGameId) => client.joinSession("", false, false, gameId), [client]);
    const createSession = useCallback((privateSession: boolean, gameId = goFishGameId) => {
        client.joinSession("", true, privateSession, gameId);
    }, [client]);
    const joinSession = useCallback((sessionIdOrToken: string, gameId = goFishGameId) => {
        client.joinSession(sessionIdOrToken, false, false, gameId);
    }, [client]);

    return {
        ...state,
        connect,
        refreshSessions,
        quickJoin,
        createSession,
        joinSession,
        setReady: (ready: boolean) => client.setReady(ready),
        leaveSession: () => client.leaveSession(),
        disconnect,
        clearMatchResult,
        sendAction,
    };
}
