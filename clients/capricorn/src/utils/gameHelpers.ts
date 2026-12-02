import { cards } from "@data/cards";

const ranks = ["Ace", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Jack", "Queen", "King"];
const suits = ["Spades", "Hearts", "Diamonds", "Clubs"];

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
        hand,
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
