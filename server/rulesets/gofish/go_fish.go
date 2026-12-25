package gofish

import (
	"bytes"
	"fmt"
	"math/rand"
	"slices"
	"strconv"
	"strings"

	"github.com/stevenlagoy/ramserver-core/server/game"
)

const Name = "go fish"

type Game struct{}

var _ game.Game = (*Game)(nil) // Compile-time check that Go Fish implements Game
var _ game.Annotator = (*Game)(nil)
var _ game.LeaveHandler = (*Game)(nil)

const RoleDealer = "Dealer"

func (g *Game) Roles() []game.RoleSpec {
	return []game.RoleSpec{
		{Name: game.RolePlayer, Min: 2, Max: 5},
		{Name: RoleDealer, Min: 1, Max: 1},         // Dealers act like players most of the time
		{Name: game.RoleSpectator, Min: 0, Max: 0}, // Optional, Unlimited
	}
}

func (g *Game) OwnerRole() game.Role {
	return RoleDealer
}

func (g *Game) Annotations(s game.GameState, memberID string) map[string]string {
	state := s.(State)
	view := state.viewFor(memberID)
	hand := make([]string, 0, len(view.self.hand))
	for _, card := range view.self.hand {
		hand = append(hand, card.String())
	}
	if len(hand) == 0 {
		hand = append(hand, "none")
	}
	books := make([]string, 0, len(view.self.books))
	for _, book := range view.self.books {
		books = append(books, book.rank.symbol)
	}
	if len(books) == 0 {
		books = append(books, "none")
	}
	annotations := map[string]string{
		"hand":      strings.Join(hand, ","),
		"books":     strings.Join(books, ","),
		"pool_size": strconv.Itoa(view.poolSize),
		"turn":      strconv.Itoa(view.turnNumber),
	}
	for i, player := range view.players {
		prefix := fmt.Sprintf("player_%d_", i+1)
		annotations[prefix+"hand_size"] = strconv.Itoa(player.handSize)
		playerBooks := make([]string, 0, len(player.books))
		for _, book := range player.books {
			playerBooks = append(playerBooks, book.rank.symbol)
		}
		if len(playerBooks) == 0 {
			playerBooks = append(playerBooks, "none")
		}
		annotations[prefix+"books"] = strings.Join(playerBooks, ",")
	}
	return annotations
}

func (g *Game) NewState(order []string, roles map[string]game.Role) game.GameState {
	players := make([]Player, 0, len(order))
	nextOrder := 0
	for _, id := range order {
		if roles[id] != game.RoleSpectator && roles[id] != RoleDealer {
			players = append(players, Player{PlayerOutsideView{id, 0, []Book{}, nextOrder}, []*Card{}})
			nextOrder++
		}
	}
	for _, id := range order {
		if roles[id] == RoleDealer {
			players = append(players, Player{PlayerOutsideView{id, 0, []Book{}, nextOrder}, []*Card{}})
			nextOrder++
		}
	}
	if len(players) < 3 || len(players) > 6 {
		panic(fmt.Sprintf("gofish: NewState needs 2 to 5 players and one dealer, got %d participants", len(players)))
	}
	cards := makeCards()
	return State{
		players,
		0,
		cards,
		nil,
	}
}

func (g *Game) NewStateWithSeed(order []string, roles map[string]game.Role, seed int64) game.GameState {
	state := g.NewState(order, roles).(State)
	rand.New(rand.NewSource(seed)).Shuffle(len(state.cards), func(i, j int) {
		state.cards[i], state.cards[j] = state.cards[j], state.cards[i]
	})
	return state
}

func (g *Game) Validate(s game.GameState, a game.Action) error {
	state := s.(State)
	normalized, err := state.decodeClientAction(a.ActorID, a.Payload)
	if err != nil {
		return err
	}
	for _, legal := range g.LegalActions(state, a.ActorID) {
		if bytes.Equal(legal.Payload, normalized.Encode()) {
			return nil
		}
	}
	return fmt.Errorf("could not validate an action")
}

