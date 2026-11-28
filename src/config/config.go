package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"mahjong/src/domain/entity"
	"mahjong/src/kit/fileutil"
)

// Loader 从本地配置文件读取牌桌配置；文件不存在时生成默认配置。
type Loader struct {
	path string
}

// NewLoader 返回指定配置文件的加载器。
func NewLoader(path string) *Loader {
	return &Loader{path: path}
}

// Load 每次调用都重新读取配置文件，配置修改在下一桌生效。
func (l *Loader) Load() (*entity.TableConfig, error) {
	data, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		cfg := Default()
		if vErr := validate(cfg); vErr != nil {
			return nil, fmt.Errorf("invalid default config: %w", vErr)
		}
		encoded, mErr := json.MarshalIndent(cfg, "", "  ")
		if mErr != nil {
			return nil, fmt.Errorf("encode default config: %w", mErr)
		}
		encoded = append(encoded, '\n')
		if wErr := fileutil.WriteAtomic(l.path, encoded, 0o644); wErr != nil {
			return nil, fmt.Errorf("write default config %s: %w", l.path, wErr)
		}
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", l.path, err)
	}

	cfg := &entity.TableConfig{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", l.path, err)
	}
	if err := validate(cfg); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", l.path, err)
	}
	return cfg, nil
}

// Default 返回默认牌桌配置。
func Default() *entity.TableConfig {
	return &entity.TableConfig{
		ActionTimeoutSeconds:           15,
		DingqueTimeoutSeconds:          15,
		AutoStartDelaySeconds:          3,
		DisconnectLeaveSeconds:         120,
		PendingLeaveActionDelaySeconds: 1,
		DisconnectScanIntervalSeconds:  10,
		EnableBots:                     true,
	}
}

func validate(cfg *entity.TableConfig) error {
	switch {
	case cfg.ActionTimeoutSeconds <= 0:
		return errors.New("action_timeout_seconds must be positive")
	case cfg.DingqueTimeoutSeconds <= 0:
		return errors.New("dingque_timeout_seconds must be positive")
	case cfg.AutoStartDelaySeconds < 0:
		return errors.New("auto_start_delay_seconds must not be negative")
	case cfg.DisconnectLeaveSeconds <= 0:
		return errors.New("disconnect_leave_seconds must be positive")
	case cfg.PendingLeaveActionDelaySeconds <= 0:
		return errors.New("pending_leave_action_delay_seconds must be positive")
	case cfg.DisconnectScanIntervalSeconds <= 0:
		return errors.New("disconnect_scan_interval_seconds must be positive")
	}
	return nil
}
