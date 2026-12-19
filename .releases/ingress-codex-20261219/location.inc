    # Guard selected uploads before upstream dispatch. Observe final SSE frames passively.
    access_by_lua_block {
__gate__
    }
    body_filter_by_lua_block {
__watch__
    }
