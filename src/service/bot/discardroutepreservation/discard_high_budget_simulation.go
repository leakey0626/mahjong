package discardroutepreservation

import (
	"context"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	handservice "mahjong/src/service/hand"
)

type highBudgetPublicTable struct {
	visible arenaCounts
	river   [constant.SeatCount]uint32
	dingque [constant.SeatCount]int
	active  [constant.SeatCount]bool
	open    [constant.SeatCount]int
	wall    int
}

func (public *highBudgetPublicTable) Emit(_ constant.EventKind, event value.EventPayload) {
	switch event := event.(type) {
	case *value.TileDiscardedEvent:
		tile, _ := policyTileID(event.Tile)
		public.visible[tile]++
		public.river[event.SeatIndex] |= 1 << uint(tile)
	case *value.MeldFormedEvent:
		tile, _ := policyTileID(event.Tiles[0])
		switch event.Kind {
		case constant.MeldKindPong, constant.MeldKindKongExposed:
			// The discard is already visible. Only count newly exposed tiles.
			public.visible[tile] += len(event.Tiles) - 1
			public.open[event.SeatIndex]++
		case constant.MeldKindKongConcealed:
			public.visible[tile] += len(event.Tiles)
			public.open[event.SeatIndex]++
		case constant.MeldKindKongAdded:
			public.visible[tile]++
		}
	case *value.HuDeclaredEvent:
		if event.SelfDraw || (event.RobKong && public.visibleWinTile(event.Tile)) {
			tile, _ := policyTileID(event.Tile)
			public.visible[tile]++
		}
		public.active[event.SeatIndex] = false
	case *value.TurnStartedEvent:
		public.wall = event.WallRemaining
	}
}

// Multiple players may rob the same kong, whose fourth tile becomes public once.
func (public *highBudgetPublicTable) visibleWinTile(tile entity.Tile) bool {
	id, _ := policyTileID(tile)
	return public.visible[id] < constant.CopiesPerTile
}

// playHighBudgetWorld branches from a sampled state using production action
// and settlement services. Transfers that happened before the root discard are
// common to every action and do not enter the incremental score.
func playHighBudgetWorld(ctx context.Context, start *highBudgetWorld, discard int) (float64, bool) {
	return playHighBudgetTurnWorld(ctx, start, policyAction{kind: policyKindDiscard, a: discard})
}

// playHighBudgetClaimWorld forces our public response at the first window.
// Another sampled seat may preempt a Pong or an exposed Kong.
func playHighBudgetClaimWorld(ctx context.Context, start *highBudgetWorld, action policyAction, pongDiscard int) (float64, bool) {
	switch action.kind {
	case policyKindHu, policyKindPong, policyKindPass, policyKindExposedKong:
		return playHighBudgetContinuation(ctx, start, action, pongDiscard, true)
	default:
		return 0, false
	}
}

// playHighBudgetTurnWorld starts from our drawn hand before taking a turn option.
func playHighBudgetTurnWorld(ctx context.Context, start *highBudgetWorld, action policyAction) (float64, bool) {
	switch action.kind {
	case policyKindHu, policyKindDiscard, policyKindConcealedKong, policyKindAddedKong:
		return playHighBudgetContinuation(ctx, start, action, -1, false)
	default:
		return 0, false
	}
}

// Simulated responses arrive immediately within the rule engine's windows.
const highBudgetSimulationTime int64 = 1

