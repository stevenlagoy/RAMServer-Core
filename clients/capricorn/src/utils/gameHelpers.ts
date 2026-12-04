import { cards } from "@data/cards";
import { rankLabels } from "../protocol/gofish";

const ranks = ["Ace", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Jack", "Queen", "King"];
const suits = ["Spades", "Hearts", "Diamonds", "Clubs"];

export const ActionType = {
    Ask: 1,
    Send: 2,
    SendAndTopUp: 3,
    PlaceBook: 4,
    Draw: 5,
    TopUp: 6,
    EndTurn: 7,
    Deal: 8,
    Catch: 9,
} as const;

type HasPayload = { payload: Uint8Array };

export function actionsOfType<T extends HasPayload>(actions: T[], ...types: number[]): T[] {
    return actions.filter((action) => types.includes(action.payload[0]));
}

export function goFishPlayerOrder(
    seatOrder: string[],
    players: { playerId: string; role: string }[],
): string[] {
    const dealerId = players.find((player) => player.role.toLowerCase() === "dealer")?.playerId;
    return dealerId && seatOrder.includes(dealerId)
        ? [...seatOrder.filter((playerId) => playerId !== dealerId), dealerId]
        : seatOrder;
}

export function poolDrawAction<T extends HasPayload>(actions: T[], poolSize: number | undefined): T | undefined {
    if (poolSize === 0) return undefined;
    return actionsOfType(actions, ActionType.Draw)[0];
}

// Ask payload: [Ask, fromOrder, toOrder, rank]
export function askActionsForTarget<T extends HasPayload>(
    actions: T[],
    seatOrder: string[],
    targetPlayerId: string,
    currentPlayerId: string,
): T[] {
    const askActions = actionsOfType(actions, ActionType.Ask);
    const targetSeat = seatOrder.indexOf(targetPlayerId);
    const currentSeat = seatOrder.indexOf(currentPlayerId);
    const currentOrder = askActions[0]?.payload[1];
    if (
        targetSeat < 0 ||
        currentSeat < 0 ||
        currentOrder === undefined ||
        currentOrder >= seatOrder.length
    ) return [];

    // Legal-action order is anchored to the active player, not necessarily seatOrder[0].
    const targetOrder = (targetSeat - currentSeat + currentOrder + seatOrder.length) % seatOrder.length;
    return askActions.filter((action) => action.payload[2] === targetOrder);
}

export type InstructionContext = {
    isMyTurn: boolean;
    requesterName: string; // Who asked for cards
    poolSize?: number;
};

export function describeInstruction(actions: HasPayload[], ctx: InstructionContext): string {
    if (!ctx.isMyTurn || actions.length === 0) return "";
    const has = (type: number) => actions.some((action) => action.payload[0] === type);
    const [response] = actionsOfType(actions, ActionType.Send, ActionType.SendAndTopUp);

    if (has(ActionType.Deal)) return "Deal the cards to start the game.";
    if (response) {
        const ids = responseCardIds(response.payload);
        if (ids.length === 0) {
            return `You don't have any of the cards ${ctx.requesterName} asked for. Tell them to go fish!`
        }
        const rank = (rankLabelForCardId(ids[0]) ?? "requested cards").toLowerCase();
        const afterwards = response.payload[0] == ActionType.SendAndTopUp ? " You will draw from the pool afterwards." : "";
        return `Return your ${rank} to ${ctx.requesterName} (${ids.length} ${ids.length === 1 ? "card" : "cards"}). Select them or drag each one to ${ctx.requesterName}.${afterwards}`;
    }
    if (has(ActionType.Catch)) return "A catch is available. Choose it to continue.";
    if (has(ActionType.TopUp)) return "Your hand is empty. Draw a card from the pool.";
    if (has(ActionType.Draw) && ctx.poolSize === 0) {
        return has(ActionType.EndTurn) ? "The pool is empty. End your turn." : "The pool is empty, so skip drawing.";
    }
    if (has(ActionType.Draw)) return "Go fish: draw a card from the pool.";
    if (has(ActionType.Ask)) return "Choose an opponent, then a rank to ask for.";
    if (has(ActionType.PlaceBook)) return "Place your completed book.";
    if (has(ActionType.EndTurn)) return "End your turn.";
    return "Choose an available action to continue.";
}

export type GoFishPlayerView = {
    order: number;
    handSize: number;
    books: number[];
};

export type GoFishView = {
    self: GoFishPlayerView;
    hand: number[];
    players: GoFishPlayerView[];
    turnNumber: number;
    poolSize: number;
    recentAction: Uint8Array;
};

function readPlayerView(bytes: Uint8Array, offset: number): GoFishPlayerView {
    const bookMask = (bytes[offset + 2] << 8) | bytes[offset + 3];
    const books = ranks.flatMap((_, index) => (bookMask & (1 << index)) !== 0 ? [index + 1] : []);

    return {
        order: bytes[offset],
        handSize: bytes[offset + 1],
        books,
    };
}

export function decodeGoFishView(bytes: Uint8Array): GoFishView | null {
    if (bytes.length < 7) return null;

    const self = readPlayerView(bytes, 0);
    let offset = 4;
    if (bytes.length < offset + self.handSize + 1) return null;

    const hand = Array.from(bytes.slice(offset, offset + self.handSize));
    if (hand.some((id) => id < 1 || id > 52)) return null;
    offset += self.handSize;

    const playerCount = bytes[offset];
    offset += 1;
    if (playerCount < 1 || playerCount > 6 || bytes.length < offset + playerCount * 4 + 2) return null;

    const players: GoFishPlayerView[] = [];
    for (let index = 0; index < playerCount; index += 1) {
        players.push(readPlayerView(bytes, offset));
        offset += 4;
    }

    const turnNumber = bytes[offset];
    const poolSize = bytes[offset + 1];
    offset += 2;

    return {
        self,
        hand: sortCardIdsByRank(hand),
        players,
        turnNumber,
        poolSize,
        recentAction: bytes.slice(offset),
    };
}

export function responseCardIds(payload: Uint8Array): number[] {
    if (payload[0] === 2) return Array.from(payload.slice(4, 4 + payload[3]));
    if (payload[0] === 3) return Array.from(payload.slice(5, 5 + payload[4]));
    return [];
}

export function cardForId(id: number) {
    if (id < 1 || id > 52) return undefined;
    return cards.get(`${ranks[(id - 1) % 13]} of ${suits[Math.floor((id - 1) / 13)]}`);
}

export function sortCardIdsByRank(cardIds: number[]): number[] {
    return [...cardIds].sort((first, second) =>
        ((first - 1) % 13) - ((second - 1) % 13) || first - second);
}

export function rankLabelForCardId(id: number): string | undefined {
    return id >= 1 && id <= 52 ? rankLabels[(id - 1) % 13] : undefined;
}

export type RecentActionInfo = {
    text: string;
    cardIds: number[];
    kind: "transfer" | "catch" | "draw" | "action";
};

export function describeRecentAction(
    payload: Uint8Array,
    playerOrder: string[],
    players: { playerId: string; displayName: string }[],
): RecentActionInfo | null {
    if (!payload.length) return null;

    const playerName = (order: number) => {
        const playerId = playerOrder[order];
        return players.find((player) => player.playerId === playerId)?.displayName ?? "A player";
    };

    switch (payload[0]) {
        case 1:
            if (payload.length < 4 || payload[3] < 1 || payload[3] > 13) return null;
            return {
                text: `${playerName(payload[1])} asked ${playerName(payload[2])} for ${rankLabels[payload[3] - 1]}.`,
                cardIds: [],
                kind: "action",
            };
        case 2: {
            const count = payload[3] ?? 0;
            const cardIds = Array.from(payload.slice(4, 4 + count));
            if (cardIds.length !== count) return null;
            // payload[1] is the player who asked, payload[2] the player who answered
            const asker = playerName(payload[1]);
            const responder = playerName(payload[2]);
            if (count === 0) {
                return { text: `${responder} told ${asker} to go fish!`, cardIds: [], kind: "draw" };
            }
            return {
                text: `${responder} sent ${count} ${count === 1 ? "card" : "cards"} to ${asker}.`,
                cardIds,
                kind: "transfer",
            };
        }
        case 3: {
            const count = payload[4] ?? 0;
            const cardIds = Array.from(payload.slice(5, 5 + count));
            if (cardIds.length !== count) return null;
            const asker = playerName(payload[1]);
            const responder = playerName(payload[2]);
            return {
                text: `${responder} sent ${count} ${count === 1 ? "card" : "cards"} to ${asker} and drew from the pool.`,
                cardIds,
                kind: "transfer",
            };
        }
        case 4:
            if (payload.length < 3 || payload[2] < 1 || payload[2] > 13) return null;
            return {
                text: `${playerName(payload[1])} completed a ${rankLabels[payload[2] - 1]} book!`,
                cardIds: [],
                kind: "action",
            };
        case 5:
            return { text: `${playerName(payload[1])} drew a card from the pool.`, cardIds: [], kind: "draw" };
        case 6:
            return { text: `${playerName(payload[1])} ran out of cards and drew from the pool.`, cardIds: [], kind: "draw" };
        case 8:
            return { text: "The cards have been dealt!", cardIds: [], kind: "action" };
        case 9:
            return { text: "A catch was made!", cardIds: [], kind: "catch" };
        default:
            return null;
    }
}
