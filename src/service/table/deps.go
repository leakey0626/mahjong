package table

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	randv2 "math/rand/v2"
	"time"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/manager/dal/txn"
	"mahjong/src/service/bot"
)

// Deps 是牌桌服务的外部依赖，生产实现由启动模块注入。
type Deps struct {
	Now          func() int64
	BotDelay     func() time.Duration
	DiceHold     func() time.Duration
	NowTime      func() time.Time
	TickInterval time.Duration
	LoadConfig   func() (*entity.TableConfig, error)
	NewWall      func() (*entity.Wall, value.Error)
	RollDice     func() ([2]int, value.Error)
	NewTableId   func() string
	TableIdFloor uint64
	NewHandId    func() string
	NewStintId   func() string

	Rules       rule.Engine
	BotDecider  bot.Decider
	HintDecider bot.Decider
	HintBudget  time.Duration
	BotAdvanced bool
	BotProfiles *botprofile.Store
	LoadUsers   func(ctx context.Context, userIds []int64) (map[int64]*entity.User, value.Error)

	CreateStint func(ctx context.Context, param txn.StintCreateParam) value.Error
	SettleHand  func(ctx context.Context, param txn.HandSettleParam) (map[int64]int64, value.Error)
	CloseStint  func(ctx context.Context, param txn.StintCloseParam) value.Error
	CloseTable  func(ctx context.Context, param txn.TableCloseParam) value.Error
}

func (d Deps) withDefaults() Deps {
	if d.NowTime == nil {
		d.NowTime = time.Now
	}
	if d.Now == nil {
		d.Now = func() int64 { return d.NowTime().Unix() }
	}
	if d.TickInterval <= 0 {
		d.TickInterval = 250 * time.Millisecond
	}
	if d.HintBudget <= 0 {
		d.HintBudget = defaultActionHintBudget
	}
	if d.BotDelay == nil {
		d.BotDelay = func() time.Duration {
			return 500*time.Millisecond + time.Duration(randv2.IntN(501))*time.Millisecond
		}
	}
	if d.DiceHold == nil {
		d.DiceHold = func() time.Duration { return 1500 * time.Millisecond }
	}
	if d.NewHandId == nil {
		d.NewHandId = func() string { return newId("hand", d.Now()) }
	}
	if d.NewStintId == nil {
		d.NewStintId = func() string { return newId("stint", d.Now()) }
	}
	if d.NewWall == nil {
		d.NewWall = func() (*entity.Wall, value.Error) {
			wall := entity.NewWall()
			if err := wall.Shuffle(); err != nil {
				return nil, status_code.InternalError.WithError(err)
			}
			return wall, nil
		}
	}
	if d.RollDice == nil {
		d.RollDice = func() ([2]int, value.Error) {
			var dice [2]int
			for index := range dice {
				value, err := rand.Int(rand.Reader, big.NewInt(6))
				if err != nil {
					return dice, status_code.InternalError.WithError(err)
				}
				dice[index] = int(value.Int64()) + 1
			}
			return dice, nil
		}
	}
	if d.LoadConfig == nil {
		d.LoadConfig = func() (*entity.TableConfig, error) {
			return nil, errors.New("config loader is not configured")
		}
	}
	if d.Rules == nil {
		d.Rules = rule.NewStub()
	}
	if d.BotDecider == nil {
		d.BotDecider = bot.NewStub()
	}
	if d.BotProfiles == nil {
		d.BotProfiles = botprofile.New()
	}
	if d.LoadUsers == nil {
		d.LoadUsers = func(context.Context, []int64) (map[int64]*entity.User, value.Error) {
			return map[int64]*entity.User{}, nil
		}
	}
	if d.CreateStint == nil {
		d.CreateStint = func(context.Context, txn.StintCreateParam) value.Error {
			return status_code.InternalError.ToError("persistence is not configured")
		}
	}
	if d.SettleHand == nil {
		d.SettleHand = func(context.Context, txn.HandSettleParam) (map[int64]int64, value.Error) {
			return nil, status_code.InternalError.ToError("persistence is not configured")
		}
	}
	if d.CloseStint == nil {
		d.CloseStint = func(context.Context, txn.StintCloseParam) value.Error {
			return status_code.InternalError.ToError("persistence is not configured")
		}
	}
	if d.CloseTable == nil {
		d.CloseTable = func(context.Context, txn.TableCloseParam) value.Error {
			return status_code.InternalError.ToError("persistence is not configured")
		}
	}
	return d
}
