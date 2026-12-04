import type { LegalActionSpec } from "../../protocol/gen/ramserver/v1/ramserver_pb";

export type ChessColor = "w" | "b";
export type ChessPieceType = "king" | "queen" | "rook" | "bishop" | "knight" | "pawn";

export type ChessPiece = {
    color: ChessColor;
    type: ChessPieceType;
};

export type ChessPosition = {
    pieces: Record<string, ChessPiece>;
    activeColor: ChessColor;
    halfmove: number;
    fullmove: number;
};

export type ChessMoveAction = {
    uci: string;
    from: string;
    to: string;
    promotion?: "q" | "r" | "b" | "n";
    payload: Uint8Array;
    description: string;
};

const pieceTypes: Record<string, ChessPieceType> = {
    k: "king",
    q: "queen",
    r: "rook",
    b: "bishop",
    n: "knight",
    p: "pawn",
};

export function decodeChessPosition(view: Uint8Array): ChessPosition | null {
    const fields = new TextDecoder().decode(view).trim().split(/\s+/);
    if (fields.length !== 6) return null;

    const [placement, activeColor, , , halfmoveText, fullmoveText] = fields;
    if (activeColor !== "w" && activeColor !== "b") return null;

    const ranks = placement.split("/");
    if (ranks.length !== 8) return null;

    const pieces: Record<string, ChessPiece> = {};
    for (let rankIndex = 0; rankIndex < ranks.length; rankIndex++) {
        let fileIndex = 0;
        for (const symbol of ranks[rankIndex]) {
            if (/^[1-8]$/.test(symbol)) {
                fileIndex += Number(symbol);
                continue;
            }

            const type = pieceTypes[symbol.toLowerCase()];
            if (!type || fileIndex >= 8) return null;
            pieces[`${"abcdefgh"[fileIndex]}${8 - rankIndex}`] = {
                color: symbol === symbol.toUpperCase() ? "w" : "b",
                type,
            };
            fileIndex++;
        }
        if (fileIndex !== 8) return null;
    }

    const halfmove = Number(halfmoveText);
    const fullmove = Number(fullmoveText);
    if (!Number.isInteger(halfmove) || halfmove < 0 || !Number.isInteger(fullmove) || fullmove < 1) return null;

    return { pieces, activeColor, halfmove, fullmove };
}

export function parseChessMoveActions(actions: readonly LegalActionSpec[]): ChessMoveAction[] {
    return actions.flatMap((action) => {
        const payloadText = new TextDecoder().decode(action.payload);
        const uci = payloadText.endsWith("(=)") ? payloadText.slice(0, -3) : payloadText;
        const match = /^([a-h][1-8])([a-h][1-8])([qrbn])?$/.exec(uci);
        if (!match) return [];

        return [{
            uci,
            from: match[1],
            to: match[2],
            promotion: match[3] as ChessMoveAction["promotion"],
            payload: action.payload,
            description: action.description,
        }];
    });
}

export function isDrawAcceptanceAction(action: LegalActionSpec): boolean {
    return new TextDecoder().decode(action.payload) === "(=)";
}

export function encodeChessMove(action: ChessMoveAction, offerDraw: boolean): Uint8Array {
    return offerDraw ? new TextEncoder().encode(`${action.uci}(=)`) : action.payload;
}