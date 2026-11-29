package hand

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/kit/status_code"
)

// cutPhysicalWall 从庄家数到开门方，在其牌墙上跨过较小骰点数的牌墩。
func cutPhysicalWall(wall *entity.Wall, dealer int, dice [2]int) Error {
	if dealer < 0 || dealer >= constant.SeatCount || min(dice[0], dice[1]) < 1 || max(dice[0], dice[1]) > 6 {
		return status_code.InternalError.ToError("invalid wall opening dice or dealer")
	}
	stacksBySeat := [constant.SeatCount]int{14, 13, 14, 13}
	side := (dealer + dice[0] + dice[1] - 1) % constant.SeatCount
	stacks := min(dice[0], dice[1])
	for _, stackCount := range stacksBySeat[:side] {
		stacks += stackCount
	}
	const tilesPerStack = 2
	if !wall.Cut(stacks * tilesPerStack) {
		return status_code.InternalError.ToError("wall cannot be opened at the dice position")
	}
	return nil
}

// dealHands 依次抓三轮四张，再各取一张。实体开局的庄家另跳一张。
func dealHands(wall *entity.Wall, dealer int, players map[int]*entity.HandPlayer, dealerJump bool) Error {
	const packetSize = 4
	for round := 0; round < constant.HandSize/packetSize; round++ {
		for offset := 0; offset < constant.SeatCount; offset++ {
			seat := (dealer + offset) % constant.SeatCount
			packet, ok := wall.DrawBatch(packetSize)
			if !ok {
				return status_code.InternalError.ToError("wall exhausted while dealing")
			}
			players[seat].Tiles = append(players[seat].Tiles, packet...)
		}
	}
	lastCount := constant.SeatCount
	if dealerJump {
		lastCount++
	}
	lastTiles, ok := wall.DrawBatch(lastCount)
	if !ok {
		return status_code.InternalError.ToError("wall exhausted while finishing the deal")
	}
	for offset := 0; offset < constant.SeatCount; offset++ {
		seat := (dealer + offset) % constant.SeatCount
		players[seat].Tiles = append(players[seat].Tiles, lastTiles[offset])
	}
	if dealerJump {
		dealerPlayer := players[dealer]
		lastDrawn := lastTiles[constant.SeatCount]
		dealerPlayer.Tiles = append(dealerPlayer.Tiles, lastDrawn)
		dealerPlayer.LastDrawn = &lastDrawn
	}
	return nil
}
