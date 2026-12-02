import { useRef } from "react";

export function useArrivedCards(hand: number[] | undefined, version: number): Set<number> {
    const last = useRef({ version, hand: hand ?? [], arrived: new Set<number>() });
    if (last.current.version !== version) {
        const previous = new Set(last.current.hand);
        const dealt = last.current.hand.length === 0;
        last.current = {
            version,
            hand: hand ?? [],
            arrived: dealt ? new Set() : new Set((hand ?? []).filter((id) => !previous.has(id))),
        };
    }
    return last.current.arrived;
}