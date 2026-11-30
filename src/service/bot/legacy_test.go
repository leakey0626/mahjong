package bot

func legacyConfig() Config {
	config := DefaultConfig()
	config.Version = "balanced-v8"
	config.WinPolicy = nil
	config.FanWeight = 4
	config.ClaimMargin = 2
	config.FanPotentialWeight = 4
	config.FanPotentialMaxShanten = 4
	config.Danger.ExactScale = 1
	config.Danger.PayoutScale = 0
	config.Danger.ExactWallThreshold = 0
	config.Endgame.DangerWeight = 0
	config.EnablePatternPayout = false
	config.PatternPayoutWeight = 0
	config.PatternPayoutMinWall = 0
	config.PatternPayoutMaxShanten = 0
	config.PatternPayoutCap = 0
	config.PatternTripletWeight = 0
	config.PatternSevenPairsWeight = 0
	config.PatternJingouWeight = 0
	config.PatternFlushWeight = 0
	config.EnableSuitSupply = false
	config.SuitSupplyScale = 0
	config.SuitSupplyCap = 0
	config.Claim.PatternPongBonus = 0
	return config
}
