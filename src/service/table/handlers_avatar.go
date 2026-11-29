package table

import (
	"math/rand/v2"
	"slices"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

const (
	avatarGiftCooldown  = 5 * time.Second
	avatarEventLifetime = 4 * time.Second
)

var quickReplies = map[string][]string{
	"greet":     {"很高兴见到你！", "祝福你。"},
	"thanks":    {"谢谢。"},
	"goodbye":   {"再见。"},
	"praise":    {"打得不错。"},
	"mistake":   {"真是失误。", "那是个错误。"},
	"wow":       {"我的圣光啊！", "真棒！", "难以置信！"},
	"threat":    {"接受正义的制裁吧！", "你会后悔的！"},
	"criticism": {"这不胡闹吗！"},
	"advice":    {"建议别下。"},
}

func (a *Actor) handleAvatarInteraction(userId int64, payload *value.AvatarInteractionCommand) Error {
	_, source, err := a.seatedSeat(userId)
	if err != nil {
		return err
	}
	if payload == nil {
		return status_code.ParamInvalid.ToError("missing avatar interaction")
	}

	now := a.deps.NowTime()
	event := &value.AvatarInteractionEvent{
		InteractionKind: payload.InteractionKind,
		SourceUserId:    userId,
		OccurredAtMS:    now.UnixMilli(),
	}
	switch payload.InteractionKind {
	case "egg", "flower":
		if payload.TargetUserId <= 0 || payload.TargetUserId == userId {
			return status_code.ParamInvalid.ToError("avatar gift requires another player")
		}
		_, target, err := a.seatedSeat(payload.TargetUserId)
		if err != nil {
			return err
		}
		if now.Before(a.avatarGiftReadyAt[userId]) {
			return status_code.TooManyRequests.ToError("avatar gift is on cooldown")
		}
		for sender, readyAt := range a.avatarGiftReadyAt {
			if !now.Before(readyAt) {
				delete(a.avatarGiftReadyAt, sender)
			}
		}
		if a.avatarGiftReadyAt == nil {
			a.avatarGiftReadyAt = make(map[int64]time.Time)
		}
		a.avatarGiftReadyAt[userId] = now.Add(avatarGiftCooldown)
		event.TargetUserId = payload.TargetUserId
		a.projector.usersMu.RLock()
		event.SourceNickname, _ = a.projector.identity(userId, source.IsBot, a.projector.users)
		event.TargetNickname, _ = a.projector.identity(event.TargetUserId, target.IsBot, a.projector.users)
		a.projector.usersMu.RUnlock()
	default:
		lines := quickReplies[payload.InteractionKind]
		if len(lines) == 0 || payload.TargetUserId != 0 {
			return status_code.ParamInvalid.ToError("avatar greeting requires a valid interaction kind and no target")
		}
		event.TargetUserId = userId
		event.Text = lines[rand.IntN(len(lines))]
	}

	// Social events advance the poll cursor without invalidating a hand action's view sequence.
	a.bus.Publish(constant.EventKindAvatarInteraction, event, now.Unix())
	return nil
}

func (a *Actor) avatarEventsSince(sinceSeq int64) []value.Event {
	cutoff := a.deps.NowTime().Add(-avatarEventLifetime).UnixMilli()
	return slices.DeleteFunc(a.bus.Since(sinceSeq), func(event value.Event) bool {
		interaction, ok := event.Payload.(*value.AvatarInteractionEvent)
		return ok && interaction.OccurredAtMS <= cutoff
	})
}

func (a *Actor) avatarGiftCooldownMS(viewerId int64) int64 {
	return max(0, a.avatarGiftReadyAt[viewerId].Sub(a.deps.NowTime()).Milliseconds())
}
