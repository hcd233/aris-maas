#!/bin/sh
# 只允许本地回环模拟模型，运行时不继承用户账号、密钥、配置或工作区。
set -eu
[ "$PWD" = "$HOME" ] && [ "$CODEX_HOME" = "$HOME/.codex" ] || exit 1
case "$TEST_ENDPOINT" in
    http://127.0.0.1:*) ;;
    *) exit 1 ;;
esac
exec /usr/bin/env -i PATH=/usr/bin:/bin HOME="$HOME" CODEX_HOME="$CODEX_HOME" LANG=en_US.UTF-8 \
    "$TEST_CODEX_BIN" "$@" -c 'model_provider="offline"' -c 'model="gpt-5.4"' \
    -c "model_providers.offline={name=\"offline\",base_url=\"$TEST_ENDPOINT/v1\",wire_api=\"responses\",request_max_retries=0,stream_max_retries=0}" \
    -c 'analytics.enabled=false' -c 'check_for_update_on_startup=false' -c 'sandbox_mode="read-only"'
