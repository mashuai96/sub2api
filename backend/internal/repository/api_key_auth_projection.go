package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Keep these whitelists identical to the legacy auth projection. In particular
// no credential, password hash or TOTP material is selected from users.
var apiKeyAuthColumns = strings.Fields(`id user_id group_id name status model_mapping reasoning_effort
 allow_long_context context_token_limit ip_whitelist ip_blacklist quota quota_used expires_at
 rate_limit_5h concurrency_limit rate_limit_1d rate_limit_7d`)

var apiKeyAuthUserColumns = strings.Fields(`id email username status role balance concurrency
 balance_notify_enabled restrict_public_groups balance_notify_threshold_type balance_notify_threshold
 balance_notify_extra_emails total_recharged signup_source last_login_at last_active_at rpm_limit`)

var apiKeyAuthGroupColumns = strings.Fields(`id name platform is_exclusive status subscription_type rate_multiplier
 daily_limit_usd weekly_limit_usd monthly_limit_usd allow_image_generation allow_batch_image_generation
 image_count_billing image_rate_independent image_rate_multiplier image_price_1k image_price_2k image_price_4k
 video_rate_independent video_rate_multiplier video_price_480p video_price_720p video_price_1080p
 video_pricing_mode video_price_rules video_per_request_price_480p video_per_request_price_720p
 video_per_request_price_1080p video_max_inflight_per_user video_model_prices web_search_price_per_call
 search_price_per_1k audio_realtime_price_per_min audio_tts_price_per_million_chars audio_stt_price_per_hour
 long_context_pricing_enabled model_pricing claude_code_only fallback_group_id fallback_group_id_on_invalid_request
 stream_only codex_cli_only block_subagents model_routing_enabled model_routing mcp_xml_inject
 supported_model_scopes allow_messages_dispatch allow_live force_openai_fast force_openai_ultrafast
 force_openai_fast_oauth_only force_openai_ultrafast_oauth_only
 free_openai_fast free_openai_ultrafast default_mapped_model messages_dispatch_model_config model_allowlist
 codex_models_manifest_config rpm_limit max_reasoning_effort max_reasoning_effort_over_limit
 reasoning_effort_mappings peak_rate_enabled peak_start peak_end peak_rate_multiplier
 profit_control_enabled profit_min_margin profit_safety_buffer`)

var apiKeyAuthProjectionSQL = fmt.Sprintf(`SELECT row_to_json(k),row_to_json(u),row_to_json(g),
 COALESCE((SELECT json_agg(ug.group_id ORDER BY ug.group_id)
   FROM user_allowed_groups ug JOIN groups allowed ON allowed.id=ug.group_id AND allowed.deleted_at IS NULL
   WHERE ug.user_id=u.id),'[]'::json),
 COALESCE((SELECT json_agg(kg.group_id ORDER BY kg.group_id)
   FROM api_key_groups kg JOIN groups extra ON extra.id=kg.group_id AND extra.deleted_at IS NULL
   WHERE kg.api_key_id=k.id AND kg.group_id IS DISTINCT FROM k.group_id),'[]'::json),
 policy.denied_models,policy.rpm_override
 FROM (SELECT %s FROM api_keys WHERE key=$1 AND deleted_at IS NULL) k
 LEFT JOIN LATERAL (SELECT %s FROM users WHERE id=k.user_id AND deleted_at IS NULL) u ON true
 LEFT JOIN LATERAL (SELECT %s FROM groups WHERE id=k.group_id AND deleted_at IS NULL) g ON true
 LEFT JOIN user_group_rate_multipliers policy ON policy.user_id=k.user_id AND policy.group_id=k.group_id`,
	strings.Join(apiKeyAuthColumns, ","), strings.Join(apiKeyAuthUserColumns, ","), strings.Join(apiKeyAuthGroupColumns, ","))

func (r *apiKeyRepository) GetByKeyForAuthProjection(ctx context.Context, key string) (*service.APIKeyAuthProjection, error) {
	if r.sql == nil || !r.authProjection {
		value, err := r.getByKeyForAuthLegacy(ctx, key)
		return &service.APIKeyAuthProjection{Key: value}, err
	}
	executor := r.sql
	if tx := dbent.TxFromContext(ctx); tx != nil {
		executor = tx.Client()
	}
	rows, closeRows, err := observedQuery(ctx, executor, "sql_auth_projection", apiKeyAuthProjectionSQL, key)
	if err != nil {
		return nil, err
	}
	defer closeRows()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, service.ErrAPIKeyNotFound
	}
	var keyJSON, userJSON, groupJSON, allowedJSON, extraJSON, deniedJSON []byte
	var rpm sql.NullInt64
	if err := rows.Scan(&keyJSON, &userJSON, &groupJSON, &allowedJSON, &extraJSON, &deniedJSON, &rpm); err != nil {
		return nil, err
	}
	var entity *dbent.APIKey
	if err := json.Unmarshal(keyJSON, &entity); err != nil {
		return nil, err
	}
	if entity == nil || entity.ID <= 0 {
		return nil, errors.New("invalid authentication projection")
	}
	if len(userJSON) != 0 {
		if err := json.Unmarshal(userJSON, &entity.Edges.User); err != nil {
			return nil, err
		}
	}
	if len(groupJSON) != 0 {
		if err := json.Unmarshal(groupJSON, &entity.Edges.Group); err != nil {
			return nil, err
		}
	}
	value := apiKeyEntityToService(entity)
	var extra []int64
	if err := json.Unmarshal(extraJSON, &extra); err != nil {
		return nil, err
	}
	if value.GroupID != nil {
		value.GroupIDs = append(value.GroupIDs, *value.GroupID)
	}
	value.GroupIDs = append(value.GroupIDs, extra...)
	if value.User != nil {
		var allowed []int64
		if err := json.Unmarshal(allowedJSON, &allowed); err != nil {
			return nil, err
		}
		if len(allowed) > 0 {
			value.User.AllowedGroups = allowed
		}
		denied, err := decodeUserGroupDeniedModels(deniedJSON)
		if err != nil {
			return nil, err
		}
		value.User.UserGroupDeniedModels = denied
		if value.GroupID != nil && *value.GroupID > 0 {
			value.User.UserGroupRPMOverrideGroupID = *value.GroupID
			if rpm.Valid {
				n := int(rpm.Int64)
				if int64(n) != rpm.Int64 {
					return nil, errors.New("authentication RPM overflow")
				}
				value.User.UserGroupRPMOverride = &n
			}
		}
	}
	if rows.Next() {
		return nil, errors.New("ambiguous authentication projection")
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &service.APIKeyAuthProjection{Key: value, GroupPolicyRead: true}, nil
}
