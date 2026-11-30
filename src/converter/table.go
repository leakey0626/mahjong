package converter

import (
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	dal "mahjong/src/manager/dal"
	"mahjong/src/protocol/httpapi"
)

// ToLeaderboardEntries 将排行榜条目转换为协议列表。
func ToLeaderboardEntries(entries []*dal.LeaderboardEntry) []httpapi.LeaderboardEntryDTO {
	result := make([]httpapi.LeaderboardEntryDTO, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		result = append(result, httpapi.LeaderboardEntryDTO{
			Rank:     entry.Rank,
			UserId:   entry.UserId,
			Nickname: entry.Nickname,
			Avatar:   entry.Avatar,
			IsBot:    entry.IsBot,
			Score:    entry.Score,
		})
	}
	return result
}

// ToTableSummaryList 将牌桌摘要列表转换为协议列表。
func ToTableSummaryList(summaries []value.TableSummary) []httpapi.TableSummaryDTO {
	result := make([]httpapi.TableSummaryDTO, 0, len(summaries))
	for _, summary := range summaries {
		players := make([]httpapi.TablePlayerSummaryDTO, 0, len(summary.Players))
		for _, player := range summary.Players {
			players = append(players, httpapi.TablePlayerSummaryDTO{
				SeatIndex: player.SeatIndex,
				UserId:    player.UserId,
				Nickname:  player.Nickname,
				Avatar:    player.Avatar,
				IsBot:     player.IsBot,
			})
		}
		result = append(result, httpapi.TableSummaryDTO{
			TableId:       summary.TableId,
			Status:        int64(summary.Status),
			Phase:         int64(summary.Phase),
			SeatCount:     summary.SeatCount,
			HumanCount:    summary.HumanCount,
			BotCount:      summary.BotCount,
			WallRemaining: summary.WallRemaining,
			HostSeat:      summary.HostSeat,
			HostUserId:    summary.HostUserId,
			CreatedAt:     summary.CreatedAt,
			Joinable:      summary.Joinable,
			Players:       players,
		})
	}
	return result
}

// ToLedgerStints 将与在座记录转换为协议账本条目。
func ToLedgerStints(stints []*entity.Stint) []httpapi.StintDTO {
	result := make([]httpapi.StintDTO, 0, len(stints))
	for _, stint := range stints {
		if stint == nil {
			continue
		}
		result = append(result, httpapi.StintDTO{
			Id:            stint.Id,
			TableId:       stint.TableId,
			SeatIndex:     stint.SeatIndex,
			Entry:         stint.Entry,
			ExitResources: stint.ExitCoins,
			StartTime:     stint.StartTime,
			EndTime:       stint.EndTime,
		})
	}
	return result
}

// ToSettlementHistory 将已落库的结算明细转换为协议列表。
func ToSettlementHistory(rows []*entity.HandSettlement) []httpapi.SettlementHistoryDTO {
	result := make([]httpapi.SettlementHistoryDTO, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		result = append(result, httpapi.SettlementHistoryDTO{
			HandId:     row.HandId,
			TableId:    row.TableId,
			StintId:    row.StintId,
			SeatIndex:  row.SeatIndex,
			DeltaCoins: row.DeltaCoins,
			EndReason:  int64(row.EndReason),
			Won:        row.Won,
			FanTotal:   row.FanTotal,
			Multiplier: row.Multiplier,
			HuaZhu:     row.HuaZhu,
			CreateTime: row.CreateTime,
		})
	}
	return result
}
