package discardroutepreservation

// pongUnblockedChance approximates the chance that no third party wins on an
// ordinary Pong offer. The offer and our pair leave at most one other copy,
// so another Pong or exposed Kong cannot take this discard.
func (p *policy) pongUnblockedChance(claimTile int) float64 {
	threat := p.threat
	source := p.position.claimFrom
	if source < 0 || source >= len(threat.opponents) || claimTile < 0 || claimTile >= len(threat.visible) {
		return 1
	}

	// The offered tile stays visible, but this unresolved offer must not count
	// as historical evidence that a rival already declined to win on it.
	discarder := &threat.opponents[source]
	if last := len(discarder.discards) - 1; last >= 0 &&
		discarder.discards[last].tile == claimTile && discarder.discards[last].turn == threat.turn {
		discarder.discards = discarder.discards[:last]
	}

	unblocked := 1.0
	for seat, opponent := range threat.opponents {
		if seat == threat.seat || seat == source || opponent.won {
			continue
		}
		huChance := readyProbability(defenseRiskOf(&threat, seat, claimTile).probability)
		unblocked *= 1 - huChance
	}
	return unblocked
}
