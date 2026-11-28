package bot

import (
	"context"
	"errors"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// TaskKind 是机器人当前需要做出的决策类型。
type TaskKind int64

const (
	TaskKindDingque TaskKind = 1
	TaskKindDiscard TaskKind = 2
)

// ErrNotImplemented 表示决策引擎尚未实现，调用方应走机械兜底。
var ErrNotImplemented = errors.New("bot decider is not implemented")

// Observation 是机器人可见的信息，绝不包含牌墙顺序与其他玩家手牌。
type Observation struct {
	TableId       string
	HandId        string
	Seat          int
	UserId        int64
	Phase         constant.HandPhase
	OwnTiles      []entity.Tile
	DingqueSuit   constant.Suit
	Discards      [constant.SeatCount][]entity.Tile
	WallRemaining int
	ActingSeat    int
	DealerSeat    int
}

// Decision 是机器人给出的决策；Kind 决定后续读取 Suit 还是 Tile。
type Decision struct {
	Kind  TaskKind
	Suit  constant.Suit
	Tile  entity.Tile
	Claim value.ClaimOption
}

// Decider 是机器人决策引擎的边界。
type Decider interface {
	Decide(ctx context.Context, observation Observation) (Decision, error)
}

// Stub 是本期使用的未实现决策引擎。
type Stub struct{}

// NewStub 返回永远返回 ErrNotImplemented 的决策引擎。
func NewStub() *Stub {
	return &Stub{}
}

// Decide 本期不做任何决策。
func (s *Stub) Decide(_ context.Context, _ Observation) (Decision, error) {
	return Decision{}, ErrNotImplemented
}
