location @ry_upload_stalled {
    internal;
    set $ry_receive slow;
    keepalive_timeout 0;
    default_type application/json;
    add_header Cache-Control "no-store" always;
    return 408 '{"error":{"type":"request_timeout","code":"upload_stalled","message":"Upload stalled before forwarding. Retry with a smaller context or a new connection."}}';
}
