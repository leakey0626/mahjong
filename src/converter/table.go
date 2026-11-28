package converter

import (
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/protocol/httpapi"
)

// ToTableSummaryList 将牌桌摘要列表转换为协议列表。
func ToTableSummaryList(summaries []value.TableSummary) []httpapi.TableSummaryDTO {
	result := make([]httpapi.TableSummaryDTO, 0, len(summaries))
	for _, summary := range summaries {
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
		})
	}
	return result
}

// ToLedgerData 将金币与在座记录转换为协议账本。
func ToLedgerData(coins int64, stints []*entity.Stint) httpapi.LedgerData {
	result := httpapi.LedgerData{Coins: coins, Stints: make([]httpapi.StintDTO, 0, len(stints))}
	for _, stint := range stints {
		if stint == nil {
			continue
		}
		result.Stints = append(result.Stints, httpapi.StintDTO{
			Id:        stint.Id,
			TableId:   stint.TableId,
			UserId:    stint.UserId,
			SeatIndex: stint.SeatIndex,
			Entry:     stint.Entry,
			ExitCoins: stint.ExitCoins,
			StartTime: stint.StartTime,
			EndTime:   stint.EndTime,
		})
	}
	return result
}
