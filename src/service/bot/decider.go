package bot

import (
	"context"
	"errors"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// TaskKind 是机器人当前需要做出的决策类型。
type TaskKind int64

const (
	TaskKindDingque  TaskKind = 1
	TaskKindTurn     TaskKind = 2
	TaskKindClaim    TaskKind = 3
	TaskKindExchange TaskKind = 4
)

// TaskKindDiscard 兼容旧调度点，等同于自己回合的完整决策。
const TaskKindDiscard = TaskKindTurn

// ErrNotImplemented 表示决策引擎尚未实现，调用方应走机械兜底。
var ErrNotImplemented = errors.New("bot decider is not implemented")

// ErrNoDecision 表示当前 Observation 没有可执行的决策。
var ErrNoDecision = errors.New("bot has no decision for this observation")

// ObservedClaimWindow 是机器人本人在鸣牌窗口中可见的部分。
type ObservedClaimWindow struct {
	WindowId   string
	FromSeat   int
	Tile       entity.Tile
	TurnSeq    int64
	AfterKong  bool
	RobKong    bool
	Deadline   int64
	MyOptions  []entity.ClaimOption
	Responded  bool
	MyResponse constant.ClaimKind
}

// Observation 是机器人可见的信息，绝不包含牌墙顺序与其他玩家手牌。
type Observation struct {
	TableId           string
	HandId            string
	Seat              int
	UserId            int64
	Phase             constant.HandPhase
	TurnSeq           int64
	Deadline          int64
	WallRemaining     int
	ActingSeat        int
	DealerSeat        int
	ExchangeDirection constant.ExchangeDirection

	OwnTiles       []entity.Tile
	OwnDrawn       *entity.Tile
	OwnDingqueSuit constant.Suit
	OwnHasDingque  bool
	OwnAfterKong   bool
	TurnOptions    []entity.ClaimOption
	OwnMelds       []entity.Meld

	LastDiscard        *entity.Discard
	Discards           [constant.SeatCount][]entity.Tile
	Melds              [constant.SeatCount][]entity.Meld
	SeatDingqueSuit    [constant.SeatCount]constant.Suit
	SeatHasDingque     [constant.SeatCount]bool
	TileCounts         [constant.SeatCount]int
	Won                [constant.SeatCount]bool
	Revealed           [constant.SeatCount][]entity.Tile
	Scores             [constant.SeatCount]int64
	WinTiles           []entity.Tile
	Wins               []entity.Win
	CurrentClaimWindow *ObservedClaimWindow

	// DiscardHistory includes public discards removed from the rivers by a claim.
	DiscardHistory   []entity.Discard
	OwnSentTiles     []entity.Tile
	OwnReceivedTiles []entity.Tile
}

// Decision 是机器人给出的决策；Kind 决定适用的动作字段。
type Decision struct {
	Kind          TaskKind
	Suit          constant.Suit
	Tile          entity.Tile
	ClaimKind     constant.ClaimKind
	ExchangeTiles [constant.ExchangeTileCount]entity.Tile
}

// Decider 是机器人决策引擎的边界。
type Decider interface {
	Decide(ctx context.Context, observation Observation) (Decision, error)
}

// Stub 是未实现决策引擎。
type Stub struct{}

// NewStub 返回永远返回 ErrNotImplemented 的决策引擎。
func NewStub() *Stub {
	return &Stub{}
}

// Decide 不做任何决策。
func (s *Stub) Decide(_ context.Context, _ Observation) (Decision, error) {
	return Decision{}, ErrNotImplemented
}
