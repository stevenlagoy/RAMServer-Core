import {
    SessionStatus,
    type LegalActionsResponse,
    type ListSessionsResponse,
    type MatchHistoryResponse,
    type MatchResult,
    type ServerMessage,
} from "../protocol/gen/ramserver/v1/ramserver_pb";
import {
    createActionRequest,
    createAuthRequest,
    createConnectRequest,
    createJoinSessionRequest,
    createLeaveSessionRequest,
    createLegalActionsRequest,
    createListSessionsRequest,
    createMatchHistoryRequest,
    createSetReadyRequest,
    decodeServerMessage,
    encodeClientMessage,
    errorCodeName,
} from "../protocol/codec";
import { describeConnectionFailure, parseServerAddress, WebSocketTransport, type ServerAddress } from "./transport";
import { GO_FISH_GAME_ID } from "../games/catalog";

export const protocolVersion = "1.2";
export const goFishGameId = GO_FISH_GAME_ID;
export const hostedServer = "https://ramserver-core.cloud.run/connect";
export const localServer = "127.0.0.1:8080";

export { SessionStatus };

export class Player {
    constructor(
        public readonly playerId: string,
        public readonly displayName = "",
        public readonly connected = true,
        public readonly ready = false,
        public readonly role = "",
    ) {}
}

export class Snapshot {
    constructor(
        public readonly sessionId: string,
        public readonly gameId: string,
        public readonly status: SessionStatus,
        public readonly players: Player[] = [],
        public readonly ownerId = "",
        public readonly version = 0,
        public readonly view: Uint8Array<ArrayBufferLike> = new Uint8Array(),
        public readonly activePlayerId = "",
        public readonly playerOrder: string[] = [],
        public readonly annotations: Record<string, string> = {},
        public readonly sessionJoinToken = "",
        public readonly inReplyTo = 0,
    ) {}

    get inProgress(): boolean {
        return this.status === SessionStatus.IN_PROGRESS;
    }

    get seatOrder(): string[] {
        const spectators = new Set(
            this.players
                .filter((player) => player.role.toLowerCase() === "spectator")
                .map((player) => player.playerId),
        );
        const order = this.playerOrder.length ? this.playerOrder : this.players.map((player) => player.playerId);
        return order.filter((id) => !spectators.has(id));
    }
}

export type ConnectedEvent = { type: "connected"; serverVersion: string };
export type AuthedEvent = { type: "authenticated"; playerId: string; reconnectToken: string; sessionId: string };
export type StateEvent = { type: "state"; snapshot: Snapshot };
export type ErrorEvent = { type: "error"; code: string; message: string; inReplyTo: number; sessionId: string };
export type MatchEndedEvent = { type: "matchEnded"; match: MatchResult };
export type LegalActionsEvent = { type: "legalActions"; response: LegalActionsResponse; inReplyTo: number };
export type SessionsEvent = { type: "sessions"; response: ListSessionsResponse; inReplyTo: number };
export type HistoryEvent = { type: "history"; response: MatchHistoryResponse; inReplyTo: number };
export type LeftEvent = { type: "left"; sessionId: string };
export type DisconnectedEvent = { type: "disconnected"; reason: string };
export type NetworkEvent =
    | ConnectedEvent
    | AuthedEvent
    | StateEvent
    | ErrorEvent
    | MatchEndedEvent
    | LegalActionsEvent
    | SessionsEvent
    | HistoryEvent
    | LeftEvent
    | DisconnectedEvent;

type Listener = (event: NetworkEvent) => void;

function getTabStorage(): Storage | undefined {
    try {
        return typeof sessionStorage === "undefined" ? undefined : sessionStorage;
    } catch {
        return undefined;
    }
}

export class NetworkClient {
    private transport: WebSocketTransport | null = null;
    private listeners = new Set<Listener>();
    private sequence = 0;
    private generation = 0;
    private authRequestSequence = 0;
    private retriedFreshAuth = false;
    private serverAddress: ServerAddress | null = null;
    private onTransportFailure: ((reason: string) => void) | null = null;
    private connected = false;

    displayName = "";
    serverVersion = "";
    playerId = "";
    reconnectToken = "";
    sessionId = "";

    subscribe(listener: Listener): () => void {
        this.listeners.add(listener);
        return () => this.listeners.delete(listener);
    }