func (g *Game) Apply(s game.GameState, a game.Action) game.GameState {
	state := s.(State)
	decoded, err := state.decodeClientAction(a.ActorID, a.Payload)
	if err != nil {
		return state
	}
	next := state.clone()
	decoded = next.bindAction(decoded)
	switch action := decoded.(type) {
	case CardRequest:
		next.recentAction = action
	case DealCards:
		next.deal()
		next.recentAction = action
	case CardResponse:
		next.transfer(action.from, action.to, action.cards)
		next.recentAction = action
	case CardResponseAndTopUp:
		next.transfer(action.CardResponse.from, action.CardResponse.to, action.cards)
		next.draw(action.TopUpFromPool.from, action.card)
		next.recentAction = action
	case DrawFromPool:
		next.draw(action.from, action.card)
		next.recentAction = action
	case MakeCatchFromPool:
		next.draw(action.from, action.card)
		next.recentAction = action
	case TopUpFromPool:
		next.draw(action.from, action.card)
		next.recentAction = action
	case PlaceBook:
		action.from.hand = slices.DeleteFunc(
			action.from.hand,
			func(c *Card) bool {
				return c.Rank == action.rank
			},
		)
		action.from.handSize = len(action.from.hand)
		action.from.books = append(action.from.books, Book{action.rank, action.from.PlayerOutsideView})
		next.recentAction = action
	case EndTurn:
		next.turnNumber++
		next.recentAction = action
	}
	return next
}

func (s State) decodeClientAction(actorID string, payload []byte) (Action, error) {
	decoded, consumed, err := DecodeAction(payload)
	if err == nil && consumed == len(payload) {
		return decoded, nil
	}
	return ParseTextAction(s, actorID, payload)
}

func (s State) clone() State {
	cloned := State{
		turnNumber:   s.turnNumber,
		recentAction: nil, // Rebind this separately; see below.
		players:      make([]Player, len(s.players)),
		cards:        make([]Card, len(s.cards)),
	}

	// Copy players without their pointer-bearing hand fields.
	playerMap := make(map[*Player]*Player, len(s.players))
	for i := range s.players {
		cloned.players[i] = s.players[i]
		cloned.players[i].hand = nil
		cloned.players[i].books = append([]Book(nil), s.players[i].books...)
		playerMap[&s.players[i]] = &cloned.players[i]
	}

	// Copy cards and remember each old card's corresponding new card.
	cardMap := make(map[*Card]*Card, len(s.cards))
	for i := range s.cards {
		cloned.cards[i] = s.cards[i]
		cardMap[&s.cards[i]] = &cloned.cards[i]
	}

	// Rebuild card ownership pointers.
	for i := range cloned.cards {
		oldHolder := s.cards[i].Holder
		if oldHolder == nil || oldHolder == departedHolder {
			continue
		}
		mapped, ok := playerMap[oldHolder]
		if !ok {
			panic("Go Fish: card holder is outside the state")
		}
		cloned.cards[i].Holder = mapped
	}

	// Rebuild each player's hand using pointers into cloned.cards.
	for i := range s.players {
		for _, oldCard := range s.players[i].hand {
			newCard, ok := cardMap[oldCard]
			if !ok {
				panic("Go Fish: player hand references a card outside the deck")
			}
			cloned.players[i].hand = append(cloned.players[i].hand, newCard)
		}
	}

	var err error
	cloned.recentAction, err = cloned.rebindAction(s.recentAction, playerMap, cardMap)
	if err != nil {
		panic(fmt.Sprintf("Go Fish: failed to clone recent action: %v", err))
	}

	return cloned
}

func (s State) bindAction(action Action) Action {
	player := func(order int) *Player {
		for i := range s.players {
			if s.players[i].order == order {
				return &s.players[i]
			}
		}
		return &Player{PlayerOutsideView: PlayerOutsideView{order: order}}
	}
	switch a := action.(type) {
	case CardRequest:
		a.from, a.to = player(a.from.order), player(a.to.order)
		return a
	case CardResponse:
		a.from, a.to = player(a.from.order), player(a.to.order)
		return a
	case CardResponseAndTopUp:
		a.CardResponse.from, a.CardResponse.to = player(a.CardResponse.from.order), player(a.CardResponse.to.order)
		a.TopUpFromPool.from = a.CardResponse.from
		return a
	case PlaceBook:
		a.from = player(a.from.order)
		return a
	case DrawFromPool:
		a.from = player(a.from.order)
		return a
	case MakeCatchFromPool:
		a.from = player(a.from.order)
		return a
	case TopUpFromPool:
		a.from = player(a.from.order)
		return a
	case EndTurn:
		a.from, a.to = player(a.from.order), player(a.to.order)
		return a
	case DealCards:
		a.dealer, a.first = player(a.dealer.order), player(a.first.order)
		return a
	default:
		return action
	}
}

