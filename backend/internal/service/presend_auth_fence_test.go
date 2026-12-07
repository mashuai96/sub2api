package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type presendAuthFenceRepo struct {
	OpenAIOAuthReauthRepository
	managed    bool
	connection *OpenAIAuthConnection
	err        error
	reads      int
}

func (r *presendAuthFenceRepo) ReadAuthConnectionFence(context.Context, int64, string) (bool, *OpenAIAuthConnection, error) {
	r.reads++
	return r.managed, r.connection, r.err
}

func TestPresendAuthFenceRevocationAndRotation(t *testing.T) {
	for _, change := range []string{"policy", "revision", "status", "refresh", "capabilities", "cooldown", "deleted", "error", "account", "connection"} {
		t.Run(change, func(t *testing.T) {
			c := &OpenAIAuthConnection{ID: "grant", AccountID: 7, Revision: 1, Status: "active", Capabilities: []string{"responses"}}
			r := &presendAuthFenceRepo{managed: true, connection: c}
			s := &OpenAIGatewayService{excelOAuthReauth: &OpenAIOAuthReauthService{repo: r}}
			a := &Account{ID: 7, Platform: PlatformOpenAI, AuthConnectionID: "grant", AuthConnectionRevision: 1}
			req, _ := http.NewRequest("POST", "http://synthetic.invalid/responses", nil)
			req.Header.Set("Cookie", "synthetic")
			require.NoError(t, s.fenceAuthConnectionEgress(context.Background(), req, a))
			require.Empty(t, req.Header.Get("Cookie"))
			switch change {
			case "policy":
				r.managed = false
			case "revision":
				c.Revision++
			case "status":
				c.Status = "disabled"
			case "refresh":
				c.RefreshState = "pending"
			case "capabilities":
				c.Capabilities = nil
			case "cooldown":
				until := time.Now().Add(time.Minute)
				c.CooldownUntil = &until
			case "deleted":
				r.connection = nil
			case "error":
				r.err = errors.New("unavailable")
			case "account":
				c.AccountID++
			case "connection":
				c.ID = "replaced"
			}
			require.Error(t, s.fenceAuthConnectionEgress(context.Background(), req, a))
			require.Equal(t, 2, r.reads)
		})
	}
}
