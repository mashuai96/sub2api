map "$ry_upload_site:$request_method:$uri" $ry_stream_log {
    default $ry_upload_diag;
    ~^o2qudao:POST:/(v1/)?responses$ 1;
}
map $upstream_addr $ry_hop {
    default "";
    "127.0.0.1:18079" "18079";
    "127.0.0.1:18081" "18081";
    "127.0.0.1:18082" "18082";
}
map $upstream_http_x_request_id $ry_hop_id {
    default "";
    "~*^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$" $upstream_http_x_request_id;
}
map $http_accept_encoding $ry_enc {
    default other;
    "" none;
    ~*gzip gzip;
    ~*zstd zstd;
}
map "$ry_upload_site:$upstream_http_x_client_request_id" $ry_sub_client {
    default "";
    "~*^o2qudao:[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$" $upstream_http_x_client_request_id;
}
map $sent_http_content_encoding $ry_sent_coding {
    default other;
    "" identity;
    identity identity;
    gzip gzip;
    zstd zstd;
    br br;
}
