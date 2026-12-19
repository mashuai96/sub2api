package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

type gatewayHealthReader interface {
	ReadGatewayHealth(context.Context, time.Time, time.Time) (json.RawMessage, error)
}

type gatewayHealthCache struct {
	mu      sync.Mutex
	entries map[int]GatewayHealth
}

type GatewayHealth struct {
	From    time.Time         `json:"from"`
	To      time.Time         `json:"to"`
	History json.RawMessage   `json:"history"`
	Since   time.Time         `json:"since"`
	Runtime map[string]uint64 `json:"runtime"`
	Audit   string            `json:"audit"`
}

func (s *OpsService) GatewayHealth(ctx context.Context, hours int) (GatewayHealth, error) {
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return GatewayHealth{}, err
	}
	reader, ok := s.opsRepo.(gatewayHealthReader)
	if !ok || hours != 1 && hours != 6 && hours != 24 {
		return GatewayHealth{}, errors.New("gateway health unavailable")
	}
	cache := &s.gatewayHealth
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return GatewayHealth{}, err
	}
	view := cache.entries[hours]
	now := time.Now().UTC()
	if view.To.IsZero() || now.Sub(view.To) > 30*time.Second {
		view.From = now.Add(-time.Duration(hours) * time.Hour)
		view.To = now
		query, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		data, err := reader.ReadGatewayHealth(query, view.From, view.To)
		if err != nil || !json.Valid(data) {
			return GatewayHealth{}, errors.New("gateway health query unavailable")
		}
		view.History = data
		view.Audit = "unknown"
		if s.settingRepo != nil {
			if values, e := s.settingRepo.GetMultiple(query, []string{SettingKeyRiskControlEnabled, SettingKeyContentModerationConfig}); e == nil {
				if cfg, e := parseContentModerationConfig(values[SettingKeyContentModerationConfig]); e == nil && cfg != nil {
					cfg = cfg.effectiveEngine(cfg.Engine)
					view.Audit = "disabled"
					if values[SettingKeyRiskControlEnabled] == "true" && cfg.Enabled {
						view.Audit = "missing"
						if len(cfg.apiKeys()) > 0 {
							view.Audit = "configured"
						}
					}
				}
			}
		}
		if cache.entries == nil {
			cache.entries = make(map[int]GatewayHealth)
		}
		cache.entries[hours] = view
	}
	view.Since = gatewayRuntimeSince
	view.Runtime = gatewayRuntimeSnapshot()

	return view, nil
}
