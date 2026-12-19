import textwrap
def render(proxy_text, diagnostics, location_include, parts):
    anchor = "    proxy_next_upstream off;"
    assert proxy_text.count(anchor) == 2
    assert proxy_text.count('proxy_request_buffering on;') == 2
    assert 'by_lua' not in proxy_text
    snippet = parts['loc19'].replace('__gate__', textwrap.indent(parts['gate19'].rstrip(),'        ')).replace('__watch__', textwrap.indent(parts['watch19'].rstrip(),'        '))
    new_proxy = proxy_text.replace(anchor, anchor + '\n' + snippet)
    assert new_proxy.replace(anchor + '\n' + snippet, anchor) == proxy_text
    assert diagnostics.rstrip().endswith("\"}';")
    new_diag = parts['meta19'] + diagnostics.rstrip()[:-3] + ",'\n" + parts['log19'] + '\n'
    new_extension = (parts['var19'] + parts['rj19'] +
        location_include.replace('API POST errors and requests lasting 30s or longer.', 'API POST errors, slow requests and the dedicated Responses path.').replace('$ry_upload_diag;', '$ry_stream_log;'))
    return new_proxy, new_diag, new_extension
