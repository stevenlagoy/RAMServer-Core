package cardgames

func DealPhase(steps ...SetupStep) Phase {
	dealt := NewKey[bool]("deal.done")
	return Phase{
		Name: "deal", Kind: "deal",
		Turn: dealerTurn{},
		Actions: ActionFunc(func(s *State, p PlayerOrder) []Action {
			if p != s.Dealer {
				return nil
			}
			return []Action{{Kind: ActDeal, Actor: p}}
		}),
		Effect: EffectFunc(func(s *State, a Action) error {
			for _, step := range steps {
				if err := step.Apply(s); err != nil {
					return err
				}
			}
			Set(s, dealt, true)
			return nil
		}),
		Done: Flag(dealt),
		Describe: func(d Deck, a Action) string {
			if a.Kind == ActDeal {
				return "Deal the cards"
			}
			return ""
		},
	}
}

type dealerTurn struct{}

func (dealerTurn) Start(s *State)             { s.Active = []PlayerOrder{s.Dealer} }
func (dealerTurn) Advance(s *State, _ Action) { s.Active = nil }
