import { describe, expect, it } from "vitest";
import { Player, SessionStatus, Snapshot } from "../network/connection";
import { encodeAsk, encodeSend, encodeTopUp } from "../protocol/gofish";
import { askActionsForTarget, decodeGoFishView, describeInstruction, poolDrawAction } from "./gameHelpers";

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

    it("returns the hand sorted by rank", () => {
        // hand [2, 27]: the two of spades, then the ace of diamonds
        const bytes = new Uint8Array([0, 2, 0, 0, 2, 27, 1, 0, 2, 0, 0, 1, 10]);
        expect(decodeGoFishView(bytes)?.hand).toEqual([27, 2]);
    });
});

function snapshotOf(players: Player[], order: string[]) {
    return new Snapshot("s1", "gofish", SessionStatus.IN_PROGRESS, players, "a", 1, new Uint8Array(), "a", order);
}
const player = (id: string, role = "player") => new Player(id, id, true, true, role);

describe("askActionsForTarget", () => {
    const ids = ["a", "b", "c", "d"];
    // Asks from seat 0 to each other seat, for ranks 3 and 9
    const legal = [1, 2, 3].flatMap((to) => [3, 9].map((rank) => ({ payload: encodeAsk(0, to, rank) })));

    it.each(["b", "c", "d"])("sends the request to %s", (target) => {
        const snapshot = snapshotOf(ids.map((id) => player(id)), ids);
        const actions = askActionsForTarget(legal, snapshot.seatOrder, target, "a");
        expect(actions).toHaveLength(2);
        for (const action of actions) {
            expect(snapshot.seatOrder[action.payload[2]]).toBe(target);
        }
    });

    it("maps the selected seat relative to the acting player's legal-action order", () => {
        const actions = askActionsForTarget(legal, ids, "d", "c");
        expect(actions).toHaveLength(2);
        expect(actions.every((action) => action.payload[2] === 1)).toBe(true);
    });

    it("ignores spectators when mapping seats", () => {
        const snapshot = snapshotOf([player("s", "spectator"), ...ids.map((id) => player(id))], ["s", ...ids]);
        expect(snapshot.seatOrder).toEqual(ids);
        expect(askActionsForTarget(legal, snapshot.seatOrder, "d", "a")).toHaveLength(2);
    });
});

describe("describeInstruction", () => {
    const ctx = { isMyTurn: true, requesterName: "Maya" };

    it("covers catch, top-up, and responses", () => {
        expect(describeInstruction([{ payload: new Uint8Array([9]) }], ctx)).toContain("catch");
        expect(describeInstruction([{ payload: encodeTopUp(0, 5) }], ctx)).toContain("pool");
        // cards 7 and 20 are both sevens
        expect(describeInstruction([{ payload: encodeSend(1, 0, [7, 20]) }], ctx))
            .toBe("Return your sevens to Maya (2 cards). Select them or drag each one to Maya.");
    });

    it("is empty when it is not our turn or nothing is legal", () => {
        expect(describeInstruction([], ctx)).toBe("");
        expect(describeInstruction([{ payload: new Uint8Array([9]) }], { ...ctx, isMyTurn: false })).toBe("");
    });

    it("tells the responder to say go fish when they hold none of the requested rank", () => {
        expect(describeInstruction([{ payload: encodeSend(1, 0, []) }], ctx))
            .toBe("You don't have any of the cards Maya asked for. Tell them to go fish!");
    });

    it("skips drawing when the pool is empty and directs the player to end their turn", () => {
        expect(describeInstruction([
            { payload: new Uint8Array([5]) },
            { payload: new Uint8Array([7]) },
        ], { ...ctx, poolSize: 0 })).toBe("The pool is empty. End your turn.");
    });
});

describe("poolDrawAction", () => {
    const drawAction = { payload: new Uint8Array([5]) };

    it("returns the draw action while cards remain in the pool", () => {
        expect(poolDrawAction([drawAction], 1)).toBe(drawAction);
    });

    it("does not return a draw action when the pool is empty", () => {
        expect(poolDrawAction([drawAction], 0)).toBeUndefined();
    });
});