package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

const (
	baseScore            int64 = 1
	kongExposedPayment   int64 = 2
	kongAddedPayment     int64 = 1
	kongConcealedPayment int64 = 2
	flowerPigMultiplier  int64 = 16
	maxSupportedFan      int64 = 62
	maxMeldCount               = 4
)

// Sichuan 是四川血战到底规则引擎；无状态，可并发共享，不修改入参。
type Sichuan struct{}

// NewSichuan 构造四川麻将规则引擎。
func NewSichuan() *Sichuan {
	return &Sichuan{}
}

// FanMultiplier 将总番转换为每家应付倍数：1 番为 1 倍，每多 1 番翻倍，不封顶。
func FanMultiplier(fan int64) int64 {
	if fan <= 0 {
		return 1
	}
	if fan > maxSupportedFan {
		fan = maxSupportedFan
	}
	return int64(1) << uint(fan-1)
}

// ValidateDingque 只校验花色范围。
func (s *Sichuan) ValidateDingque(_ *entity.Table, _ *entity.Hand, _ int, suit constant.Suit) value.Error {
	if !suit.Valid() {
		return status_code.ParamInvalid.ToError("invalid dingque suit")
	}
	return nil
}

// ValidateDiscard 校验牌面合法，且手中仍有定缺牌时只能打定缺花色。
func (s *Sichuan) ValidateDiscard(_ *entity.Table, hand *entity.Hand, seat int, tile entity.Tile) value.Error {
	if !tile.Valid() {
		return status_code.ParamInvalid.ToError("invalid discard tile")
	}
	player := hand.PlayerAt(seat)
	if player == nil {
		return status_code.SeatNotFound.ToError("seat not found in hand")
	}
	if !player.HasDingque {
		return nil
	}
	hasDingqueTile := false
	for _, current := range player.Tiles {
		if current.Suit == player.DingqueSuit {
			hasDingqueTile = true
			break
		}
	}
	if hasDingqueTile && tile.Suit != player.DingqueSuit {
		return status_code.ActionNotAllowed.ToError("must discard dingque suit first")
	}
	return nil
}

func containsTile(tiles []entity.Tile, target entity.Tile) bool {
	for _, current := range tiles {
		if current.Equal(target) {
			return true
		}
	}
	return false
}

func countTile(tiles []entity.Tile, target entity.Tile) int {
	count := 0
	for _, current := range tiles {
		if current.Equal(target) {
			count++
		}
	}
	return count
}

func containsSuit(tiles []entity.Tile, suit constant.Suit) bool {
	for _, current := range tiles {
		if current.Suit == suit {
			return true
		}
	}
	return false
}

func removeTileOnce(tiles []entity.Tile, target entity.Tile) ([]entity.Tile, bool) {
	for index, current := range tiles {
		if current.Equal(target) {
			remaining := make([]entity.Tile, 0, len(tiles)-1)
			remaining = append(remaining, tiles[:index]...)
			remaining = append(remaining, tiles[index+1:]...)
			return remaining, true
		}
	}
	return tiles, false
}

func copyTiles(tiles []entity.Tile) []entity.Tile {
	if tiles == nil {
		return nil
	}
	return append([]entity.Tile(nil), tiles...)
}

func meldTiles(melds []entity.Meld) []entity.Tile {
	tiles := make([]entity.Tile, 0, len(melds)*4)
	for _, meld := range melds {
		tiles = append(tiles, meld.Tiles...)
	}
	return tiles
}

func countMeldTiles(melds []entity.Meld) [tileKindCount]int {
	var counts [tileKindCount]int
	for _, meld := range melds {
		for _, tile := range meld.Tiles {
			if tile.Valid() {
				counts[kindIndex(tile)]++
			}
		}
	}
	return counts
}

func exposedMeldCount(melds []entity.Meld) int {
	count := 0
	for _, meld := range melds {
		if meld.Kind != constant.MeldKindKongConcealed {
			count++
		}
	}
	return count
}