    private emit(event: NetworkEvent): void {
        if (event.type === "connected") {
            this.connected = true;
            this.serverVersion = event.serverVersion;
        } else if (event.type === "authenticated") {
            this.playerId = event.playerId;
            this.reconnectToken = event.reconnectToken;
            this.sessionId = event.sessionId;
        } else if (event.type === "state" && event.snapshot.sessionId) {
            this.sessionId = event.snapshot.sessionId;
        } else if (event.type === "left" && event.sessionId === this.sessionId) {
            this.sessionId = "";
        } else if (event.type === "disconnected") {
            this.connected = false;
            this.transport = null;
        }
        for (const listener of this.listeners) {
            listener(event);
        }
    }

    connect(addressText: string | ServerAddress, displayName: string): void {
        this.close();
        this.displayName = displayName;
        const tabStorage = getTabStorage();
        if (!this.playerId && !this.reconnectToken && tabStorage) {
            this.playerId = tabStorage.getItem("ramserver.playerId") ?? "";
            this.reconnectToken = tabStorage.getItem("ramserver.reconnectToken") ?? "";
        }
        this.serverAddress = typeof addressText === "string" ? parseServerAddress(addressText) : addressText;
        this.openTransport(this.serverAddress, ++this.generation);
    }

    private openTransport(address: ServerAddress, generation: number): void {
        if (generation !== this.generation) {
            return;
        }

        let url: string;
        if (address.kind === "websocket") {
            url = address.url;
        } else {
            url = `ws://${address.host}:${address.port}/connect`;
        }

        this.sequence = 0;
        this.authRequestSequence = 0;
        this.retriedFreshAuth = false;
        this.connected = false;

        let transport: WebSocketTransport;
        let failed = false;
        const isCurrent = () => generation === this.generation && this.transport === transport;
        const fail = (reason: string) => {
            if (failed || !isCurrent()) {
                return;
            }
            failed = true;
            this.transport = null;
            this.onTransportFailure = null;
            transport.close();
            this.emit({ type: "disconnected", reason });
        };

        transport = new WebSocketTransport(url, {
            onOpen: () => {
                if (!isCurrent()) return;
                this.send(createConnectRequest(this.nextSequence()));
            },
            onData: (bytes) => {
                if (!isCurrent()) return;
                if (bytes.length === 0) {
                    transport.send(new Uint8Array());
                    return;
                }
                this.handleServerMessage(bytes);
            },
            onClose: () => fail(describeConnectionFailure(address)),
            onError: () => fail(describeConnectionFailure(address)),
        });
        this.transport = transport;
        this.onTransportFailure = fail;
    }

    reconnect(): boolean {
        if (!this.serverAddress || this.transport) {
            return false;
        }
        this.openTransport(this.serverAddress, ++this.generation);
        return true;
    }

    private nextSequence(): number {
        this.sequence += 1;
        return this.sequence;
    }

    private send(message: Parameters<typeof encodeClientMessage>[0]): void {
        if (!this.transport) {
            return;
        }
        try {
            this.transport.send(encodeClientMessage(message));
        } catch (error) {
            const reason = error instanceof Error ? error.message : "Could not send message";
            if (this.onTransportFailure) {
                this.onTransportFailure(reason);
            } else {
                this.emit({ type: "disconnected", reason });
            }
        }
    }

