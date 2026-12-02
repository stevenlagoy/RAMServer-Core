export const rankLabels = [
    "Aces", "Twos", "Threes", "Fours", "Fives", "Sixes", "Sevens",
    "Eights", "Nines", "Tens", "Jacks", "Queens", "Kings",
];

export const rankSymbols = ["A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"];

export function encodeAsk(fromOrder: number, toOrder: number, rank: number): Uint8Array {
    return new Uint8Array([1, fromOrder, toOrder, rank]);
}

export function encodeSend(fromOrder: number, toOrder: number, cardIds: number[]): Uint8Array {
    return new Uint8Array([2, fromOrder, toOrder, cardIds.length, ...cardIds]);
}

export function encodeSendAndTopUp(fromOrder: number, toOrder: number, drawnCard: number, cardIds: number[]): Uint8Array {
    return new Uint8Array([3, fromOrder, toOrder, drawnCard, cardIds.length, ...cardIds]);
}

export function encodePlaceBook(playerOrder: number, rank: number): Uint8Array {
    return new Uint8Array([4, playerOrder, rank]);
}

export function encodeDraw(playerOrder: number, cardId: number): Uint8Array {
    return new Uint8Array([5, playerOrder, cardId]);
}

export function encodeTopUp(playerOrder: number, cardId: number): Uint8Array {
    return new Uint8Array([6, playerOrder, cardId]);
}

export function encodeEndTurn(fromOrder: number, toOrder: number, turnNumber: number): Uint8Array {
    return new Uint8Array([7, fromOrder, toOrder, turnNumber]);
}

export function encodeDeal(dealerOrder: number, firstPlayerOrder: number): Uint8Array {
    return new Uint8Array([8, dealerOrder, firstPlayerOrder]);
}