import { cards } from "@data/cards";

const ranks = ["Ace", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Jack", "Queen", "King"];
const suits = ["Spades", "Hearts", "Diamonds", "Clubs"];

export function responseCardIds(payload: Uint8Array): number[] {
    if (payload[0] === 2) return Array.from(payload.slice(4, 4 + payload[3]));
    if (payload[0] === 3) return Array.from(payload.slice(5, 5 + payload[4]));
    return [];
}

export function cardForId(id: number) {
    if (id < 1 || id > 52) return undefined;
    return cards.get(`${ranks[(id - 1) % 13]} of ${suits[Math.floor((id - 1) / 13)]}`);
}
