package repository

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAuthProjectionSingleStatement(t *testing.T) {
	for _, mode := range []string{"ok", "no_override", "no_owner", "no_group", "not_found", "query_error", "bad_key", "bad_policy", "truncated", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			repo := newAPIKeyRepositoryWithSQL(nil, db)
			key := `{"id":7,"user_id":8,"group_id":9,"status":"active","quota":12,"quota_used":3,"concurrency_limit":2,"allow_long_context":false,"context_token_limit":600,"ip_whitelist":["192.0.2.0/24"],"ip_blacklist":["192.0.2.5"]}`
			var user any = `{"id":8,"subsite_id":23,"status":"active","role":"user","balance":20,"restrict_public_groups":true,"rpm_limit":10}`
			var group any = `{"id":9,"platform":"openai","status":"active","profit_control_enabled":true,"profit_min_margin":0.2,"force_openai_fast":true,"free_openai_fast":true}`
			var override any = int64(0)
			denied := `["private-model"]`
			switch mode {
			case "no_override":
				override = nil
			case "no_owner":
				user = nil
			case "no_group":
				group = nil
			case "bad_key":
				key = `{`
			case "bad_policy":
				denied = `{"not":"an array"}`
			}
			rows := sqlmock.NewRows([]string{"key", "user", "group", "allowed", "extra", "denied", "rpm"})
			if mode != "not_found" {
				rows.AddRow(key, user, group, `[9,10]`, `[11]`, denied, override)
			}
			if mode == "truncated" || mode == "duplicate" {
				rows.AddRow(key, user, group, `[]`, `[]`, `[]`, nil)
				if mode == "truncated" {
					rows.RowError(1, errors.New("stream lost"))
				}
			}
			query := mock.ExpectQuery(regexp.QuoteMeta(apiKeyAuthProjectionSQL)).WithArgs("synthetic-only-key")
			if mode == "query_error" {
				query.WillReturnError(errors.New("unavailable"))
			} else {
				query.WillReturnRows(rows).RowsWillBeClosed()
			}
			collector := requesttiming.New(time.Now(), 0)
			ctx := requesttiming.With(context.Background(), collector)
			got, err := repo.GetByKeyForAuthProjection(ctx, "synthetic-only-key")
			switch mode {
			case "not_found", "query_error", "bad_key", "bad_policy", "truncated", "duplicate":
				require.Error(t, err)
				require.Nil(t, got, "never authorize a partial projection")
				if mode == "not_found" {
					require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
				}
			default:
				require.NoError(t, err)
				require.True(t, got.GroupPolicyRead)
				require.Empty(t, got.Key.Key, "do not return credential data")
				require.Equal(t, []int64{9, 11}, got.Key.GroupIDs)
				require.Equal(t, []string{"192.0.2.5"}, got.Key.IPBlacklist)
				require.Equal(t, 600, got.Key.ContextTokenLimit)
				if mode == "no_owner" {
					require.Nil(t, got.Key.User)
				} else {
					require.NotNil(t, got.Key.User.SubsiteID)
					require.EqualValues(t, 23, *got.Key.User.SubsiteID)
					require.Equal(t, []string{"private-model"}, got.Key.User.UserGroupDeniedModels)
					require.EqualValues(t, 9, got.Key.User.UserGroupRPMOverrideGroupID)
					if mode == "no_override" {
						require.Nil(t, got.Key.User.UserGroupRPMOverride)
					} else {
						require.Zero(t, *got.Key.User.UserGroupRPMOverride)
					}
				}
				if mode == "no_group" {
					require.Nil(t, got.Key.Group)
				} else {
					require.True(t, got.Key.Group.ProfitControlEnabled)
				}
			}
			collector.Finish(200, false)
			collector.WhenFinished(func(s requesttiming.Snapshot) {
				require.Equal(t, 1, s.IO["sql_auth_projection"].Calls)
				raw, err := json.Marshal(s)
				require.NoError(t, err)
				require.NotContains(t, string(raw), "synthetic-only-key")
			})
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestAuthProjectionMatchesLegacyFieldWhitelist(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "api_key_repo.go", nil, 0)
	require.NoError(t, err)
	var legacy *ast.FuncDecl
	for _, decl := range file.Decls {
		if f, ok := decl.(*ast.FuncDecl); ok && f.Name.Name == "getByKeyForAuthLegacy" {
			legacy = f
		}
	}
	require.NotNil(t, legacy)
	for pkg, projected := range map[string][]string{"apikey": apiKeyAuthColumns, "user": apiKeyAuthUserColumns, "group": apiKeyAuthGroupColumns} {
		definitions, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "..", "ent", pkg, pkg+".go"), nil, 0)
		require.NoError(t, err)
		constants := map[string]string{}
		ast.Inspect(definitions, func(n ast.Node) bool {
			if v, ok := n.(*ast.ValueSpec); ok && len(v.Names) == 1 && len(v.Values) == 1 {
				if lit, ok := v.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					constants[v.Names[0].Name], _ = strconv.Unquote(lit.Value)
				}
			}
			return true
		})
		selected := map[string]bool{}
		ast.Inspect(legacy, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == pkg && strings.HasPrefix(sel.Sel.Name, "Field") {
					selected[constants[sel.Sel.Name]] = true
				}
			}
			return true
		})
		require.Len(t, selected, len(projected))
		for _, column := range projected {
			require.True(t, selected[column], "%s.%s missing from legacy contract", pkg, column)
		}
	}
	require.NotContains(t, apiKeyAuthColumns, "key")
	for _, secret := range []string{"password_hash", "totp_secret_encrypted"} {
		require.NotContains(t, apiKeyAuthUserColumns, secret)
	}
}
