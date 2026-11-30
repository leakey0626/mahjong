package httpapi

type AvatarInteractionPayload struct {
	InteractionKind string `json:"interaction_kind"`
	SourceUserId    int64  `json:"source_user_id"`
	TargetUserId    int64  `json:"target_user_id"`
	SourceNickname  string `json:"source_nickname,omitempty"`
	TargetNickname  string `json:"target_nickname,omitempty"`
	SeatIndex       int    `json:"seat_index"`
	OccurredAtMS    int64  `json:"occurred_at_ms"`
	Text            string `json:"text,omitempty"`
}
