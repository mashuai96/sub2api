package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type videoGroupPricingRepository struct {
	sql sqlExecutor
}

// NewVideoGroupPricingRepository 读取分组视频计费配置。
//
// Read only the pricing fields needed for an immutable task snapshot.
func NewVideoGroupPricingRepository(sqlDB *sql.DB) service.VideoGroupPricingRepository {
	return &videoGroupPricingRepository{sql: sqlDB}
}

func (r *videoGroupPricingRepository) GetVideoGroupPricing(ctx context.Context, groupID int64) (*service.VideoGroupPricing, error) {
	if groupID <= 0 {
		return nil, errors.New("group id is required")
	}
	query := `
		SELECT
			COALESCE(video_pricing_mode, 'per_second'),
			video_price_480p, video_price_720p, video_price_1080p,
			video_per_request_price_480p, video_per_request_price_720p, video_per_request_price_1080p,
			video_model_prices,
			video_rate_independent, video_rate_multiplier,
			COALESCE(video_max_inflight_per_user, 5), video_price_rules
		FROM groups
		WHERE id = $1 AND deleted_at IS NULL`

	rows, err := r.sql.QueryContext(ctx, query, groupID)
	if err != nil {
		return nil, fmt.Errorf("get video group pricing: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("get video group pricing: %w", err)
		}
		return nil, fmt.Errorf("group %d not found", groupID)
	}

	var (
		mode        string
		price480    sql.NullFloat64
		price720    sql.NullFloat64
		price1080   sql.NullFloat64
		perReq480   sql.NullFloat64
		perReq720   sql.NullFloat64
		perReq1080  sql.NullFloat64
		modelPrices []byte
		rules       []byte
		rateIndep   sql.NullBool
		rateMult    sql.NullFloat64
		maxInflight sql.NullInt64
	)
	if err := rows.Scan(
		&mode, &price480, &price720, &price1080,
		&perReq480, &perReq720, &perReq1080,
		&modelPrices, &rateIndep, &rateMult, &maxInflight, &rules,
	); err != nil {
		return nil, fmt.Errorf("scan video group pricing: %w", err)
	}

	pricing := &service.VideoGroupPricing{
		Mode:                 service.NormalizeVideoPricingModeOrDefault(mode),
		Price480P:            float64Ptr(price480),
		Price720P:            float64Ptr(price720),
		Price1080P:           float64Ptr(price1080),
		PerRequestPrice480P:  float64Ptr(perReq480),
		PerRequestPrice720P:  float64Ptr(perReq720),
		PerRequestPrice1080P: float64Ptr(perReq1080),
		RateIndependent:      rateIndep.Valid && rateIndep.Bool,
		MaxInflightPerUser:   int(maxInflight.Int64),
	}
	if rateMult.Valid {
		pricing.RateMultiplier = rateMult.Float64
	}
	if len(rules) > 0 {
		if err := json.Unmarshal(rules, &pricing.Rules); err != nil {
			return nil, err
		}
	}
	if err := service.ValidateVideoPriceRules(pricing.Rules); err != nil {
		return nil, err
	}
	if len(modelPrices) > 0 {
		var parsed map[string]map[string]float64
		if err := json.Unmarshal(modelPrices, &parsed); err == nil {
			pricing.ModelPrices = parsed
		}
	}
	return pricing, nil
}

func encodeVideoPriceRules(rules []service.VideoPriceRule) []map[string]any {
	data, _ := json.Marshal(rules)
	var out []map[string]any
	_ = json.Unmarshal(data, &out)
	if out == nil {
		return []map[string]any{}
	}
	return out
}

func encodeVideoPriceRulesJSON(rules []service.VideoPriceRule) []byte {
	if rules == nil {
		return []byte("[]")
	}
	data, _ := json.Marshal(rules) // Caller validates the finite numeric rule fields.
	return data
}

func (r *videoGroupPricingRepository) GetVideoModelPricing(ctx context.Context, groupID int64, model string) (*service.VideoGroupPricing, error) {
	base, err := r.GetVideoGroupPricing(ctx, groupID)
	if err != nil {
		return nil, err
	}
	rows, err := r.sql.QueryContext(ctx, `SELECT p.models, p.video_price_rules
	 FROM channel_model_pricing p
	 JOIN channels c ON c.id=p.channel_id AND c.status='active'
	 JOIN channel_groups cg ON cg.channel_id=c.id
	 JOIN groups g ON g.id=cg.group_id AND g.deleted_at IS NULL
	 WHERE cg.group_id=$1 AND p.platform=g.platform AND p.billing_mode='video'
	 AND jsonb_array_length(p.video_price_rules)>0 ORDER BY p.id`, groupID)
	if err != nil {
		return nil, fmt.Errorf("read channel video pricing: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var models, rules []byte
		if err := rows.Scan(&models, &rules); err != nil {
			return nil, err
		}
		p := service.ChannelModelPricing{BillingMode: service.BillingModeVideo}
		if err := json.Unmarshal(models, &p.Models); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rules, &p.VideoPriceRules); err != nil {
			return nil, err
		}
		if err := service.ValidateChannelVideoPricing(p); err != nil {
			return nil, err
		}
		for _, name := range p.Models {
			if strings.EqualFold(name, model) {
				return service.ApplyChannelVideoPricing(base, &p, model), nil
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return base, nil
}
func decodeVideoPriceRules(rules []map[string]any) []service.VideoPriceRule {
	data, _ := json.Marshal(rules)
	var out []service.VideoPriceRule
	_ = json.Unmarshal(data, &out)
	return out
}

func float64Ptr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	out := v.Float64
	return &out
}
