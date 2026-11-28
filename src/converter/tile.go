package converter

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/protocol/httpapi"
)

func toTileDTO(tile entity.Tile) httpapi.TileDTO {
	return httpapi.TileDTO{Suit: int64(tile.Suit), Rank: int64(tile.Rank)}
}

func toTilesDTO(tiles []entity.Tile) []httpapi.TileDTO {
	result := make([]httpapi.TileDTO, 0, len(tiles))
	for _, tile := range tiles {
		result = append(result, toTileDTO(tile))
	}
	return result
}

func toEntityTile(tile *httpapi.TileDTO) entity.Tile {
	if tile == nil {
		return entity.Tile{}
	}
	return entity.Tile{Suit: constant.Suit(tile.Suit), Rank: constant.Rank(tile.Rank)}
}
