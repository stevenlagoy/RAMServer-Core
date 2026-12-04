import { useEffect, useState } from "react";
import { NetworkClient, type Snapshot } from "../network/connection";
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
                    setState((current) => ({ ...current, playerId: event.playerId, error: "" }));
                    client.requestSessions();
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
                    client.requestSessions();
                    break;
                case "error":
                    setState((current) => ({
                        ...current,
                        connected: event.code === "ERROR_CODE_AUTH_FAILED" ? false : current.connected,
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
        setState((current) => ({ ...current, displayName: displayName.trim(), error: "" }));
        client.connect(address.trim(), displayName.trim());
    }

    function sendAction(payload: Uint8Array) {
        client.sendAction(payload, state.snapshot?.version ?? 0);
    }

    function disconnect() {
        client.close();
        setState(initialState);
    }

    return {
        ...state,
        connect,
        refreshSessions: () => client.requestSessions(),
        quickJoin: () => client.joinSession(),
        createSession: (privateSession: boolean) => client.joinSession("", true, privateSession),
        joinSession: (sessionIdOrToken: string) => client.joinSession(sessionIdOrToken),
        setReady: (ready: boolean) => client.setReady(ready),
        leaveSession: () => client.leaveSession(),
        disconnect,
        sendAction,
    };
}
