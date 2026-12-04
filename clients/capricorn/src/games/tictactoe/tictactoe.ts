import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";

export type TicTacToeMark = "X" | "O";
export type TicTacToeStatus = TicTacToeMark | "x" | "o" | "D" | "-";
export type TicTacToeCell = TicTacToeMark | null;

export type TicTacToePosition = {
    cells: TicTacToeCell[];
    status: TicTacToeStatus;
    playerMark: TicTacToeMark | "S";
};

export type TicTacToeActions = {
    moves: Map<number, Uint8Array>;
    resign: Uint8Array | null;
};

export function decodeTicTacToeView(view: Uint8Array): TicTacToePosition | null {
    if (view.length !== 11) return null;

    const encoded = new TextDecoder().decode(view);
    if (!/^[XO.]{9}[XOxoD-][XOS]$/.test(encoded)) return null;

    return {
        cells: Array.from(encoded.slice(0, 9), (cell) => cell === "." ? null : cell as TicTacToeMark),
        status: encoded[9] as TicTacToeStatus,
        playerMark: encoded[10] as TicTacToeMark | "S",
    };
}

export function parseTicTacToeActions(actions: readonly LegalActionSpec[]): TicTacToeActions {
    const moves = new Map<number, Uint8Array>();
    let resign: Uint8Array | null = null;

    for (const action of actions) {
        const [byte] = action.payload;
        if (action.payload.length === 1 && byte >= 48 && byte <= 56) {
            moves.set(byte - 48, action.payload);
        } else if (
            action.payload.length === 6 &&
            action.payload[0] === 114 && action.payload[1] === 101 && action.payload[2] === 115 &&
            action.payload[3] === 105 && action.payload[4] === 103 && action.payload[5] === 110
        ) {
            resign = action.payload;
        }
    }

    return { moves, resign };
}

export function parseWinningLine(value: string | undefined): number[] {
    if (!value) return [];

    const cells = value.split(",").map(Number);
    return cells.length === 3 && cells.every((cell) => Number.isInteger(cell) && cell >= 0 && cell < 9) && new Set(cells).size === 3
        ? cells
        : [];
}