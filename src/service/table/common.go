package table

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/service/bot"
)

// Error 是服务层统一的业务错误类型。
type Error = value.Error

// Callbacks 是 actor 向管理器通知状态变化的最小回调集合。
type Callbacks struct {
	OnSeatChanged func(userId int64, tableId string, seated bool)
	OnMeta        func(tableId string, meta Meta)
	OnClosed      func(tableId string, end value.TableEndView)
}

type internalKind int

const (
	internalKindBotDecision internalKind = iota + 1
	internalKindPreparation
	internalKindActionHint
)

type internalEvent struct {
	kind     internalKind
	key      string
	handId   string
	phase    constant.HandPhase
	seat     int
	turnSeq  int64
	task     bot.TaskKind
	windowId string
	deadline int64
	decision bot.Decision
	err      error
	hint     *actionHintTurn
}

type commandRecord struct {
	payload value.CommandPayload
	result  value.CommandResult
	err     value.Error
}

var idCounter atomic.Uint64

func newId(prefix string, now int64) string {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%s-%d-%d", prefix, now, idCounter.Add(1))
	}
	return fmt.Sprintf("%s-%d-%s", prefix, now, hex.EncodeToString(buf[:]))
}
