package server

import (
	"context"

	"mahjong/src/constant"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/service/bot"
)

type systemBotDecider struct {
	balanced     *bot.Engine
	handBuilding *bot.Engine
	fastAttack   *bot.Engine
}

func newSystemBotDecider(balanced *bot.Engine) *systemBotDecider {
	handBuilding := bot.DefaultConfig()
	handBuilding.Fan = 1.02
	handBuilding.Pure = 1.33
	handBuilding.Pairs = 1.10
	handBuilding.TripletFollow = 1.25

	fastAttack := bot.DefaultConfig()
	fastAttack.Distance = 1.50
	fastAttack.Acceptance = 0.72
	fastAttack.Pong = 0.24
	fastAttack.Kong = 1.30
	fastAttack.Pure = 0.85

	return &systemBotDecider{
		balanced:     balanced,
		handBuilding: bot.NewEngine(handBuilding),
		fastAttack:   bot.NewEngine(fastAttack),
	}
}

func (d *systemBotDecider) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	engine := d.balanced
	switch observation.UserId - constant.BotUserIDBase {
	case botprofile.BotIDCat, botprofile.BotIDPig:
		engine = d.handBuilding
	case botprofile.BotIDGoose, botprofile.BotIDBenben:
		engine = d.fastAttack
	}
	return engine.Decide(ctx, observation)
}
