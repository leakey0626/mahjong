package rule

import (
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

type fanCandidate struct {
	name       string
	fan        int64
	sevenPairs bool
}

type fanResult struct {
	items []entity.FanItem
	total int64
}

func standardCandidate(allTriplets bool, sameSuit bool) fanCandidate {
	switch {
	case sameSuit && allTriplets:
		return fanCandidate{name: "清对", fan: 4}
	case sameSuit:
		return fanCandidate{name: "清一色", fan: 3}
	case allTriplets:
		return fanCandidate{name: "碰碰胡", fan: 2}
	default:
		return fanCandidate{name: "平胡", fan: 1}
	}
}

func sevenPairsCandidate(roots int, sameSuit bool) fanCandidate {
	switch {
	case sameSuit && roots > 0:
		return fanCandidate{name: "清龙七对", fan: 6, sevenPairs: true}
	case roots > 0:
		return fanCandidate{name: "龙七对", fan: 5, sevenPairs: true}
	case sameSuit:
		return fanCandidate{name: "清七对", fan: 5, sevenPairs: true}
	default:
		return fanCandidate{name: "七对", fan: 3, sevenPairs: true}
	}
}

func evaluateFan(concealed []entity.Tile, melds []entity.Meld, input value.WinInput) *fanResult {
	if len(concealed) == 0 {
		return nil
	}
	shape := analyzeShape(concealed)
	sevenPairs := len(melds) == 0 && shape.sevenPairs
	if !shape.standard && !sevenPairs {
		return nil
	}

	full := fullTiles(concealed, melds)
	sameSuit := allSameSuit(full)
	simple := allSimpleRanks(full)
	roots := countRoots(full)
	exposed := exposedMeldCount(melds)
	menqing := len(melds) == 0
	jingou := exposed == maxMeldCount && len(concealed) == 2 && shape.standard

	candidates := make([]fanCandidate, 0, 2)
	if shape.standard {
		candidates = append(candidates, standardCandidate(shape.allTriplets, sameSuit))
	}
	if sevenPairs {
		candidates = append(candidates, sevenPairsCandidate(roots, sameSuit))
	}

	var best *fanResult
	for _, candidate := range candidates {
		result := buildFanResult(candidate, input, menqing, simple, jingou, roots)
		if best == nil || result.total > best.total {
			best = result
		}
	}
	return best
}

func buildFanResult(
	candidate fanCandidate,
	input value.WinInput,
	menqing bool,
	simple bool,
	jingou bool,
	roots int,
) *fanResult {
	result := &fanResult{items: []entity.FanItem{{Name: candidate.name, Fan: candidate.fan}}, total: candidate.fan}
	add := func(name string, fan int64) {
		result.items = append(result.items, entity.FanItem{Name: name, Fan: fan})
		result.total += fan
	}

	if menqing {
		add("门清", 1)
	}
	if simple {
		add("断幺九", 1)
	}
	if jingou {
		add("金钩钓", 1)
	}
	if input.SelfDraw {
		add("自摸", 1)
	}
	if input.AfterKong {
		if input.SelfDraw {
			add("杠上花", 1)
		} else {
			add("杠上炮", 1)
		}
	}
	if !input.SelfDraw && input.RobKong {
		add("抢杠胡", 1)
	}
	if input.SelfDraw && input.LastTile {
		add("海底捞月", 1)
	}

	rootFan := roots
	if candidate.sevenPairs && rootFan > 0 {
		rootFan--
	}
	if rootFan > 0 {
		add("根", int64(rootFan))
	}
	return result
}
