package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/rule"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/arena"
)

const (
	validationOffset = int64(1_000_000)
	testOffset       = int64(2_000_000)
	h2hOffset        = int64(3_000_000)
)

type report struct {
	Mode                 string        `json:"mode"`
	Opponent             string        `json:"opponent"`
	PoolID               string        `json:"pool_id"`
	PoolSpec             string        `json:"pool_spec"`
	PoolFingerprint      string        `json:"pool_fingerprint"`
	CandidateFingerprint string        `json:"candidate_fingerprint"`
	Workers              int           `json:"workers"`
	Seeds                int           `json:"seeds"`
	SeedOffset           int64         `json:"seed_offset"`
	Opening              string        `json:"opening"`
	ReplaceSeats         []int         `json:"replace_seats,omitempty"`
	Deterministic        bool          `json:"deterministic"`
	SessionHands         int           `json:"session_hands,omitempty"`
	Bootstrap            string        `json:"bootstrap"`
	Selection            string        `json:"selection"`
	MinEffect            float64       `json:"min_effect"`
	MaxP95MS             float64       `json:"max_p95_ms"`
	MaxP99MS             float64       `json:"max_p99_ms"`
	TrainSeeds           int           `json:"train_seeds"`
	ValSeeds             int           `json:"val_seeds"`
	TestSeeds            int           `json:"test_seeds"`
	StartedAt            string        `json:"started_at"`
	FinishedAt           string        `json:"finished_at"`
	ElapsedMS            float64       `json:"elapsed_ms"`
	BaseConfig           bot.Config    `json:"base_config"`
	Evaluations          []*Evaluation `json:"evaluations"`
	Primary              *Evaluation   `json:"primary,omitempty"`
	BestValidation       *Evaluation   `json:"best_validation,omitempty"`
	BestConfig           *bot.Config   `json:"best_config,omitempty"`
}

type candidateOverlay struct {
	name string
	path string
}

