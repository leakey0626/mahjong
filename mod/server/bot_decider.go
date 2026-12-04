package server

import (
	"context"

	"mahjong/src/constant"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/service/bot"
)

type systemBotDecider struct {
	profiles     *botprofile.Store
	settlement   bot.Decider
	balanced     *bot.Engine
	handBuilding *bot.Engine
}

func newSystemBotDecider(profiles *botprofile.Store, settlement bot.Decider, balanced *bot.Engine) *systemBotDecider {
	handBuilding := bot.DefaultConfig()
	handBuilding.Fan = 1.35
	handBuilding.Pure = 2.60
	handBuilding.Pairs = 1.10
	handBuilding.TripletFollow = 1.65

	return &systemBotDecider{
		profiles:     profiles,
		settlement:   settlement,
		balanced:     balanced,
		handBuilding: bot.NewBalancedEngine(handBuilding),
	}
}

func (d *systemBotDecider) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	profile := d.profiles.ByUserId(observation.UserId)
	if profile != nil {
		switch profile.Tier {
		case constant.BotTierS:
			return d.settlement.Decide(ctx, observation)
		case constant.BotTierB:
			return d.handBuilding.Decide(ctx, observation)
		}
	}
	return d.balanced.Decide(ctx, observation)
}