func (s *State) deal() {
	players := s.players
	perPlayer := 5
	if len(players) <= 4 {
		perPlayer = 7
	}
	cardIndex := 0
	for round := 0; round < perPlayer; round++ {
		for i := range players {
			card := &s.cards[cardIndex]
			card.Holder = &players[i]
			players[i].hand = append(players[i].hand, card)
			players[i].handSize = len(players[i].hand)
			cardIndex++
		}
	}
}

func (s *State) transfer(from, to *Player, requested []*Card) {
	for _, wanted := range requested {
		for i, held := range from.hand {
			if held.symbol() != wanted.symbol() {
				continue
			}
			from.hand = append(from.hand[:i], from.hand[i+1:]...)
			to.hand = append(to.hand, held)
			held.Holder = to
			break
		}
	}
	from.handSize, to.handSize = len(from.hand), len(to.hand)
}

func (s *State) draw(player *Player, wanted *Card) {
	for i := range s.cards {
		if s.cards[i].Holder == nil && s.cards[i].symbol() == wanted.symbol() {
			s.cards[i].Holder = player
			player.hand = append(player.hand, &s.cards[i])
			player.handSize = len(player.hand)
			return
		}
	}
}

func (g *Game) AllowsOutOfTurn(_ game.GameState, a game.Action) bool {
	return false // No actions are allowed out-of-turn
}

func (g *Game) ActiveTurn(s game.GameState) []string {
	state := s.(State)

	if len(state.players) == 0 {
		return []string{}
	}

	if state.recentAction == nil {
		// Before the first deal, the dealer acts first.
		if state.turnNumber == 0 {
			return []string{state.players[len(state.players)-1].id}
		}

		// After play has begun, turnNumber identifies the active player
		// when there is no more recent action.
		if current := state.CurrentTurn(); current != nil {
			return []string{current.id}
		}

		return []string{}
	}

	target := state.recentAction.To()
	if target == nil {
		return []string{}
	}

	return []string{target.id}
}

func alignTurnNumber(state *State, playerID string) {
	if len(state.players) == 0 || playerID == "" {
		return
	}

	player, exists := state.playerByID(playerID)
	if !exists {
		return
	}

	playerCount := len(state.players)
	currentOrder := state.turnNumber % playerCount
	offset := (player.order - currentOrder + playerCount) % playerCount

	state.turnNumber += offset

	// A zero turn number with no recent action represents the initial
	// dealer phase. Preserve a nonzero value when restoring a later turn.
	if state.turnNumber == 0 {
		state.turnNumber = playerCount
	}
}

func (g *Game) ReadyToStart(roster map[string]game.Role, ready map[string]bool) bool {
	players := 0
	dealers := 0
	for id, role := range roster {
		if role == game.RoleSpectator {
			continue // spectators do not block starting the game
		}
		if !ready[id] {
			return false
		}
		switch role {
		case game.RolePlayer:
			players++
		case RoleDealer:
			dealers++
		}
	}
	return players >= 2 && players <= 5 && dealers == 1
}

func (g *Game) Outcome(s game.GameState) (result game.MatchResult, complete bool) {
	state := s.(State)

	// A player wins when they are the last remaining participant
	if len(state.players) == 1 {
		books := map[*Player]int{
			&state.players[0]: 0,
		}
		score := len(state.players[0].books)
		books[&state.players[0]] = score
		return Outcome{books: books}, true
	}
	// Play continues as long as any players hold cards or there are cards in the pool
	if len(state.cardsInPool()) > 0 {
		return nil, false // Cards left to draw
	}
	for _, player := range state.players {
		if len(player.hand) > 0 {
			return nil, false // Players still hold cards
		}
	} // No players have any cards, the game is over
	// Score players by their number of books
	books := make(map[*Player]int, len(state.players))
	for i := range state.players {
		player := &state.players[i]
		books[player] = len(player.books)
	}
	return Outcome{books}, true
}

