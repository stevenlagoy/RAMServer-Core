import { describe, expect, it } from "vitest";
import { decodeGoFishView } from "./gameHelpers";

describe("decodeGoFishView", () => {
    it("decodes the private hand, books, public hands, turn, and pool", () => {
        const bytes = new Uint8Array([
            2, 2, 0, 1, 1, 14,
            3,
            0, 5, 0, 0,
            1, 7, 0, 2,
            2, 2, 0, 1,
            2, 36,
        ]);

        expect(decodeGoFishView(bytes)).toEqual({
            self: { order: 2, handSize: 2, books: [1] },
            hand: [1, 14],
            players: [
                { order: 0, handSize: 5, books: [] },
                { order: 1, handSize: 7, books: [2] },
                { order: 2, handSize: 2, books: [1] },
            ],
            turnNumber: 2,
            poolSize: 36,
            recentAction: new Uint8Array(),
        });
    });

    it("returns null for incomplete or invalid private hand data", () => {
        expect(decodeGoFishView(new Uint8Array([0, 2, 0, 0]))).toBeNull();
        expect(decodeGoFishView(new Uint8Array([0, 1, 0, 0, 53]))).toBeNull();
    });
});
