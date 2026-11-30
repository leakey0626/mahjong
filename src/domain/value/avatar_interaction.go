package value

import "mahjong/src/constant"

type AvatarInteractionCommand struct {
	InteractionKind string
	TargetUserId    int64
}

func (*AvatarInteractionCommand) commandKind() constant.CommandKind {
	return constant.CommandKindAvatarInteraction
}

type AvatarInteractionEvent struct {
	InteractionKind string
	SourceUserId    int64
	TargetUserId    int64
	SourceNickname  string
	TargetNickname  string
	SeatIndex       int
	OccurredAtMS    int64
	Text            string
}

func (*AvatarInteractionEvent) eventKind() constant.EventKind {
	return constant.EventKindAvatarInteraction
}
