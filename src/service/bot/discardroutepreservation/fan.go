package discardroutepreservation

func arenaBaseFan(concealed, meldTiles arenaCounts, openMelds, exposedMelds int) int {
	suitMask := 0
	roots := 0
	concealedTiles := 0
	standardPairs := 0
	allSimple := true
	allTriplets := true
	sevenPairs := openMelds == 0
	for tile := 0; tile < 27; tile++ {
		count := concealed[tile]
		total := count + meldTiles[tile]
		if total > 0 {
			suitMask |= 1 << uint(tile/9)
			if total == 4 {
				roots++
			}
			if tile%9 == 0 || tile%9 == 8 {
				allSimple = false
			}
		}
		if count > 0 {
			concealedTiles += count
			if count == 2 {
				standardPairs++
			}
			if count != 2 && count != 3 {
				allTriplets = false
			}
			if count != 2 && count != 4 {
				sevenPairs = false
			}
		}
	}

	pureSuit := suitMask&(suitMask-1) == 0
	if standardPairs != 1 {
		allTriplets = false
	}
	if concealedTiles != 14 {
		sevenPairs = false
	}
	shapeFan := 1 + 2*arenaIntOf(pureSuit) + arenaIntOf(allTriplets) + roots
	if sevenPairs {
		// A legal seven-pairs hand has at most three roots. Its pattern
		// is worth at least as much as any standard interpretation.
		switch {
		case pureSuit && roots > 0:
			shapeFan = 6
		case pureSuit:
			shapeFan = 5
		case roots > 0:
			shapeFan = 4
		default:
			shapeFan = 3
		}
	}

	// An unready shape has no winning tile to check for all simples.
	// Count every meld as three tiles here, including kongs.
	allSimple = allSimple && concealedTiles+3*openMelds == 14
	goldenHook := exposedMelds == 4 && concealedTiles == 2
	return shapeFan + arenaIntOf(openMelds == 0) + arenaIntOf(allSimple) + arenaIntOf(goldenHook)
}

func arenaEstimatedMultiplier(fan int) float64 {
	shift := arenaClampInt(fan, 1, 62) - 1
	return float64(uint64(1) << uint(shift))
}
