package bot

import (
	"sync/atomic"

	"mahjong/src/constant"
)

const (
	suitRankCount     = 9
	suitCountBase     = constant.CopiesPerTile + 1
	suitShantenStates = 1_953_125 // 5^9 rank-count combinations.
	suitProfileCached = uint64(1) << 63
)

// Each byte stores the best score at a given maximum number of groups. A
// complete group contributes two points and a partial group contributes one.
// The high nibble includes the one-point head pair. Zero in that nibble
// means the suit cannot supply a head pair.
type suitShantenProfile uint64

var suitShantenCache [suitShantenStates]atomic.Uint64

var suitRankPlaces = [suitRankCount]int{1, 5, 25, 125, 625, 3_125, 15_625, 78_125, 390_625}

func standardShanten(counts [tileKindCount]int, meldCount int) int {
	maxGroups := meldLimit - meldCount
	if maxGroups < 0 || maxGroups > meldLimit {
		return standardShantenRecursive(counts, meldCount)
	}
	codes, ok := shantenSuitCodes(&counts)
	if !ok {
		return standardShantenRecursive(counts, meldCount)
	}
	return shantenFromProfiles(shantenSuitProfiles(codes), maxGroups)
}

func shantenSuitCodes(counts *[tileKindCount]int) (codes [constant.SuitCount]int, ok bool) {
	for suit := range codes {
		offset := suit * suitRankCount
		code := 0
		for rank := suitRankCount - 1; rank >= 0; rank-- {
			copies := counts[offset+rank]
			if uint(copies) > constant.CopiesPerTile {
				return codes, false
			}
			code = code*suitCountBase + copies
		}
		codes[suit] = code
	}
	return codes, true
}

func shantenSuitProfiles(codes [constant.SuitCount]int) (profiles [constant.SuitCount]suitShantenProfile) {
	for suit, code := range codes {
		profiles[suit] = cachedSuitShanten(code)
	}
	return profiles
}

func shantenFromProfiles(profiles [constant.SuitCount]suitShantenProfile, maxGroups int) int {
	leftProfile, middleProfile, rightProfile := profiles[0], profiles[1], profiles[2]
	if leftProfile == 0 {
		return shantenFromTwoProfiles(middleProfile, rightProfile, maxGroups)
	}
	if middleProfile == 0 {
		return shantenFromTwoProfiles(leftProfile, rightProfile, maxGroups)
	}
	if rightProfile == 0 {
		return shantenFromTwoProfiles(leftProfile, middleProfile, maxGroups)
	}
	// Distribute the available groups across suits and use at most one head pair.
	best := 0
	for first := 0; first <= maxGroups; first++ {
		left, leftPair := leftProfile.scores(first)
		for second := 0; second <= maxGroups-first; second++ {
			middle, middlePair := middleProfile.scores(second)
			right, rightPair := rightProfile.scores(maxGroups - first - second)
			best = max(best, left+middle+right+max(0, leftPair-left, middlePair-middle, rightPair-right))
		}
	}
	return 2*maxGroups - best
}

func shantenFromTwoProfiles(leftProfile, rightProfile suitShantenProfile, maxGroups int) int {
	if leftProfile == 0 || rightProfile == 0 {
		without, with := (leftProfile | rightProfile).scores(maxGroups)
		return 2*maxGroups - max(without, with)
	}
	best := 0
	for groups := 0; groups <= maxGroups; groups++ {
		left, leftPair := leftProfile.scores(groups)
		right, rightPair := rightProfile.scores(maxGroups - groups)
		best = max(best, left+right+max(0, leftPair-left, rightPair-right))
	}
	return 2*maxGroups - best
}

func (profile suitShantenProfile) scores(groups int) (withoutPair, withPair int) {
	current := byte(profile >> (8 * groups))
	return int(current & 0xf), int(current >> 4)
}

func cachedSuitShanten(code int) suitShantenProfile {
	if code == 0 {
		return 0
	}
	if cached := suitShantenCache[code].Load(); cached != 0 {
		return suitShantenProfile(cached)
	}

	// Peel off the lowest remaining rank. Every branch removes at least one
	// tile, so a recursive lookup always uses a smaller code. Concurrent
	// misses may compute the same profile and publish identical values.
	rank, power := 0, 1
	for code/power%suitCountBase == 0 {
		rank++
		power *= suitCountBase
	}
	copies := code / power % suitCountBase
	nextPower := power * suitCountBase
	next := rank+1 < suitRankCount && code/nextPower%suitCountBase > 0
	afterNextPower := nextPower * suitCountBase
	afterNext := rank+2 < suitRankCount && code/afterNextPower%suitCountBase > 0

	without, with := [meldLimit + 1]int{}, [meldLimit + 1]int{}
	unused := cachedSuitShanten(code - power)
	for capacity := 0; capacity <= meldLimit; capacity++ {
		without[capacity], with[capacity] = unused.scores(capacity)
	}
	if copies >= 2 {
		rest := cachedSuitShanten(code - 2*power)
		for capacity := 0; capacity <= meldLimit; capacity++ {
			withoutPair, _ := rest.scores(capacity)
			with[capacity] = max(with[capacity], withoutPair+1)
		}
		addSuitGroup(&without, &with, rest, 1)
	}
	if copies >= 3 {
		addSuitGroup(&without, &with, cachedSuitShanten(code-3*power), 2)
	}
	if next {
		addSuitGroup(&without, &with, cachedSuitShanten(code-power-nextPower), 1)
	}
	if afterNext {
		addSuitGroup(&without, &with, cachedSuitShanten(code-power-afterNextPower), 1)
	}
	if next && afterNext {
		addSuitGroup(&without, &with, cachedSuitShanten(code-power-nextPower-afterNextPower), 2)
	}

	packed := suitProfileCached
	for capacity := 0; capacity <= meldLimit; capacity++ {
		packed |= uint64(without[capacity]|with[capacity]<<4) << (8 * capacity)
	}
	suitShantenCache[code].Store(packed)
	return suitShantenProfile(packed)
}

func addSuitGroup(without, with *[meldLimit + 1]int, rest suitShantenProfile, points int) {
	for capacity := 1; capacity <= meldLimit; capacity++ {
		withoutPair, withPair := rest.scores(capacity - 1)
		without[capacity] = max(without[capacity], withoutPair+points)
		if withPair != 0 {
			with[capacity] = max(with[capacity], withPair+points)
		}
	}
}