func main() {
	mode := flag.String("mode", "sweep", "sweep|search|ablate|validate|h2h|eval")
	workers := flag.Int("workers", runtime.NumCPU(), "parallel workers")
	trainSeeds := flag.Int("train-seeds", 80, "train seed count for sweep")
	valSeeds := flag.Int("val-seeds", 120, "validation seed count for search/ablate")
	testSeeds := flag.Int("test-seeds", 400, "held-out test seed count for validate")
	iterations := flag.Int("iterations", 60, "random search iterations")
	configPath := flag.String("config", "", "candidate config JSON overlay")
	configBase := flag.String("config-base", "", "candidate base config: production|balanced_v10|balanced_v9|balanced_v8|balanced_v7|balanced_v6|balanced_v5|balanced_v4|balanced_v3|human_like|default|<path>")
	out := flag.String("out", "bot-tune-report.json", "report output path")
	opponentsSpec := flag.String("opponents", "", "comma-separated seat specs: mechanical|efficiency|production|balanced_v10|balanced_v9|balanced_v8|balanced_v7|balanced_v6|balanced_v5|balanced_v4|balanced_v3|balanced_v2|human_like|aggressive|defensive|high_fan|configured:<path>; h2h defaults to production vs production")
	opponentName := flag.String("opponent", "", "legacy alias for -opponents")
	poolConfigPath := flag.String("pool-config", "", "legacy opponent config for -opponent configured")
	seeds := flag.Int("seeds", 2000, "h2h/eval seed count")
	seedOffset := flag.Int64("seed-offset", h2hOffset, "h2h/eval seed offset")
	replaceSeats := flag.String("replace-seats", "", "one grouped candidate lineup on these zero-based seats, e.g. 0,1,2")
	sessionHands := flag.Int("session-hands", 0, "hands per session for eval/h2h (0=per-hand games); requires -replace-seats")
	opening := flag.String("opening", string(arena.OpeningPhysical), "opening phases: physical|legacy")
	deterministic := flag.Bool("deterministic", false, "deterministic decision budget (default true unless set)")
	bootstrapMode := flag.String("bootstrap", "seed", "bootstrap method: seed|iid")
	bootstrapIters := flag.Int("bootstrap-iterations", 2000, "bootstrap iterations")
	minEffect := flag.Float64("min-effect", 0, "minimum paired mean effect for adoption")
	maxP95 := flag.Float64("max-p95-ms", 0, "p95 latency guard in ms (0=off)")
	maxP99 := flag.Float64("max-p99-ms", 0, "p99 latency guard in ms (0=off)")
	adopt := flag.Bool("adopt", false, "apply the adoption gate in eval mode")
	progressEvery := flag.Int("progress-every", 0, "log every N seeds (0=off)")
	dumpSeedDiffs := flag.String("dump-seed-diffs", "", "write per-seed diffs JSONL (multiple eval candidates add a name before the extension)")
	selection := flag.String("selection", "lower", "sweep/search selection: lower|composite")
	robustness := flag.Bool("robustness", true, "h2h also evaluates efficiency, mechanical and league pools")
	var candidateOverlays []candidateOverlay
	flag.Func("candidate", "eval candidate as name=JSON-path (repeatable, uses the same base and opponents)", func(spec string) error {
		name, path, ok := strings.Cut(spec, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" || path == "" {
			return fmt.Errorf("expected name=JSON-path")
		}
		for _, existing := range candidateOverlays {
			if existing.name == name {
				return fmt.Errorf("duplicate candidate %q", name)
			}
		}
		candidateOverlays = append(candidateOverlays, candidateOverlay{name: name, path: path})
		return nil
	})
	compareDefault := flag.Bool("compare-default", true, "validate mode also evaluates DefaultConfig")
	skipEfficiency := flag.Bool("skip-efficiency", false, "validate mode skips the efficiency pool")
	flag.Parse()

	explicit := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	deterministicBenchmark := true
	if explicit["deterministic"] {
		deterministicBenchmark = *deterministic
	}
	openingMode := arena.OpeningMode(*opening)
	if openingMode != arena.OpeningPhysical && openingMode != arena.OpeningLegacy {
		log.Fatalf("unknown opening %q", *opening)
	}
	if *selection != "lower" && *selection != "composite" {
		log.Fatalf("unknown selection %q", *selection)
	}
	if *bootstrapMode != "seed" && *bootstrapMode != "iid" {
		log.Fatalf("unknown bootstrap method %q", *bootstrapMode)
	}
	switch *mode {
	case "sweep", "search", "ablate", "validate", "h2h", "eval":
	default:
		log.Fatalf("unknown mode %q", *mode)
	}

	if len(candidateOverlays) > 0 && *mode != "eval" {
		log.Fatal("-candidate requires -mode eval")
	}

	replacements, err := parseReplaceSeats(*replaceSeats)
	if err != nil {
		log.Fatalf("replace seats: %v", err)
	}
	if *sessionHands < 0 {
		log.Fatalf("session hands must be non-negative")
	}
	if *sessionHands > 0 {
		if *mode != "eval" && *mode != "h2h" {
			log.Fatalf("-session-hands requires -mode eval or h2h")
		}
		if len(replacements) == 0 {
			log.Fatalf("-session-hands requires -replace-seats")
		}
	}

	base, err := resolveCandidateBase(*mode, *configBase, *configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if deterministicBenchmark {
		base.Budget.Deterministic = true
	}
	if err := base.Validate(); err != nil {
		log.Fatalf("candidate config invalid: %v", err)
	}

	rules := rule.NewSichuan()
	pool, err := resolvePool(*mode, *opponentsSpec, *opponentName, *poolConfigPath)
	if err != nil {
		log.Fatalf("opponent pool: %v", err)
	}
	pool.deterministic = deterministicBenchmark
	if err := validatePool(pool); err != nil {
		log.Fatalf("opponent pool invalid: %v", err)
	}

	runner := newRunner(rules, *workers)
	runner.opening = openingMode
	runner.replaceSeats = replacements
	runner.handsPerSeed = *sessionHands
	runner.bootstrapIterations = *bootstrapIters
	runner.bootstrapMethod = *bootstrapMode
	runner.minEffect = *minEffect
	runner.maxP95MS = *maxP95
	runner.maxP99MS = *maxP99
	runner.selection = *selection
	runner.adoptionEnabled = *mode == "h2h" || (*mode == "eval" && *adopt)
	runner.progressEvery = *progressEvery

	started := time.Now()
	result := report{
		Mode:                 *mode,
		Opponent:             pool.name,
		PoolID:               pool.key(),
		PoolSpec:             pool.specString(),
		PoolFingerprint:      pool.fingerprint(),
		CandidateFingerprint: base.Fingerprint(),
		Workers:              *workers,
		Seeds:                *seeds,
		SeedOffset:           *seedOffset,
		Opening:              string(openingMode),
		ReplaceSeats:         replacements,
		Deterministic:        deterministicBenchmark,
		SessionHands:         *sessionHands,
		Bootstrap:            *bootstrapMode,
		Selection:            *selection,
		MinEffect:            *minEffect,
		MaxP95MS:             *maxP95,
		MaxP99MS:             *maxP99,
		TrainSeeds:           *trainSeeds,
		ValSeeds:             *valSeeds,
		TestSeeds:            *testSeeds,
		StartedAt:            started.Format(time.RFC3339),
		BaseConfig:           base,
	}

	switch *mode {
	case "sweep":
		evaluations, best, sweepErr := runSweep(runner, base, makeSeeds(*trainSeeds, 0), pool)
		if sweepErr != nil {
			log.Fatalf("sweep: %v", sweepErr)
		}
		result.Evaluations = evaluations
		result.BestConfig = &best
		validation, evalErr := runner.evaluate("best/validation", best,
			makeSeeds(*valSeeds, validationOffset), pool)
		if evalErr != nil {
			log.Fatalf("best validation: %v", evalErr)
		}
		logEval(validation)
		result.BestValidation = validation
	case "search":
		evaluations, best, searchErr := runSearch(runner, base,
			makeSeeds(*valSeeds, validationOffset), pool, *iterations)
		if searchErr != nil {
			log.Fatalf("search: %v", searchErr)
		}
		result.Evaluations = evaluations
		result.BestConfig = &best
		result.BestValidation = evaluations[len(evaluations)-1]
	case "ablate":
		evaluations, ablateErr := runAblate(runner, base, makeSeeds(*valSeeds, validationOffset), pool)
		if ablateErr != nil {
			log.Fatalf("ablate: %v", ablateErr)
		}
		result.Evaluations = evaluations
	case "validate":
		testSeedsList := makeSeeds(*testSeeds, testOffset)
		tuned, evalErr := runner.evaluate("validate/tuned-vs-"+pool.name, base, testSeedsList, pool)
		if evalErr != nil {
			log.Fatalf("validate tuned: %v", evalErr)
		}
		logEval(tuned)
		result.Evaluations = append(result.Evaluations, tuned)
		if pool.name == "mechanical" && !*skipEfficiency {
			efficiency, evalErr := runner.evaluate("validate/tuned-vs-efficiency", base, testSeedsList,
				frozenEfficiencyPool())
			if evalErr != nil {
				log.Fatalf("validate tuned vs efficiency: %v", evalErr)
			}
			logEval(efficiency)
			result.Evaluations = append(result.Evaluations, efficiency)
		}
		if *compareDefault {
			defaultConfig := prepareBenchmarkConfig(bot.DefaultConfig(), deterministicBenchmark)
			baseline, evalErr := runner.evaluate("validate/default-vs-"+pool.name, defaultConfig,
				testSeedsList, pool)
			if evalErr != nil {
				log.Fatalf("validate default: %v", evalErr)
			}
			logEval(baseline)
			result.Evaluations = append(result.Evaluations, baseline)
			if pool.name == "mechanical" && !*skipEfficiency {
				defaultEfficiency, evalErr := runner.evaluate("validate/default-vs-efficiency",
					defaultConfig, testSeedsList, frozenEfficiencyPool())
				if evalErr != nil {
					log.Fatalf("validate default vs efficiency: %v", evalErr)
				}
				logEval(defaultEfficiency)
				result.Evaluations = append(result.Evaluations, defaultEfficiency)
			}
		}
	case "h2h":
		heldOut := makeSeeds(*seeds, *seedOffset)
		primary, evalErr := runner.runEvaluation("h2h/candidate", base, heldOut, pool)
		if evalErr != nil {
			log.Fatalf("h2h candidate: %v", evalErr)
		}
		logEval(primary)
		result.Primary = primary
		result.Evaluations = append(result.Evaluations, primary)
		if *dumpSeedDiffs != "" {
			if err := writeSeedDiffs(*dumpSeedDiffs, primary); err != nil {
				log.Fatalf("dump seed diffs: %v", err)
			}
			log.Printf("seed diffs written to %s", *dumpSeedDiffs)
		}
		reference := prepareBenchmarkConfig(bot.DefaultConfig(), deterministicBenchmark)
		defaultEval, evalErr := runner.runEvaluation("h2h/default-reference", reference, heldOut, pool)
		if evalErr != nil {
			log.Fatalf("h2h default reference: %v", evalErr)
		}
		logEval(defaultEval)
		result.Evaluations = append(result.Evaluations, defaultEval)
		if *robustness {
			robustnessPools := []opponentPool{
				frozenEfficiencyPool(),
				mechanicalPool(),
			}
			if league, leagueErr := defaultLeaguePool(); leagueErr == nil {
				robustnessPools = append(robustnessPools, league)
			}
			for _, robustPool := range robustnessPools {
				robustPool.deterministic = deterministicBenchmark
				evaluation, robustErr := runner.runEvaluation("h2h/robustness-"+robustPool.name, base, heldOut, robustPool)
				if robustErr != nil {
					log.Fatalf("h2h robustness %s: %v", robustPool.name, robustErr)
				}
				logEval(evaluation)
				result.Evaluations = append(result.Evaluations, evaluation)
			}
		}
	case "eval":
		evalSeeds := makeSeeds(*seeds, *seedOffset)
		if len(candidateOverlays) == 0 {
			candidateOverlays = []candidateOverlay{{name: "candidate-vs-" + pool.name}}
		}
		configs := make([]bot.Config, 0, len(candidateOverlays))
		for _, candidate := range candidateOverlays {
			config, loadErr := loadConfigInto(candidate.path, base)
			if loadErr != nil {
				log.Fatalf("load candidate %s: %v", candidate.name, loadErr)
			}
			configs = append(configs, config)
		}
		for index, candidate := range candidateOverlays {
			evaluation, evalErr := runner.runEvaluation("eval/"+candidate.name, configs[index], evalSeeds, pool)
			if evalErr != nil {
				log.Fatalf("eval: %v", evalErr)
			}
			logEval(evaluation)
			result.Evaluations = append(result.Evaluations, evaluation)
			if *dumpSeedDiffs != "" {
				path := *dumpSeedDiffs
				if len(candidateOverlays) > 1 {
					ext := filepath.Ext(path)
					path = strings.TrimSuffix(path, ext) + "." + url.PathEscape(candidate.name) + ext
				}
				if err := writeSeedDiffs(path, evaluation); err != nil {
					log.Fatalf("dump seed diffs: %v", err)
				}
				log.Printf("seed diffs written to %s", path)
			}
		}
		result.Primary = result.Evaluations[0]
	}

	finished := time.Now()
	result.FinishedAt = finished.Format(time.RFC3339)
	result.ElapsedMS = float64(finished.Sub(started)) / float64(time.Millisecond)
	if err := writeReport(*out, &result); err != nil {
		log.Fatalf("write report: %v", err)
	}
	if result.BestConfig != nil {
		configOut := strings.TrimSuffix(*out, filepath.Ext(*out)) + ".best-config.json"
		if err := writeJSON(configOut, result.BestConfig); err != nil {
			log.Fatalf("write best config: %v", err)
		}
		log.Printf("best config written to %s", configOut)
	}
	log.Printf("report written to %s", *out)
}

func parseReplaceSeats(spec string) ([]int, error) {
	if spec == "" {
		return nil, nil
	}
	parts := strings.Split(spec, ",")
	if len(parts) >= constant.SeatCount {
		return nil, fmt.Errorf("at least one seat must remain as an opponent")
	}
	seats := make([]int, 0, len(parts))
	seen := [constant.SeatCount]bool{}
	for _, part := range parts {
		seat, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || seat < 0 || seat >= constant.SeatCount {
			return nil, fmt.Errorf("invalid seat %q", part)
		}
		if seen[seat] {
			return nil, fmt.Errorf("repeated seat %d", seat)
		}
		seen[seat] = true
		seats = append(seats, seat)
	}
	return seats, nil
}

func resolveCandidateBase(mode, baseName, overlayPath string) (bot.Config, error) {
	if baseName == "" {
		if mode == "h2h" {
			baseName = "production"
		} else {
			baseName = "default"
		}
	}
	var base bot.Config
	switch baseName {
	case "production":
		base = arena.FrozenProductionConfig()
	case "balanced_v10", "balanced-v10", "v10":
		base = arena.FrozenBalancedV10Config()
	case "balanced_v9", "balanced-v9", "v9":
		base = arena.FrozenBalancedV9Config()
	case "human_like", "human-like":
		base = arena.FrozenHumanLikeConfig()
	case "balanced_v8", "balanced-v8", "v8":
		base = arena.FrozenBalancedV8Config()
	case "balanced_v7", "balanced-v7", "v7":
		base = arena.FrozenBalancedV7Config()
	case "balanced_v6", "balanced-v6", "v6":
		base = arena.FrozenBalancedV6Config()
	case "balanced_v5", "balanced-v5", "v5":
		base = arena.FrozenBalancedV5Config()
	case "balanced_v4", "balanced-v4", "v4":
		base = arena.FrozenBalancedV4Config()
	case "balanced_v3", "balanced-v3", "v3":
		base = arena.FrozenBalancedV3Config()
	case "default":
		base = bot.DefaultConfig()
	default:
		loaded, err := loadFullConfig(baseName)
		if err != nil {
			return bot.Config{}, err
		}
		base = loaded
	}
	if overlayPath == "" {
		return base, nil
	}
	return loadConfigInto(overlayPath, base)
}

func resolvePool(mode, spec, legacyName, legacyConfigPath string) (opponentPool, error) {
	if spec != "" && legacyName != "" {
		return opponentPool{}, fmt.Errorf("-opponents and -opponent cannot be used together")
	}
	if spec == "" && legacyName == "" {
		switch mode {
		case "h2h", "eval":
			spec = "production"
		default:
			spec = "mechanical"
		}
	}
	if spec == "" {
		spec = legacyName
	}
	parts := strings.Split(spec, ",")
	for index := range parts {
		parts[index] = strings.TrimSpace(parts[index])
	}
	if len(parts) == 1 {
		parts = []string{parts[0], parts[0], parts[0], parts[0]}
	}
	if len(parts) != 4 {
		return opponentPool{}, fmt.Errorf("need one or four seat specs, got %d", len(parts))
	}
	specs := make([]seatSpec, 0, 4)
	for _, part := range parts {
		seat, err := resolveSeatSpec(part, legacyConfigPath)
		if err != nil {
			return opponentPool{}, err
		}
		specs = append(specs, seat)
	}
	name := "league"
	if len(uniqueSeatNames(specs)) == 1 {
		name = specs[0].Name
	}
	return leaguePool(name, specs)
}

func resolveSeatSpec(part, legacyConfigPath string) (seatSpec, error) {
	switch {
	case part == "mechanical":
		return mechanicalSpec(), nil
	case part == "efficiency":
		return engineSpec("efficiency", arena.FrozenEfficiencyConfig()), nil
	case part == "production":
		return engineSpec("production", arena.FrozenProductionConfig()), nil
	case part == "balanced_v10", part == "balanced-v10", part == "v10":
		return engineSpec("balanced_v10", arena.FrozenBalancedV10Config()), nil
	case part == "balanced_v9", part == "balanced-v9", part == "v9":
		return engineSpec("balanced_v9", arena.FrozenBalancedV9Config()), nil
	case part == "human_like", part == "human-like":
		return engineSpec("human_like", arena.FrozenHumanLikeConfig()), nil
	case part == "balanced_v8", part == "balanced-v8", part == "v8":
		return engineSpec("balanced_v8", arena.FrozenBalancedV8Config()), nil
	case part == "balanced_v7", part == "balanced-v7", part == "v7":
		return engineSpec("balanced_v7", arena.FrozenBalancedV7Config()), nil
	case part == "balanced_v6", part == "balanced-v6", part == "v6":
		return engineSpec("balanced_v6", arena.FrozenBalancedV6Config()), nil
	case part == "balanced_v5", part == "balanced-v5", part == "v5":
		return engineSpec("balanced_v5", arena.FrozenBalancedV5Config()), nil
	case part == "balanced_v4", part == "balanced-v4", part == "v4":
		return engineSpec("balanced_v4", arena.FrozenBalancedV4Config()), nil
	case part == "balanced_v3", part == "balanced-v3", part == "v3":
		return engineSpec("balanced_v3", arena.FrozenBalancedV3Config()), nil
	case part == "balanced_v2", part == "v2":
		return engineSpec("balanced_v2", arena.FrozenBalancedV2Config()), nil
	case part == "aggressive":
		return engineSpec("aggressive", arena.FrozenAggressiveConfig()), nil
	case part == "defensive":
		return engineSpec("defensive", arena.FrozenDefensiveConfig()), nil
	case part == "high_fan":
		return engineSpec("high_fan", arena.FrozenHighFanConfig()), nil
	case part == "configured":
		if legacyConfigPath == "" {
			return seatSpec{}, fmt.Errorf("configured seat requires configured:<path> or -pool-config")
		}
		config, err := loadFullConfig(legacyConfigPath)
		if err != nil {
			return seatSpec{}, err
		}
		return engineSpec("configured", config), nil
	case strings.HasPrefix(part, "configured:"):
		path := strings.TrimPrefix(part, "configured:")
		if path == "" {
			return seatSpec{}, fmt.Errorf("configured seat requires a path")
		}
		config, err := loadFullConfig(path)
		if err != nil {
			return seatSpec{}, err
		}
		return engineSpec("configured", config), nil
	default:
		return seatSpec{}, fmt.Errorf("unknown seat spec %q", part)
	}
}

func uniqueSeatNames(specs []seatSpec) map[string]bool {
	names := make(map[string]bool, len(specs))
	for _, spec := range specs {
		names[spec.Name] = true
	}
	return names
}

func validatePool(pool opponentPool) error {
	for seat, spec := range pool.specs {
		if spec.Config == nil {
			continue
		}
		config := *spec.Config
		config.Budget.Deterministic = pool.deterministic
		if err := config.Validate(); err != nil {
			return fmt.Errorf("seat %d: %w", seat, err)
		}
	}
	return nil
}

func defaultLeaguePool() (opponentPool, error) {
	return leaguePool("league", []seatSpec{
		engineSpec("production", arena.FrozenProductionConfig()),
		engineSpec("aggressive", arena.FrozenAggressiveConfig()),
		engineSpec("defensive", arena.FrozenDefensiveConfig()),
		engineSpec("efficiency", arena.FrozenEfficiencyConfig()),
	})
}

func prepareBenchmarkConfig(config bot.Config, deterministic bool) bot.Config {
	config.Budget.Deterministic = deterministic
	return config
}

func loadFullConfig(path string) (bot.Config, error) {
	base := bot.DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return base, err
	}
	var header struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return base, err
	}
	// Older reports omit false feature flags, so use the defaults of their version.
	switch header.Version {
	case "balanced-v10":
		base = arena.FrozenBalancedV10Config()
	case "balanced-v9":
		base = arena.FrozenBalancedV9Config()
	case "human-like":
		base = arena.FrozenHumanLikeConfig()
	case "balanced-v8":
		base = arena.FrozenBalancedV8Config()
	case "balanced-v7":
		base = arena.FrozenBalancedV7Config()
	case "balanced-v6":
		base = arena.FrozenBalancedV6Config()
	case "balanced-v5":
		base = arena.FrozenBalancedV5Config()
	case "balanced-v4":
		base = arena.FrozenBalancedV4Config()
	case "balanced-v3":
		base = arena.FrozenBalancedV3Config()
	case "balanced-v2":
		base = arena.FrozenBalancedV2Config()
	}
	return decodeConfig(data, base)
}

func loadConfigInto(path string, base bot.Config) (bot.Config, error) {
	if path == "" {
		return base, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return base, err
	}
	return decodeConfig(data, base)
}

func decodeConfig(data []byte, base bot.Config) (bot.Config, error) {
	base = base.Clone()
	if err := json.Unmarshal(data, &base); err != nil {
		return base, err
	}
	if err := base.Validate(); err != nil {
		return base, err
	}
	return base, nil
}

func writeSeedDiffs(path string, evaluation *Evaluation) error {
	var builder strings.Builder
	encoder := json.NewEncoder(&builder)
	for _, diff := range evaluation.SeedDiffs {
		if err := encoder.Encode(diff); err != nil {
			return err
		}
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(builder.String()), 0o644)
}

func writeReport(path string, result *report) error {
	return writeJSON(path, result)
}

func writeJSON(path string, value interface{}) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
