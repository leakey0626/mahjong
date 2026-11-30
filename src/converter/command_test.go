package converter

import (
	"encoding/json"
	"testing"

	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

func TestRemoveBotCommandTarget(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want value.RemoveBotCommand
		code status_code.Code
	}{
		{
			name: "identity takes precedence",
			body: `{"kind":8,"bot_user_id":1000000000001,"seat_index":2}`,
			want: value.RemoveBotCommand{BotUserId: 1000000000001},
		},
		{
			name: "legacy seat",
			body: `{"kind":8,"seat_index":0}`,
			want: value.RemoveBotCommand{SeatIndex: 0},
		},
		{
			name: "missing target",
			body: `{"kind":8}`,
			code: status_code.ParamInvalid,
		},
		{
			name: "invalid explicit identity",
			body: `{"kind":8,"bot_user_id":0,"seat_index":2}`,
			code: status_code.ParamInvalid,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var request httpapi.CommandRequest
			if err := json.Unmarshal([]byte(tc.body), &request); err != nil {
				t.Fatal(err)
			}
			payload, err := ToCommandPayload(request)
			if tc.code != status_code.Success {
				if err == nil || err.Code() != tc.code {
					t.Fatalf("error = %v, want %d", err, tc.code)
				}
				return
			}
			if target, ok := payload.(*value.RemoveBotCommand); err != nil || !ok || *target != tc.want {
				t.Fatalf("payload = %+v, err = %v, want %+v", payload, err, tc.want)
			}
		})
	}
}

func TestReserveBotCommandTarget(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want value.ReserveBotCommand
		code status_code.Code
	}{
		{
			name: "identity takes precedence",
			body: `{"kind":14,"bot_user_id":1000000000001,"seat_index":2}`,
			want: value.ReserveBotCommand{BotUserId: 1000000000001},
		},
		{
			name: "seat",
			body: `{"kind":14,"seat_index":3}`,
			want: value.ReserveBotCommand{SeatIndex: 3},
		},
		{
			name: "missing target",
			body: `{"kind":14}`,
			code: status_code.ParamInvalid,
		},
		{
			name: "invalid explicit identity",
			body: `{"kind":14,"bot_user_id":0,"seat_index":2}`,
			code: status_code.ParamInvalid,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var request httpapi.CommandRequest
			if err := json.Unmarshal([]byte(tc.body), &request); err != nil {
				t.Fatal(err)
			}
			payload, err := ToCommandPayload(request)
			if tc.code != status_code.Success {
				if err == nil || err.Code() != tc.code {
					t.Fatalf("error = %v, want %d", err, tc.code)
				}
				return
			}
			if target, ok := payload.(*value.ReserveBotCommand); err != nil || !ok || *target != tc.want {
				t.Fatalf("payload = %+v, err = %v, want %+v", payload, err, tc.want)
			}
		})
	}
}

func TestFillBotsCommand(t *testing.T) {
	payload, err := ToCommandPayload(httpapi.CommandRequest{Kind: 15})
	if err != nil {
		t.Fatalf("fill bots command: %v", err)
	}
	if _, ok := payload.(*value.FillBotsCommand); !ok {
		t.Fatalf("payload = %T, want *value.FillBotsCommand", payload)
	}
}
