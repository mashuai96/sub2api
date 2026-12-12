package repository

import (
	"context"
	"github.com/redis/go-redis/v9"
)

// Replace the head with a lease in one operation: failed/ambiguous delivery
// must not expose an earlier head as the current parent. A concurrent branch
// invalidates its sibling's lease instead of overwriting a newer result.
var acxReserve = redis.NewScript(`
local current=redis.call('GET',KEYS[1]) or ''
if string.sub(current,1,1)=='!' then redis.call('SET',KEYS[1],'!conflict','EX',1800);return {0,''} end
redis.call('SET',KEYS[1],'!'..ARGV[1],'EX',1800)
return {1,current}`)
var acxFinish = redis.NewScript(`
if redis.call('GET',KEYS[1])~='!'..ARGV[1] then return 0 end
if ARGV[2]=='' then redis.call('DEL',KEYS[1]) else redis.call('SET',KEYS[1],ARGV[2],'EX',1800) end
return 1`)

func (c *gatewayCache) ACXReserveHead(ctx context.Context, ns, lease string) (string, bool, error) {
	r, err := acxReserve.Run(ctx, c.rdb, []string{"acx_progress:v1:" + ns}, lease).Slice()
	if err != nil || len(r) != 2 {
		return "", false, err
	}
	parent, ok := r[1].(string)
	return parent, ok && r[0] == int64(1), nil
}
func (c *gatewayCache) ACXFinishHead(ctx context.Context, ns, lease, head string) error {
	return acxFinish.Run(ctx, c.rdb, []string{"acx_progress:v1:" + ns}, lease, head).Err()
}
