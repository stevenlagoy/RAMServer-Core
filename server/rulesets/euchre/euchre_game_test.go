package euchre

import (
	"encoding/json"
	"errors"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

var ids = []string{"p0", "p1", "p2", "p3"}

func roster() ([]string, map[string]game.Role) {
	order := append(slices.Clone(ids), "watcher")
	roles := map[string]game.Role{"watcher": game.RoleSpectator}
	for _, id := range ids {
		roles[id] = game.RolePlayer
	}
	return order, roles
}

// What the server does: check the game is registered as a game.Game and start a match.
func newMatch(t *testing.T, seed int64) (game.Game, game.GameState) {
	t.Helper()
	var g game.Game = New()
	order, roles := roster()
	ready := map[string]bool{"p0": true, "p1": true, "p2": true, "p3": true}
	if !g.ReadyToStart(roles, ready) {
		t.Fatal("four ready players should start")
	}
	return g, g.NewStateWithSeed(order, roles, seed)
}

type view struct {
	Game   string `json:"game"`
	You    int    `json:"you"`
	Dealer int    `json:"dealer"`
	Phase  string `json:"phase"`
	Active []int  `json:"active"`
	Scores []int  `json:"scores"`
	Zones  []struct {
		Name   string    `json:"name"`
		Owners []int     `json:"owners"`
		Size   *int      `json:"size"`
		Cards  *[]string `json:"cards"`
	} `json:"zones"`
	Vars    map[string]any `json:"vars"`
	Over    bool           `json:"over"`
	Winners []int          `json:"winners"`
	Reason  string         `json:"reason"`
}

func viewOf(t *testing.T, g game.Game, st game.GameState, member string) view {
	t.Helper()
	var v view
	if err := json.Unmarshal(g.ViewFor(st, member), &v); err != nil {
		t.Fatalf("view for %s is not JSON: %v", member, err)
	}
	return v
}

func act(t *testing.T, g game.Game, st game.GameState, who, payload string) game.GameState {
	t.Helper()
	a := game.Action{ActorID: who, Payload: []byte(payload)}
	if err := g.Validate(st, a); err != nil {
		t.Fatalf("%s %q: %v", who, payload, err)
	}
	return g.Apply(st, a)
}

func TestTheDealerDealsAndHandsAreHidden(t *testing.T) {
	g, st := newMatch(t, 7) // seed 7 makes seat 3 the dealer
	if got := g.ActiveTurn(st); !slices.Equal(got, []string{"p3"}) {
		t.Fatalf("the dealer acts first: %v", got)
	}
	specs := g.LegalActions(st, "p3")
	if len(specs) != 2 || string(specs[0].Payload) != "deal" || specs[0].Description != "Deal the cards" || string(specs[1].Payload) != "resign" {
		t.Fatalf("dealer's actions: %+v", specs)
	}
	if got := g.LegalActions(st, "p0"); len(got) != 1 || string(got[0].Payload) != "resign" {
		t.Fatalf("others may only resign: %+v", got)
	}

	st = act(t, g, st, "p3", "Deal the cards") // the plain-English description works as a payload
	for _, id := range ids {
		v := viewOf(t, g, st, id)
		seat := int(id[1] - '0')
		for _, z := range v.Zones {
			switch {
			case z.Name == "hand" && z.Owners[0] == seat:
				if z.Cards == nil || len(*z.Cards) != 5 {
					t.Errorf("%s should see their five cards: %+v", id, z)
				}
			case z.Name == "hand":
				if z.Cards != nil || z.Size == nil || *z.Size != 5 {
					t.Errorf("%s should see only the size of another hand: %+v", id, z)
				}
			case z.Name == "kitty" || z.Name == "stock":
				if z.Cards != nil || z.Size != nil {
					t.Errorf("%s must not see the %s: %+v", id, z.Name, z)
				}
			}
		}
	}
	w := viewOf(t, g, st, "watcher")
	for _, z := range w.Zones {
		if z.Name == "hand" && z.Cards != nil {
			t.Errorf("a spectator must not see a hand: %+v", z)
		}
	}
	if w.You != -1 || w.Phase != "choose trump" || !slices.Equal(w.Active, []int{0}) {
		t.Errorf("spectator view: %+v", w)
	}
}

func TestActionsReadWriteAndErrors(t *testing.T) {
	g, st := newMatch(t, 7)
	st = act(t, g, st, "p3", "deal")
	specs := g.LegalActions(st, "p0")
	if len(specs) != 5 || specs[1].Description != "Declare hearts as trump" || string(specs[1].Payload) != "declare 1" {
		t.Fatalf("trump choices: %+v", specs)
	}
	bad := game.Action{ActorID: "p0", Payload: []byte("banana")}
	if err := g.Validate(st, bad); !errors.Is(err, game.ErrMalformedAction) {
		t.Errorf("garbage: %v", err)
	}
	if err := g.Validate(st, game.Action{ActorID: "p0", Payload: []byte("play QS")}); !errors.Is(err, game.ErrIllegalAction) {
		t.Errorf("a well-formed action that is not legal: %v", err)
	}
	if err := g.Validate(st, game.Action{ActorID: "watcher", Payload: []byte("resign")}); !errors.Is(err, game.ErrIllegalAction) {
		t.Errorf("spectators cannot act: %v", err)
	}
	st = act(t, g, st, "p0", "DECLARE hearts as TRUMP") // short form and description both ignore case
	v := viewOf(t, g, st, "p1")
	if v.Vars["trump"] != "hearts" || v.Vars["maker"] != float64(0) || v.Phase != "trick-taking" {
		t.Errorf("public state after declaring: %+v", v)
	}
	if ann := g.(game.Annotator).Annotations(st, "p1"); ann["last_action"] != "seat 0: declare 1" || ann["phase"] != "trick-taking" {
		t.Errorf("annotations: %v", ann)
	}
}

func TestResignOutOfTurn(t *testing.T) {
	g, st := newMatch(t, 7)
	ootg := g.(game.OutOfTurnActions)
	if !ootg.AllowsOutOfTurn(st, game.Action{ActorID: "p1", Payload: []byte("resign")}) {
		t.Fatal("resigning is allowed out of turn")
	}
	if ootg.AllowsOutOfTurn(st, game.Action{ActorID: "p1", Payload: []byte("deal")}) {
		t.Fatal("dealing is not")
	}
	st = act(t, g, st, "p1", "resign")
	res, done := g.Outcome(st)
	if !done || res.TerminationReason() != "RESIGNATION" {
		t.Fatalf("outcome %v %v", res, done)
	}
	if w := res.GetWinnerIDs(); !slices.Equal(w, []string{"p0", "p2"}) { // p1's partner is p3
		t.Errorf("winners %v", w)
	}
	if got := g.LegalActions(st, "p0"); len(got) != 0 {
		t.Errorf("no actions after the match: %+v", got)
	}
	if v := viewOf(t, g, st, "p0"); !v.Over || v.Reason != "RESIGNATION" || !slices.Equal(v.Winners, []int{0}) {
		t.Errorf("final view: %+v", v)
	}
}

func TestLeaving(t *testing.T) {
	g, st := newMatch(t, 7)
	lh := g.(game.LeaveHandler)
	if lh.OnMemberLeave(st, "watcher") != st {
		t.Error("a spectator leaving changes nothing")
	}
	after := lh.OnMemberLeave(st, "p2")
	res, done := g.Outcome(after)
	if !done || res.TerminationReason() != "PLAYER_LEFT" {
		t.Fatalf("outcome %v %v", res, done)
	}
	if slices.Contains(res.GetWinnerIDs(), "p2") {
		t.Error("the player who left cannot win")
	}
	if _, done := g.Outcome(st); done {
		t.Error("OnMemberLeave must not change the state it was given")
	}
}

func TestRandomMatchesThroughTheInterface(t *testing.T) {
	for seed := int64(0); seed < 15; seed++ {
		g, st := newMatch(t, seed)
		rng := rand.New(rand.NewSource(seed))
		for steps := 0; ; steps++ {
			if steps > 5000 {
				t.Fatal("match did not end")
			}
			if _, done := g.Outcome(st); done {
				break
			}
			active := g.ActiveTurn(st)
			if active == nil || len(active) == 0 {
				t.Fatal("ActiveTurn must name someone while the match runs")
			}
			who := active[rng.Intn(len(active))]
			var specs []game.ActionSpec
			for _, sp := range g.LegalActions(st, who) {
				if string(sp.Payload) != "resign" {
					specs = append(specs, sp)
				}
			}
			sp := specs[rng.Intn(len(specs))]
			payload := sp.Payload
			if rng.Intn(2) == 0 { // sometimes drive it with the description instead
				payload = []byte(strings.ToUpper(sp.Description))
			}
			a := game.Action{ActorID: who, Payload: payload}
			if err := g.Validate(st, a); err != nil {
				t.Fatalf("seed %d: %q (%s) rejected: %v", seed, payload, sp.Description, err)
			}
			before := string(g.ViewFor(st, "p0"))
			st = g.Apply(st, a)
			_ = before
		}
		res, _ := g.Outcome(st)
		if len(res.GetWinnerIDs()) != 2 || res.TerminationReason() != "MATCH_COMPLETE" {
			t.Fatalf("seed %d: %v", seed, res)
		}
	}
}

func TestApplyDoesNotChangeItsInput(t *testing.T) {
	g, st := newMatch(t, 7)
	before := string(g.ViewFor(st, "p0"))
	g.Apply(st, game.Action{ActorID: "p3", Payload: []byte("deal")})
	if string(g.ViewFor(st, "p0")) != before {
		t.Error("Apply changed the state it was given")
	}
}