func (g *Game) ViewFor(s game.GameState, playerID string) []byte {
	return s.(State).viewFor(playerID).Encode()
}

/*
A player may:

	If they've been requested for cards:
		If they hold any cards of the requested rank:
			Send all cards of the requested rank
		If they hold no cards of the requested rank:
			Say "Go Fish"
		If they hold no cards:
			Draw a card from the pool
		Yield to the requester
	If it is their true turn and they hold no cards:
		Draw a card from the pool, and restart their own turn (may send a request)
	If it is their true turn, and they hold cards:
		Request cards of a held rank from an opponent who has cards, and yield to the requestee
		If their request has received a response with cards:
			Restart their own turn (may send another request to any opponent)
		If their request has received a "Go Fish" response:
			Draw a card from the pool; if it matches the requested rank on their turn, make a catch and ask again
		If hold 4 cards of any rank: place all complete books
		If hold no cards:
			Draw a card from the pool
		Pass to the next player in order
*/
func (g *Game) LegalActions(s game.GameState, playerID string) []game.ActionSpec {
	state := s.(State)
	if state.recentAction == nil && state.turnNumber == 0 {
		if len(state.players) == 0 {
			return []game.ActionSpec{}
		}

		dealer := state.players[len(state.players)-1]
		if dealer.id != playerID {
			return []game.ActionSpec{}
		}

		return []game.ActionSpec{{
			Payload:     (DealCards{dealer: &dealer, first: &state.players[0]}).Encode(),
			Description: "Deal cards",
		}}
	}
	player := state.CurrentTurn()
	if state.recentAction != nil {
		player = state.recentAction.To()
	}
	if player.id != playerID {
		return []game.ActionSpec{} // No actions are allowed out-of-turn
	}
	switch action := state.recentAction.(type) {
	case CardRequest: // Have been requested for cards
		// Determine if player holds any requested cards
		cards := []*Card{}
		for _, card := range player.hand {
			if card.Rank == action.rank {
				cards = append(cards, card)
			}
		}
		if len(cards) == 0 { // Do we have any requested cards?
			// Go fish!
			return []game.ActionSpec{{
				Payload: CardResponse{
					from:          player,
					to:            action.from,
					cards:         []*Card{},
					requestedRank: action.rank,
				}.Encode(),
				Description: fmt.Sprintf("Tell Player %d to Go Fish!", action.from.order+1),
			}}
		} // We have a requested card
		if len(player.hand) == len(cards) { // There would be no cards left after responding to the request
			if card := state.topOfPool(); card != nil {
				return []game.ActionSpec{{
					Payload: CardResponseAndTopUp{
						CardResponse{from: player, to: action.from, cards: cards},
						TopUpFromPool{from: player, card: card},
					}.Encode(),
					Description: fmt.Sprintf(
						"Send the requested %s to Player %d, and draw one card from the pool",
						action.rank.plural, action.from.order+1,
					),
				}}
			}
		}
		return []game.ActionSpec{{
			Payload: CardResponse{from: player, to: action.from, cards: cards}.Encode(),
			Description: fmt.Sprintf(
				"Send the requested %s to Player %d",
				action.rank.plural, action.from.order+1,
			),
		}}
	case CardResponse, CardResponseAndTopUp:
		var resp CardResponse
		switch v := action.(type) {
		case CardResponse:
			resp = v
		case CardResponseAndTopUp:
			resp = v.CardResponse
		}
		if len(resp.cards) > 0 { // The response contains cards
			// Must request cards again from another player
			if heldBooks := player.ValidHeldBooks(); len(heldBooks) > 0 {
				return []game.ActionSpec{{
					Payload: PlaceBook{
						from:         player,
						rank:         heldBooks[0],
						continueTurn: true,
					}.Encode(),
					Description: "Place a book of " + heldBooks[0].plural,
				}}
			}
			return validRequestActions(state, player)
		} else { // Go Fish!
			card := state.topOfPool()
			if card == nil {
				return []game.ActionSpec{{
					Payload:     EndTurn{player, state.NextTurn(), state.turnNumber + 1}.Encode(),
					Description: "End your turn",
				}}
			}
			if resp.requestedRank.value != 0 &&
				card.Rank == resp.requestedRank &&
				player.order == state.CurrentTurn().order {
				return []game.ActionSpec{{
					Payload:     MakeCatchFromPool{player, card}.Encode(),
					Description: "Draw a card from the pool",
				}}
			}
			return []game.ActionSpec{{
				Payload:     DrawFromPool{player, card}.Encode(),
				Description: "Draw a card from the pool",
			}}
		}
	case DrawFromPool:
		heldBooks := player.ValidHeldBooks()
		if len(heldBooks) > 0 { // Any valid held books?
			// Must place a book
			return []game.ActionSpec{{
				Payload:     PlaceBook{from: player, rank: heldBooks[0]}.Encode(),
				Description: "Place a book of " + heldBooks[0].plural,
			}}
		} // No valid held books
		// End turn
		return []game.ActionSpec{{
			Payload:     EndTurn{player, state.NextTurn(), state.turnNumber + 1}.Encode(),
			Description: "End your turn",
		}}
	case MakeCatchFromPool:
		heldBooks := player.ValidHeldBooks()
		if len(heldBooks) > 0 {
			return []game.ActionSpec{{
				Payload: PlaceBook{
					from:         player,
					rank:         heldBooks[0],
					continueTurn: true,
				}.Encode(),
				Description: "Place a book of " + heldBooks[0].plural,
			}}
		}
		if requests := validRequestActions(state, player); len(requests) > 0 {
			return requests
		}
		return []game.ActionSpec{{
			Payload:     EndTurn{player, state.NextTurn(), state.turnNumber + 1}.Encode(),
			Description: "End your turn",
		}}
	case PlaceBook:
		if len(player.hand) == 0 { // Is our hand empty?
			if card := state.topOfPool(); card != nil {
				return []game.ActionSpec{{
					Payload: TopUpFromPool{
						from:         player,
						card:         card,
						continueTurn: action.continueTurn,
					}.Encode(),
					Description: "Draw a card from the pool",
				}}
			}
			return []game.ActionSpec{{
				Payload:     EndTurn{player, state.NextTurn(), state.turnNumber + 1}.Encode(),
				Description: "End your turn",
			}}
		} // We have cards in hand
		heldBooks := player.ValidHeldBooks()
		if len(heldBooks) > 0 { // Any valid held books?
			// Must place a book
			return []game.ActionSpec{{
				Payload: PlaceBook{
					from:         player,
					rank:         heldBooks[0],
					continueTurn: action.continueTurn,
				}.Encode(),
				Description: "Place a book of " + heldBooks[0].plural,
			}}
		} // No valid held books
		if action.continueTurn {
			if requests := validRequestActions(state, player); len(requests) > 0 {
				return requests
			}
		}
		// End turn
		return []game.ActionSpec{{
			Payload:     EndTurn{player, state.NextTurn(), state.turnNumber + 1}.Encode(),
			Description: "End your turn",
		}}
	case TopUpFromPool:
		if heldBooks := player.ValidHeldBooks(); len(heldBooks) > 0 {
			return []game.ActionSpec{{
				Payload: PlaceBook{
					from:         player,
					rank:         heldBooks[0],
					continueTurn: action.continueTurn,
				}.Encode(),
				Description: "Place a book of " + heldBooks[0].plural,
			}}
		}
		if action.continueTurn {
			if requests := validRequestActions(state, player); len(requests) > 0 {
				return requests
			}
		}
		return []game.ActionSpec{{
			Payload:     EndTurn{player, state.NextTurn(), state.turnNumber + 1}.Encode(),
			Description: "End your turn",
		}}
	case nil, DealCards, EndTurn: // True turn after dealing, or the start of a new turn
		if heldBooks := player.ValidHeldBooks(); len(heldBooks) > 0 {
			return []game.ActionSpec{{
				Payload: PlaceBook{
					from:         player,
					rank:         heldBooks[0],
					continueTurn: true,
				}.Encode(),
				Description: "Place a book of " + heldBooks[0].plural,
			}}
		}
		return validRequestActions(state, player)
	}
	panic("the most recent action was of an invalid type; cannot generate legal actions")
}

