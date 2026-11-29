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
	return config
}
