package bot

import "context"

const (
	pongSecondDrawEdgeWindow = 0.50
	maxPongSecondBranches    = 4
)

type pongDrawLine struct {
	discardSearchRoot
	wall int
}

// refinePongPair expands the same first draws for both actions. Each action
// reaches that draw after its own number of turns, so remaining wall is
// tracked per line throughout the second draw.
func (search *discardSearch) refinePongPair(ctx context.Context, first, second *pongDrawLine, branches int) bool {
	if first.wall <= search.policy.active || second.wall <= search.policy.active {
		return false
	}
	var priorities [27]float64
	for tile, mass := range search.drawMass {
		if mass > 0 && (first.branches[tile].count >= 2 || second.branches[tile].count >= 2) {
			priorities[tile] = mass * discardDrawSensitivity(&first.discardSearchRoot, &second.discardSearchRoot, tile)
		}
	}
	lines := [2]*pongDrawLine{first, second}
	var corrections [2]float64
	refined := false
	for range min(branches, maxPongSecondBranches) {
		draw, largest := -1, 0.0
		for tile, priority := range priorities {
			if priority > largest {
				draw, largest = tile, priority
			}
		}
		if draw < 0 || ctx.Err() != nil {
			break
		}
		priorities[draw] = 0
		refined = true
		chance := search.drawMass[draw] / search.mass
		for index, line := range lines {
			branch := &line.branches[draw]
			if branch.count == 0 {
				// The first draw already ended this line.
				continue
			}
			value := search.pongSecondDrawValue(line, draw)
			corrections[index] += line.survival * chance * (value - branch.value)
		}
	}
	if !refined || ctx.Err() != nil {
		return false
	}
	for index, line := range lines {
		line.value += corrections[index]
	}
	return true
}

func (search *discardSearch) pongSecondDrawValue(line *pongDrawLine, draw int) float64 {
	branch := &line.branches[draw]
	hand := line.hand
	hand.change(draw, 1)
	best := policyWorst
	for _, reply := range branch.replies[:branch.count] {
		hand.change(reply.tile, -1)
		points := 0.0
		for next := range search.drawMass {
			if chance := search.drawChance(next, draw, -1); chance > 0 {
				points += chance * search.afterDraw(&hand, next, line.wall-search.circuit, draw).value
			}
		}
		before := search.beforeDraw(&hand, line.wall, draw)
		best = max(best, before.score+before.survives*points-search.danger(reply.tile))
		hand.change(reply.tile, 1)
	}
	return best
}
