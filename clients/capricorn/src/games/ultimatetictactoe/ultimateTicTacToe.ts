import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";

export type UltimateTicTacToeMark = "X" | "O";
export type UltimateTicTacToeStatus = UltimateTicTacToeMark | "x" | "o" | "D" | "-";
export type UltimateTicTacToeCell = UltimateTicTacToeMark | null;
export type UltimateTicTacToeLocalStatus = UltimateTicTacToeMark | "D" | ".";

export type UltimateTicTacToePosition = {
    boards: UltimateTicTacToeCell[][];
    localStatus: UltimateTicTacToeLocalStatus[];
    nextBoard: number | null;
    status: UltimateTicTacToeStatus;
    playerMark: UltimateTicTacToeMark | "S";
};

export type UltimateTicTacToeActions = {
    moves: Map<number, Map<number, Uint8Array>>;
    resign: Uint8Array | null;
};

export function decodeUltimateTicTacToeView(view: Uint8Array): UltimateTicTacToePosition | null {
    if (view.length !== 93) return null;

    const encoded = new TextDecoder().decode(view);
    if (!/^[XO.]{81}[XOD.]{9}[0-8.][XOxoD-][XOS]$/.test(encoded)) return null;

    const cells = Array.from(encoded.slice(0, 81), (cell) => cell === "." ? null : cell as UltimateTicTacToeMark);
    const nextBoardByte = encoded[90];

    return {
        boards: Array.from({ length: 9 }, (_, board) => cells.slice(board * 9, board * 9 + 9)),
        localStatus: Array.from(encoded.slice(81, 90), (status) => status as UltimateTicTacToeLocalStatus),
        nextBoard: nextBoardByte === "." ? null : Number(nextBoardByte),
        status: encoded[91] as UltimateTicTacToeStatus,
        playerMark: encoded[92] as UltimateTicTacToeMark | "S",
    };
}

export function parseUltimateTicTacToeActions(actions: readonly LegalActionSpec[]): UltimateTicTacToeActions {
    const moves = new Map<number, Map<number, Uint8Array>>();
    let resign: Uint8Array | null = null;

    for (const action of actions) {
        const payload = action.payload;
        if (
            payload.length === 2 &&
            payload[0] >= 48 && payload[0] <= 56 &&
            payload[1] >= 48 && payload[1] <= 56
        ) {
            const board = payload[0] - 48;
            const cell = payload[1] - 48;
            const boardMoves = moves.get(board) ?? new Map<number, Uint8Array>();
            boardMoves.set(cell, payload);
            moves.set(board, boardMoves);
        } else if (
            payload.length === 6 &&
            payload[0] === 114 && payload[1] === 101 && payload[2] === 115 &&
            payload[3] === 105 && payload[4] === 103 && payload[5] === 110
        ) {
            resign = payload;
        }
    }

    return { moves, resign };
}

export function parseUltimateWinningLine(value: string | undefined): number[] {
    if (!value) return [];

    const boards = value.split(",").map(Number);
    return boards.length === 3 && boards.every((board) => Number.isInteger(board) && board >= 0 && board < 9) && new Set(boards).size === 3
        ? boards
        : [];
}