func validRequestActions(state State, player *Player) []game.ActionSpec {
	possibleRequests := state.AllValidRequestsBy(player)
	legals := make([]game.ActionSpec, 0, len(possibleRequests))
	for _, request := range possibleRequests {
		legals = append(legals, game.ActionSpec{
			Payload:     request.Encode(),
			Description: fmt.Sprintf("Request all %s from Player %d", request.rank.plural, request.to.order+1),
		})
	}
	return legals
}

// Keep pending steps when the sending player leaves
func withoutSender(a Action) Action {
	switch v := a.(type) {
	case CardResponse:
		v.from = v.to
		return v
	case CardResponseAndTopUp:
		v.CardResponse.from = v.CardResponse.to
		return v
	case EndTurn:
		v.from = v.to
		return v
	case DealCards:
		v.dealer = v.first
		return v
	}
	return a
}

// Hold the books placed by departed players
var departedHolder = &Player{}

func (g *Game) OnMemberLeave(s game.GameState, memberID string) game.GameState {
	state, ok := s.(State)
	if !ok {
		panic("OnMemberLeave received an invalid state type for Go Fish")
	}
	leaving := slices.IndexFunc(state.players, func(p Player) bool { return p.id == memberID })
	if leaving == -1 {
		return state // spectator, or a member outside the Go Fish state
	}
	count := len(state.players)

	// Decide the rule from the state before the departure
	initial := state.recentAction == nil && state.turnNumber == 0
	currentID := ""
	if current := state.CurrentTurn(); current != nil {
		currentID = current.id
	}
	turnID := currentID // holder of the true turn once the leaver is gone
	dropAction, detachSender := false, false
	recent := state.recentAction
	switch {
	case initial:
		// Nobody has dealt yet; only reindexing is needed
	case currentID == memberID:
		turnID = state.players[(leaving+1)%count].id // next player starts fresh
		dropAction = true
	case recent != nil && recent.To() != nil && recent.To().id == memberID:
		dropAction = true // the asked player left; the asker goes again
	case recent != nil && recent.From() != nil && recent.From().id == memberID:
		detachSender = true
	}

	next := state.clone()
	old := next.players
	leaver := &old[leaving]
	pending := next.recentAction // points into old

	for _, card := range leaver.hand {
		card.Holder = nil // the hand returns to the pool
	}

	remaining := make([]Player, 0, count-1)
	playerMap := make(map[*Player]*Player, count-1)
	for i := range old {
		if i == leaving {
			continue
		}
		remaining = append(remaining, old[i])
		k := len(remaining) - 1
		remaining[k].order = k
		playerMap[&old[i]] = &remaining[k] // capacity is fixed, so these pointers stay valid
	}
	next.players = remaining

	for i := range next.cards {
		h := next.cards[i].Holder
		switch {
		case h == nil:
		case h == leaver:
			next.cards[i].Holder = departedHolder // booked cards leave play with their owner
		default:
			if mapped, ok := playerMap[h]; ok {
				next.cards[i].Holder = mapped
			} // otherwise it is departedHolder from an earlier departure
		}
	}

	next.recentAction = nil
	if pending != nil && !dropAction {
		if detachSender {
			pending = withoutSender(pending)
		}
		// With the action unbound the turn falls back to turnID, which is why a failure is safe here
		if rebound, err := next.rebindAction(pending, playerMap, nil); err == nil {
			next.recentAction = rebound
		}
	}
	if !initial {
		alignTurnNumber(&next, turnID)
	}
	return next
}

func (g *Game) Name() string { return "Go Fish" }

func (g *Game) MinPlayers() int32 {
	return 3
}

func (g *Game) MaxPlayers() int32 {
	return 6
}

func (g *Game) MinExpectedDurationMinutes() uint64 {
	return 10
}

func (g *Game) MaxExpectedDurationMinutes() uint64 {
	return 30
}

func (g *Game) Description() string {
	return "Ask other players for cards to complete books, and go fishing for cards from the pool."
}

func (g *Game) AdditionalInformation() map[string]any {
	return map[string]any{}
}
