package server

import (
	"context"

	"mahjong/src/constant"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/service/bot"
)

type systemBotDecider struct {
	profiles     *botprofile.Store
	sTier        bot.Decider
	balanced     *bot.Engine
	handBuilding *bot.Engine
	basic        *bot.Engine
}

func newSystemBotDecider(profiles *botprofile.Store, sTier bot.Decider, balanced *bot.Engine) *systemBotDecider {
	handBuilding := bot.DefaultConfig()
	handBuilding.Fan = 1.35
	handBuilding.Pure = 2.60
	handBuilding.Pairs = 1.10
	handBuilding.TripletFollow = 1.65
	handBuilding.Defense = 0.04
	handBuilding.EVRisk = 0.16

	return &systemBotDecider{
		profiles:     profiles,
		sTier:        sTier,
		balanced:     balanced,
		handBuilding: bot.NewBalancedEngine(handBuilding),
		basic:        newBasicBotEngine(),
	}
}

func newBasicBotEngine() *bot.Engine {
	config := bot.DefaultConfig()
	config.Fan = 0.75
	config.Pure = 1.40
	config.Pairs = 0.45
	config.TripletOpen = 0.55
	config.TripletFollow = 0.65
	config.Fan3Wait = 0.80
	config.OpeningRoutes = 0.45
	config.ExchangeRoute = 0.07
	config.RouteLookahead = 0
	config.RouteActions = 0.25
	config.SelfDrawMaxMultiplier = 0
	config.Defense = 0.16
	config.EVRisk = 0.68

	// Use the calibrated adaptive search for ordinary discards.
	return bot.NewCalibratedDiscardSearchEngine(config, bot.DefaultDiscardDefenseCalibration)
}

func (d *systemBotDecider) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	profile := d.profiles.ByUserId(observation.UserId)
	if profile != nil {
		switch profile.Tier {
		case constant.BotTierS:
			return d.sTier.Decide(ctx, observation)
		case constant.BotTierA:
			return d.basic.Decide(ctx, observation)
		case constant.BotTierB:
			return d.handBuilding.Decide(ctx, observation)
		}
	}
	return d.balanced.Decide(ctx, observation)
}
