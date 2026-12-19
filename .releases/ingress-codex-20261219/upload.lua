-- Only the dedicated Codex HTTP/1.1 upload path. Let nginx read the native body.
if ngx.var.host ~= "o2qudao.riyuexy.cc" or ngx.req.get_method() ~= "POST"
    or ngx.req.http_version() ~= 1.1
    or (ngx.var.uri ~= "/responses" and ngx.var.uri ~= "/v1/responses")
    or not (ngx.var.http_user_agent or ""):lower():find("^codex[/_ %-]")
    or ngx.var.http_transfer_encoding or ngx.var.http_upgrade then
    return
end
local size = tonumber(ngx.var.content_length)
if not size or size < 262144 or size > 8388608 then return end

local grace, window, min_progress = 30, 45, 256 * 1024
local done = false
ngx.var.ry_receive = "reading"
local timer = ngx.thread.spawn(function()
    ngx.sleep(grace)
    local slow_windows = 0
    while not done do
        local before = tonumber(ngx.var.request_length)
        ngx.sleep(window)
        if done then return end
        local after = tonumber(ngx.var.request_length)
        if not before or not after then return end
        slow_windows = after - before < min_progress and slow_windows + 1 or 0
        if slow_windows >= 2 then
            ngx.var.ry_receive = "slow"
            return ngx.exec("@ry_upload_stalled")
        end
    end
end)
ngx.req.read_body()
done = true
ngx.thread.kill(timer)
ngx.var.ry_receive = "full"
ngx.var.ry_upload_ms = math.floor(1000 * (ngx.now() - ngx.req.start_time()) + 0.5)
