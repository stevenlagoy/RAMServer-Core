import { describe, expect, it } from "vitest";
import { describeConnectionFailure, parseServerAddress } from "./transport";

describe("parseServerAddress", () => {
    it("accepts local host and port", () => {
        expect(parseServerAddress("127.0.0.1:8080")).toEqual({
            kind: "tcp",
            host: "127.0.0.1",
            port: 8080,
        });
    });

    it("uses the default port for localhost", () => {
        expect(parseServerAddress("localhost")).toEqual({
            kind: "tcp",
            host: "localhost",
            port: 8080,
        });
    });

    it("accepts a custom port for another local address", () => {
        expect(parseServerAddress("localhost:9090")).toEqual({
            kind: "tcp",
            host: "localhost",
            port: 9090,
        });
    });

    it("accepts hosted WebSocket URLs", () => {
        expect(parseServerAddress("wss://example.com/connect")).toEqual({
            kind: "websocket",
            url: "wss://example.com/connect",
        });
    });

    it("converts http addresses to WebSocket addresses", () => {
        expect(parseServerAddress("https://example.com/connect")).toEqual({
            kind: "websocket",
            url: "wss://example.com/connect",
        });
    });
});

describe("describeConnectionFailure", () => {
    it("explains how to enable local WebSocket mode", () => {
        expect(describeConnectionFailure({ kind: "tcp", host: "127.0.0.1", port: 8080 }))
            .toContain("PORT=8080");
    });
});
