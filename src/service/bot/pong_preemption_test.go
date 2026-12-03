package bot

import (
	"math"
	"testing"
)

func TestPongUnblockedChanceExcludesDiscarderSafeAndWonSeats(t *testing.T) {
	const claimTile = 13
	threat := defenseTestContext()
	knownWait := defenseOpponent{dingque: 0, knownSingletonSet: true, knownSingleton: claimTile, knownWaitPoints: 8}
	threat.opponents[0] = knownWait
	threat.opponents[1] = knownWait
	threat.opponents[2] = defenseOpponent{dingque: claimTile / 9}
	threat.opponents[3] = knownWait
	threat.opponents[3].won = true
	p := policy{position: &policyPosition{seat: 0, claimFrom: 1}, threat: threat}
	if got := p.pongUnblockedChance(claimTile); got != 1 {
		t.Fatalf("unblocked chance = %v, want 1 with no eligible rival", got)
	}
	p.threat.opponents[3].won = false
	if got := p.pongUnblockedChance(claimTile); got != 0 {
		t.Fatalf("unblocked chance = %v, want 0 with a known rival wait", got)
	}
}

func TestPongUnblockedChanceUsesUnresolvedOfferRisk(t *testing.T) {
	const claimTile = 13
	threat := defenseTestContext()
	threat.visible[claimTile] = 3
	threat.opponents[2] = defenseOpponent{dingque: 0, discards: []defenseDiscard{{tile: 12, turn: 8}}}
	threat.opponents[3] = defenseOpponent{dingque: 2, discards: []defenseDiscard{{tile: 5, turn: 7}}}
	risk2 := defenseRiskOf(&threat, 2, claimTile).probability
	risk3 := defenseRiskOf(&threat, 3, claimTile).probability
	if risk2 <= 0 || risk3 <= 0 {
		t.Fatalf("controlled rivals need positive risk, got %v and %v", risk2, risk3)
	}
	threat.opponents[1].discards = append(threat.opponents[1].discards, defenseDiscard{tile: claimTile, turn: threat.turn})
	if got := defenseRiskOf(&threat, 2, claimTile).probability; got >= risk2 {
		t.Fatalf("fixture must make unresolved discard look previously passed, got %v vs %v", got, risk2)
	}
	p := policy{position: &policyPosition{seat: 0, claimFrom: 1}, threat: threat}
	want := (1 - risk2) * (1 - risk3)
	if got := p.pongUnblockedChance(claimTile); math.Abs(got-want) > 1e-12 {
		t.Fatalf("unblocked chance = %v, want %v", got, want)
	}
	if got := len(p.threat.opponents[1].discards); got != 2 || p.threat.visible[claimTile] != 3 {
		t.Fatalf("changed public information: %d discards, %d copies", got, p.threat.visible[claimTile])
	}
}
