-- Observe SSE framing only. Never rewrite ngx.arg, log a payload or buffer an event.
local c = ngx.ctx
if c.ry_sse == false then return end
local function sample()
    if c.ry_sse == nil then
        c.ry_sse = ngx.var.host == "o2qudao.riyuexy.cc" and ngx.status == 200
            and (ngx.var.uri == "/responses" or ngx.var.uri == "/v1/responses")
            and ngx.req.get_method() == "POST"
            and (ngx.var.sent_http_content_type or ""):lower():find("^text/event%-stream") ~= nil
        if c.ry_sse then
            c.ry_head = ""
            local enc = (ngx.var.sent_http_content_encoding or ""):lower()
            c.ry_encoded = enc ~= "" and enc ~= "identity"
            ngx.var.ry_terminal = c.ry_encoded and "encoded" or "unseen"
        end
    end
    if not c.ry_sse then return end
    local function elapsed()
        return math.floor(1000 * (ngx.now() - ngx.req.start_time()) + 0.5)
    end
    local function observe(line)
        if line == "" or line == "\r" then
            if c.ry_work and c.ry_data then c.ry_work_ms = elapsed() end
            if c.ry_event and c.ry_data and not c.ry_end then
                if c.ry_work_ms then ngx.var.ry_last_work_ms = c.ry_work_ms end
                ngx.var.ry_terminal = c.ry_event
                ngx.var.ry_terminal_ms = elapsed()
                c.ry_end = true
            end
            c.ry_data, c.ry_event, c.ry_work = nil, nil, nil
            return
        end
        local tag = line:match("^event:%s*response%.([a-z_.]+)%s*$")
        if line:sub(1,5) == "data:" then
            if line:match("^data:%s*%S") then c.ry_data = true end
            tag = line:match('^data:%s*{%s*"type"%s*:%s*"response%.([a-z_.]+)"')
            if line:match("^data:%s*%[DONE%]%s*$") then tag = "done_marker" end
        end
        if tag == "output_text.delta" or tag == "function_call_arguments.delta"
            or tag == "custom_tool_call_input.delta" or tag == "output_item.done" then
            c.ry_work = true
        end
        if tag == "completed" or tag == "failed" or tag == "incomplete" or tag == "cancelled"
            or tag == "done" or tag == "done_marker" then c.ry_event = tag end
    end
    local b = ngx.arg[1] or ""
    if #b > 0 then
        c.ry_last_ms = elapsed()
        if not c.ry_started then
            c.ry_started = true
            ngx.var.ry_first_ms = c.ry_last_ms
        end
    end
    -- Do not decompress or infer a completion from an encoded stream.
    if not c.ry_encoded and not c.ry_end then
        local i = 1
        while i <= #b and not c.ry_end do
            local stop = b:find("\n", i, true)
            local last = (stop or (#b + 1)) - 1
            local head = c.ry_head
            if #head < 80 then head = head .. b:sub(i, math.min(last, i + 79 - #head)) end
            if not stop then c.ry_head = head; break end
            observe(head)
            c.ry_head = ""
            i = stop + 1
        end
    end
    if ngx.arg[2] then
        if c.ry_last_ms then ngx.var.ry_last_ms = c.ry_last_ms end
        if c.ry_work_ms then ngx.var.ry_last_work_ms = c.ry_work_ms end
        ngx.var.ry_eof_ms = elapsed()
    end

end
if not pcall(sample) then
    c.ry_sse = false
    ngx.log(ngx.WARN, "ry SSE frame observer disabled for request")
end