func playHighBudgetContinuation(ctx context.Context, start *highBudgetWorld, action policyAction, pongDiscard int, claimRoot bool) (float64, bool) {
	if ctx.Err() != nil || action.a < 0 || action.a >= len(start.position.hand) ||
		pongDiscard < -1 || pongDiscard >= len(start.position.hand) {
		return 0, false
	}
	observation := start.observation
	self := observation.Seat
	if self < 0 || self >= constant.SeatCount || observation.Won[self] {
		return 0, false
	}
	var wallTiles [constant.WallSize]entity.Tile
	if len(start.wall) > len(wallTiles) {
		return 0, false
	}
	for index, tile := range start.wall {
		wallTiles[index] = tileFromPolicyID(tile)
	}
	wall := entity.Wall{Tiles: wallTiles[:len(start.wall)]}
	current := entity.Hand{
		Id:            "rollout",
		Phase:         constant.HandPhasePlaying,
		Wall:          &wall,
		DealerSeat:    observation.DealerSeat,
		ActingSeat:    self,
		TurnSeq:       observation.TurnSeq,
		AfterKongSeat: -1,
		Players:       make(map[int]*entity.HandPlayer, constant.SeatCount),
	}
	if observation.OwnAfterKong {
		current.AfterKongSeat = self
	}
	public := highBudgetPublicTable{visible: start.position.publicTiles, wall: len(start.wall)}
	var players [constant.SeatCount]entity.HandPlayer
	var concealed [constant.SeatCount][constant.HandSize + 1]entity.Tile
	var melds [constant.SeatCount][arenaMeldsPerHand]entity.Meld
	for seat := range players {
		player := &players[seat]
		player.DingqueSuit = observation.SeatDingqueSuit[seat]
		player.HasDingque = observation.SeatHasDingque[seat]
		if seat == self {
			player.DingqueSuit = observation.OwnDingqueSuit
			player.HasDingque = observation.OwnHasDingque
			player.LastDrawn = observation.OwnDrawn
		}
		player.Won = observation.Won[seat]
		player.Melds = melds[seat][:copy(melds[seat][:], observation.Melds[seat])]
		player.Tiles = concealed[seat][:0]
		for tile, copies := range start.hands[seat] {
			for range copies {
				player.Tiles = append(player.Tiles, tileFromPolicyID(tile))
			}
		}
		current.Players[seat] = player
		// Old discards affect the policy's public read. The action services
		// only remove tiles discarded after this simulation began.
		public.dingque[seat] = policyVoidSuit(player.DingqueSuit)
		public.active[seat] = !player.Won
		public.open[seat] = len(player.Melds)
		for _, discarded := range observation.Discards[seat] {
			tile, _ := policyTileID(discarded)
			public.river[seat] |= 1 << uint(tile)
		}
		for _, tile := range observation.Revealed[seat] {
			if id, valid := policyTileID(tile); valid {
				public.visible[id] = min(constant.CopiesPerTile, public.visible[id]+1)
			}
		}
	}
	for _, discarded := range observation.DiscardHistory {
		tile, _ := policyTileID(discarded.Tile)
		public.river[discarded.Seat] |= 1 << uint(tile)
	}

	table := entity.Table{
		Config: &entity.TableConfig{},
		Hand:   &current,
	}
	rules := rule.NewSichuan()
	settle := handservice.NewSettleService(rules)
	actions := handservice.NewActionService(rolloutRules{rules}, settle)
	rootTile := tileFromPolicyID(action.a)
	if claimRoot {
		window := observation.CurrentClaimWindow
		if window == nil || window.Responded || window.Tile != rootTile ||
			window.FromSeat < 0 || window.FromSeat >= len(players) || window.FromSeat == self ||
			players[window.FromSeat].Won || public.visible[action.a] <= 0 {
			return 0, false
		}
		// Replay the observed declaration and regenerate everyone’s options
		// for the current sample. The pending offer is already in public stock.
		rootSeat := window.FromSeat
		current.ActingSeat = rootSeat
		current.TurnSeq = window.TurnSeq
		current.AfterKongSeat = -1
		public.visible[action.a]--
		if window.RobKong {
			// The fourth copy is still in the sampled source hand. The
			// observed added kong proves a draw occurred. The known tile
			// satisfies the rule engine's check for an active draw.
			players[rootSeat].LastDrawn = &rootTile
			if !playHighBudgetTurnOption(&table, rules, actions, &public, rootSeat, constant.ClaimKindAddedKong, rootTile) {
				return 0, false
			}
		} else {
			if window.AfterKong {
				current.AfterKongSeat = rootSeat
			}
			// Move the pending discard back to the source hand for the replay.
			players[rootSeat].Tiles = append(players[rootSeat].Tiles, rootTile)
			if err := actions.Discard(&table, rootSeat, rootTile, false, highBudgetSimulationTime, &public); err != nil {
				return 0, false
			}
		}
		response := constant.ClaimKindPass
		switch action.kind {
		case policyKindHu:
			response = constant.ClaimKindHu
		case policyKindPong:
			response = constant.ClaimKindPong
		case policyKindExposedKong:
			response = constant.ClaimKindKong
		}
		meldsBefore := len(players[self].Melds)
		if !respondHighBudgetWindow(ctx, &table, actions, &public, self, response) {
			return 0, false
		}
		if response == constant.ClaimKindPong && pongDiscard >= 0 &&
			current.Phase == constant.HandPhasePlaying && current.ActingSeat == self &&
			len(players[self].Melds) == meldsBefore+1 {
			if err := actions.Discard(&table, self, tileFromPolicyID(pongDiscard), false, highBudgetSimulationTime, &public); err != nil {
				return 0, false
			}
		}
	} else {
		switch action.kind {
		case policyKindDiscard:
			if err := actions.Discard(&table, self, rootTile, false, highBudgetSimulationTime, &public); err != nil {
				return 0, false
			}
		case policyKindHu, policyKindConcealedKong, policyKindAddedKong:
			kind := constant.ClaimKindHu
			if action.kind == policyKindConcealedKong {
				kind = constant.ClaimKindConcealedKong
			} else if action.kind == policyKindAddedKong {
				kind = constant.ClaimKindAddedKong
			}
			if !playHighBudgetTurnOption(&table, rules, actions, &public, self, kind, rootTile) {
				return 0, false
			}
		default:
			return 0, false
		}
	}

	for current.Phase != constant.HandPhaseEnded {
		if ctx.Err() != nil {
			return 0, false
		}
		if players[self].Won {
			// Exited players receive no further transfers or wall checks.
			final := rules.Settle(&table, &current, constant.HandEndReasonAllWon, highBudgetSimulationTime)
			return float64(final.Entries[self].DeltaCoins), true
		}
		switch current.Phase {
		case constant.HandPhasePlaying:
			seat := current.ActingSeat
			player := &players[seat]
			hand := highBudgetPlayerHand(player)
			choice, hasOption := highBudgetTurnOption(&hand, &public, seat, current.TurnOptions)
			if hasOption {
				if err := actions.Claim(&table, seat, "", choice.Kind, choice.Tile, highBudgetSimulationTime, &public); err != nil {
					return 0, false
				}
				continue
			}
			tile, _ := highBudgetSimDiscard(&hand, &public, seat)
			if tile < 0 || actions.Discard(&table, seat, tileFromPolicyID(tile), false, highBudgetSimulationTime, &public) != nil {
				return 0, false
			}
		case constant.HandPhaseClaiming:
			if !respondHighBudgetWindow(ctx, &table, actions, &public, -1, 0) {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	final := settle.LastSettlement(current.Id)
	if final == nil || len(final.Entries) != constant.SeatCount {
		return 0, false
	}
	return float64(final.Entries[self].DeltaCoins), true
}

func playHighBudgetTurnOption(table *entity.Table, rules *rule.Sichuan, actions *handservice.ActionService,
	public *highBudgetPublicTable, seat int, kind constant.ClaimKind, tile entity.Tile) bool {
	for _, option := range rules.TurnOptions(table, table.Hand, seat) {
		if option.Kind == kind && option.Tile == tile {
			table.Hand.TurnOptions = []entity.ClaimOption{*option}
			table.Hand.TurnOptionsDeadline = highBudgetSimulationTime + int64(constant.ClaimTimeoutSeconds)
			return actions.Claim(table, seat, "", kind, tile, highBudgetSimulationTime, public) == nil
		}
	}
	return false
}

func respondHighBudgetWindow(ctx context.Context, table *entity.Table, actions *handservice.ActionService,
	public *highBudgetPublicTable, forcedSeat int, response constant.ClaimKind) bool {
	window := table.Hand.ClaimWindow
	if window == nil {
		return false
	}
	forcedSubmitted := forcedSeat < 0
	for _, seat := range window.Eligible {
		if ctx.Err() != nil {
			return false
		}
		var choice entity.ClaimOption
		if seat == forcedSeat {
			choice = entity.ClaimOption{Kind: response, Tile: window.Tile}
			forcedSubmitted = true
		} else {
			choice = highBudgetClaimOption(table.Hand.PlayerAt(seat), public, seat, window.Options[seat])
		}
		var err handservice.Error
		if choice.Kind == constant.ClaimKindPass {
			err = actions.Pass(table, seat, window.Id, highBudgetSimulationTime, public)
		} else {
			err = actions.Claim(table, seat, window.Id, choice.Kind, choice.Tile, highBudgetSimulationTime, public)
		}
		if err != nil {
			return false
		}
	}
	return forcedSubmitted
}

func highBudgetPlayerHand(player *entity.HandPlayer) handState {
	hand := handState{melds: len(player.Melds)}
	for _, tile := range player.Tiles {
		id, _ := policyTileID(tile)
		hand.tiles[id]++
	}
	hand.codes = arenaEncode(hand.tiles)
	hand.setVoid(policyVoidSuit(player.DingqueSuit))
	for _, meld := range player.Melds {
		for _, tile := range meld.Tiles {
			id, _ := policyTileID(tile)
			hand.meldTiles[id]++
		}
	}
	return hand
}

func highBudgetTurnOption(hand *handState, public *highBudgetPublicTable, seat int, options []entity.ClaimOption) (entity.ClaimOption, bool) {
	for _, option := range options {
		if option.Kind == constant.ClaimKindHu {
			return option, true
		}
	}
	if len(options) == 0 || highBudgetHasVoid(hand) {
		return entity.ClaimOption{}, false
	}
	_, discardDistance := highBudgetSimDiscard(hand, public, seat)
	for _, option := range options {
		tile, valid := policyTileID(option.Tile)
		if !valid {
			continue
		}
		meld := handState(*hand)
		switch option.Kind {
		case constant.ClaimKindConcealedKong:
			meld.declare(tile, policyKindConcealedKong)
		case constant.ClaimKindAddedKong:
			meld.declare(tile, policyKindAddedKong)
		default:
			continue
		}
		if meld.distance() <= discardDistance {
			return option, true
		}
	}
	return entity.ClaimOption{}, false
}

func highBudgetClaimOption(player *entity.HandPlayer, public *highBudgetPublicTable, seat int, options []entity.ClaimOption) entity.ClaimOption {
	for _, option := range options {
		if option.Kind == constant.ClaimKindHu {
			return option
		}
	}
	hand := highBudgetPlayerHand(player)
	if highBudgetHasVoid(&hand) {
		return entity.ClaimOption{Kind: constant.ClaimKindPass}
	}
	original := hand.distance()
	for _, option := range options {
		tile, valid := policyTileID(option.Tile)
		if !valid {
			continue
		}
		meld := hand
		switch option.Kind {
		case constant.ClaimKindKong:
			meld.declare(tile, policyKindExposedKong)
			if meld.distance() <= original {
				return option
			}
		case constant.ClaimKindPong:
			meld.declare(tile, policyKindPong)
			_, distance := highBudgetSimDiscard(&meld, public, seat)
			if distance < original {
				return option
			}
		}
	}
	return entity.ClaimOption{Kind: constant.ClaimKindPass}
}

func highBudgetHasVoid(hand *handState) bool {
	return hand.voidSuit >= 0 && hand.codes[hand.voidSuit] != 0
}

// Simulation policies receive only their own concealed hand and public state.
// Shanten is the primary sort key. Equal tenpai choices favor live waits, and
// other ties preserve connected tiles and give some weight to late safety.
func highBudgetSimDiscard(hand *handState, public *highBudgetPublicTable, seat int) (int, int) {
	if highBudgetHasVoid(hand) {
		first := hand.voidSuit * arenaRankCount
		for tile := first; tile < first+arenaRankCount; tile++ {
			if hand.tiles[tile] > 0 {
				return tile, hand.distance()
			}
		}
	}
	best, distance, bestScore := -1, arenaUnreachable, -1000
	for tile, held := range hand.tiles {
		if held == 0 {
			continue
		}
		hand.change(tile, -1)
		next := hand.distance()
		if next <= distance {
			score := highBudgetDiscardTie(hand, public, seat, tile, next)
			if next < distance || score > bestScore {
				best, distance, bestScore = tile, next, score
			}
		}
		hand.change(tile, 1)
	}
	return best, distance
}

func highBudgetDiscardTie(hand *handState, public *highBudgetPublicTable, seat, tile, distance int) int {
	rank := tile % arenaRankCount
	score := absInt(rank-4) - 6*hand.tiles[tile]
	for offset := -2; offset <= 2; offset++ {
		if offset != 0 && rank+offset >= 0 && rank+offset < arenaRankCount && hand.tiles[tile+offset] > 0 {
			score -= 3 - absInt(offset)
		}
	}
	if distance == 0 {
		for draw, held := range hand.tiles {
			if draw/arenaRankCount == hand.voidSuit || held+hand.meldTiles[draw] >= constant.CopiesPerTile {
				continue
			}
			used := public.visible[draw] + held + arenaIntOf(draw == tile)
			live := constant.CopiesPerTile - used
			if live <= 0 {
				continue
			}
			hand.change(draw, 1)
			if hand.distance() < 0 {
				score += 8 * live
			}
			hand.change(draw, -1)
		}
	}
	if public.wall <= 20 {
		safety := public.visible[tile]
		for rival, active := range public.active {
			if !active || rival == seat {
				continue
			}
			if public.dingque[rival] == tile/arenaRankCount || public.river[rival]&(1<<uint(tile)) != 0 {
				safety += 2
			} else {
				safety -= public.open[rival]
			}
		}
		score += safety * min(3, 1+(20-public.wall)/5)
	}
	return score
}

func absInt(value int) int {
	return max(value, -value)
}