    private handleServerMessage(bytes: Uint8Array): void {
        let message: ServerMessage;
        try {
            message = decodeServerMessage(bytes);
        } catch {
            this.emit({
                type: "error",
                code: "ERROR_CODE_MALFORMED_MESSAGE",
                message: "The server sent an undecodable message",
                inReplyTo: 0,
                sessionId: "",
            });
            return;
        }

        const inReplyTo = Number(message.inReplyTo);
        switch (message.payload.case) {
            case "connectResponse":
                this.emit({
                    type: "connected",
                    serverVersion: message.payload.value.serverProtocolVersion,
                });
                this.authenticate();
                break;
            case "authResponse":
                this.emit({
                    type: "authenticated",
                    playerId: message.payload.value.playerId,
                    reconnectToken: message.payload.value.reconnectToken,
                    sessionId: message.payload.value.sessionId,
                });
                const tabStorage = getTabStorage();
                tabStorage?.setItem("ramserver.playerId", message.payload.value.playerId);
                tabStorage?.setItem("ramserver.reconnectToken", message.payload.value.reconnectToken);
                break;
            case "stateUpdate": {
                const state = message.payload.value;
                this.emit({
                    type: "state",
                    snapshot: new Snapshot(
                        state.sessionId,
                        state.gameId,
                        state.status,
                        state.players.map((player) => new Player(
                            player.playerId,
                            player.displayName,
                            player.connected,
                            player.ready,
                            player.role,
                        )),
                        state.ownerPlayerId,
                        Number(state.stateVersion),
                        state.encodedView,
                        state.activePlayerId,
                        state.playerOrder,
                        state.annotations,
                        state.sessionJoinToken,
                        inReplyTo,
                    ),
                });
                break;
            }
            case "errorResponse":
                const error: ErrorEvent = {
                    type: "error",
                    code: errorCodeName(message.payload.value.code),
                    message: message.payload.value.message,
                    inReplyTo,
                    sessionId: message.payload.value.sessionId,
                };
                if (
                    error.code === "ERROR_CODE_AUTH_FAILED" &&
                    inReplyTo === this.authRequestSequence &&
                    !this.retriedFreshAuth &&
                    (this.playerId || this.reconnectToken)
                ) {
                    this.retriedFreshAuth = true;
                    this.clearResumeIdentity();
                    this.authenticate();
                    break;
                }
                if (error.code === "ERROR_CODE_AUTH_FAILED" && inReplyTo === this.authRequestSequence) {
                    this.close();
                }
                this.emit(error);
                break;
            case "matchResult":
                this.emit({ type: "matchEnded", match: message.payload.value });
                break;
            case "legalActionsResponse":
                this.emit({
                    type: "legalActions",
                    response: message.payload.value,
                    inReplyTo,
                });
                break;
            case "listSessionsResponse":
                this.emit({
                    type: "sessions",
                    response: message.payload.value,
                    inReplyTo,
                });
                break;
            case "matchHistoryResponse":
                this.emit({
                    type: "history",
                    response: message.payload.value,
                    inReplyTo,
                });
                break;
            case "leaveSessionResponse":
                this.emit({ type: "left", sessionId: message.payload.value.sessionId });
                break;
        }
    }

    authenticate(): void {
        this.authRequestSequence = this.nextSequence();
        this.send(createAuthRequest(
            this.authRequestSequence,
            this.displayName,
            this.playerId,
            this.reconnectToken,
        ));
    }

    private clearResumeIdentity(): void {
        this.playerId = "";
        this.reconnectToken = "";
        this.sessionId = "";
        const tabStorage = getTabStorage();
        tabStorage?.removeItem("ramserver.playerId");
        tabStorage?.removeItem("ramserver.reconnectToken");
    }

    setResumeIdentity(playerId: string, reconnectToken: string): void {
        this.playerId = playerId;
        this.reconnectToken = reconnectToken;
    }

    joinSession(sessionId = "", createNew = false, privateSession = false, gameId = goFishGameId): void {
        this.send(createJoinSessionRequest(this.nextSequence(), {
            gameId,
            sessionId,
            createNew,
            privateSession,
        }));
    }

    leaveSession(): void {
        this.sendForSession((sequence, sessionId) => createLeaveSessionRequest(sequence, sessionId));
    }

    setReady(ready = true): void {
        this.sendForSession((sequence, sessionId) => createSetReadyRequest(sequence, sessionId, ready));
    }

    requestLegalActions(): void {
        this.sendForSession((sequence, sessionId) => createLegalActionsRequest(sequence, sessionId));
    }

    requestSessions(gameId = goFishGameId): void {
        this.send(createListSessionsRequest(this.nextSequence(), gameId));
    }

    requestHistory(): void {
        this.sendForSession((sequence, sessionId) => createMatchHistoryRequest(sequence, sessionId));
    }

    sendAction(encodedAction: Uint8Array, expectedStateVersion = 0): void {
        this.sendForSession((sequence, sessionId) => createActionRequest(
            sequence,
            sessionId,
            encodedAction,
            expectedStateVersion,
        ));
    }

    private sendForSession(
        createRequest: (sequence: number, sessionId: string) => Parameters<typeof encodeClientMessage>[0],
    ): void {
        if (!this.sessionId) {
            return;
        }
        this.send(createRequest(this.nextSequence(), this.sessionId));
    }

    close(): void {
        this.generation += 1;
        this.serverAddress = null;
        this.onTransportFailure = null;
        this.transport?.close();
        this.transport = null;
        this.connected = false;
        this.sessionId = "";
    }

    get isConnected(): boolean {
        return this.connected;
    }
}
