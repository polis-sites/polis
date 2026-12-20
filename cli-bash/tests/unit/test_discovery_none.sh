#!/bin/bash
# test_discovery_none.sh - DISCOVERY_SERVICE_URL=none switches the discovery
# service off: a post is still published here, and a command that is nothing
# but a discovery-service call says the service is not configured.

test_discovery_none_still_publishes() {
    setup_test_env "discovery_none_publishes"
    trap teardown_test_env EXIT

    export POLIS_BASE_URL="https://test.example.com"
    export DISCOVERY_SERVICE_URL="none"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    printf '# Hello\n\nworld\n' > hello.md
    local out
    out=$("$POLIS_BIN" --json post hello.md 2>/dev/null)
    assert_json_success "$out" "post" || return 1
    if ! ls content/pub.polis.core/post/*/hello.md > /dev/null 2>&1; then
        log "  FAIL: the post was not published here with DISCOVERY_SERVICE_URL=none"
        return 1
    fi
    return 0
}

test_discovery_none_register_refuses() {
    setup_test_env "discovery_none_register"
    trap teardown_test_env EXIT

    export POLIS_BASE_URL="https://test.example.com"
    export DISCOVERY_SERVICE_URL="NONE"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    local out exit_code
    out=$("$POLIS_BIN" --json register 2>&1)
    exit_code=$?
    if [ "$exit_code" -eq 0 ]; then
        log "  FAIL: register with DISCOVERY_SERVICE_URL=none exited 0: $out"
        return 1
    fi
    if ! echo "$out" | grep -q "Discovery service not configured"; then
        log "  FAIL: want 'Discovery service not configured', got: $out"
        return 1
    fi
    return 0
}

# A comment, and a republish of it, are written and signed here; asking the
# post's author for a blessing is the step that is skipped.
test_discovery_none_comments() {
    setup_test_env "discovery_none_comments"
    trap teardown_test_env EXIT

    export POLIS_BASE_URL="https://test.example.com"
    export DISCOVERY_SERVICE_URL="none"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    local out exit_code file
    local skipped="Discovery service is off (DISCOVERY_SERVICE_URL=none): skipped"
    printf 'A reply.\n' > reply.md
    out=$("$POLIS_BIN" --json comment reply.md https://other.example.com/posts/20260101/hello.html 2>err.txt)
    exit_code=$?
    if [ "$exit_code" -ne 0 ]; then
        log "  FAIL: comment exited $exit_code: $out $(cat err.txt)"
        return 1
    fi
    assert_json_success "$out" "comment" || return 1
    if [ "$(echo "$out" | jq -r '.data.beseech.status')" != "skipped" ] || ! grep -qF "$skipped" err.txt; then
        log "  FAIL: comment did not say the blessing request was skipped: $out $(cat err.txt)"
        return 1
    fi

    file=$(echo "$out" | jq -r '.data.file_path')
    printf 'More words.\n' >> "$file"
    out=$("$POLIS_BIN" republish "$file" 2>&1)
    exit_code=$?
    if [ "$exit_code" -ne 0 ] || ! echo "$out" | grep -qF "$skipped"; then
        log "  FAIL: republish exited $exit_code, want 0 and the skipped line: $out"
        return 1
    fi
    if echo "$out" | grep -q "Automatically requesting"; then
        log "  FAIL: republish says it requests a blessing: $out"
        return 1
    fi

    printf 'Another reply.\n' > second.md
    out=$("$POLIS_BIN" comment second.md https://other.example.com/posts/20260101/hello.html 2>&1)
    exit_code=$?
    if [ "$exit_code" -ne 0 ] || ! echo "$out" | grep -qF "$skipped"; then
        log "  FAIL: comment without --json exited $exit_code, want 0 and the skipped line: $out"
        return 1
    fi
    return 0
}

run_test "DISCOVERY_SERVICE_URL=none Comments And Republishes" test_discovery_none_comments
run_test "DISCOVERY_SERVICE_URL=none Still Publishes" test_discovery_none_still_publishes
run_test "DISCOVERY_SERVICE_URL=none Register Refuses" test_discovery_none_register_refuses
