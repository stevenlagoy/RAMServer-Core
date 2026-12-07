export const GO_FISH_GAME_ID = "gofish";
export const CHESS_GAME_ID = "chess";
export const TTT_GAME_ID = "tictactoe";
export const ULTIMATE_TTT_GAME_ID = "ultimate_tictactoe";
export const ROCK_PAPER_SCISSORS_ID = "rockpaperscissors";

export type GameDefinition = {
    id: string;
    name: string;
    description: string;
    playerCount: string;
    startRequirements: {
        minimumReadyPlayers: number;
        maximumReadyPlayers: number;
    };
    available: boolean;
};

export const gameCatalog: readonly GameDefinition[] = [
    {
        id: GO_FISH_GAME_ID,
        name: "Go Fish",
        description: "Collect books by asking opponents for cards and drawing from the pool.",
        playerCount: "2–6 players",
        startRequirements: { minimumReadyPlayers: 3, maximumReadyPlayers: 6 },
        available: true,
    },
    {
        id: CHESS_GAME_ID,
        name: "Chess",
        description: "Play a strategy game to win a longstanding classic war.",
        playerCount: "2 players",
        startRequirements: { minimumReadyPlayers: 2, maximumReadyPlayers: 2 },
        available: true,
    },
    {
        id: TTT_GAME_ID,
        name: "Tic Tac Toe",
        description: "Aim to line up your 3 symbols to take home the glory.",
        playerCount: "2 players",
        startRequirements: { minimumReadyPlayers: 2, maximumReadyPlayers: 2 },
        available: true,
    },
    {
        id: ULTIMATE_TTT_GAME_ID,
        name: "Ultimate Tic Tac Toe",
        description: "Tic tac toe, but a whole lot bigger.",
        playerCount: "2 players",
        startRequirements: { minimumReadyPlayers: 2, maximumReadyPlayers: 2 },
        available: true,
    },
    // {
    //     id: ROCK_PAPER_SCISSORS_ID,
    //     name: "Rock Paper Scissors",
    //     description: "rocks paper AND scissors.",
    //     playerCount: "2 players",
    //     startRequirements: { minimumReadyPlayers: 2, maximumReadyPlayers: 2 },
    //     available: false,
    // },
];

export function gameById(gameId: string | undefined): GameDefinition | undefined {
    return gameCatalog.find((game) => game.id === gameId);
}

export function randomAvailableGame(
    games: readonly GameDefinition[],
    random: () => number = Math.random,
): GameDefinition | undefined {
    const availableGames = games.filter((game) => game.available);
    if (availableGames.length === 0) {
        return undefined;
    }

    const index = Math.min(Math.floor(random() * availableGames.length), availableGames.length - 1);
    return availableGames[index];
}
