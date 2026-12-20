#!/bin/bash
# test_post_silent_ds.sh - the commands that tell the discovery service something,
# when it accepts the connection and never answers, and when it is not there.
#
# What a command changes is already on the site, so neither may hold it for long
# or make it fail, and it says what is not announced and what announces it.

# start_silent_ds <dir>: accepts connections and never answers. Prints its URL.
start_silent_ds() {
    local dir="$1"
    python3 -c '
import os, socket, sys, threading
s = socket.socket(); s.bind(("127.0.0.1", 0)); s.listen(16)
open(os.path.join(sys.argv[1], "port"), "w").write(str(s.getsockname()[1]))
# A test that never stops this server must not leave it running.
threading.Timer(120, os._exit, [0]).start()
held = []
while True: held.append(s.accept())
' "$dir" > /dev/null 2>&1 &
    echo $! > "$dir/pid"
    local i
    for i in $(seq 1 50); do
        [ -s "$dir/port" ] && break
        sleep 0.1
    done
    echo "http://127.0.0.1:$(cat "$dir/port")"
}

stop_silent_ds() { [ -f "$1/pid" ] && kill "$(cat "$1/pid")" 2>/dev/null; return 0; }

# run_unannounced <label> <polis arguments...>: the command succeeds within 15
# seconds and says the post is published but not announced.
run_unannounced() {
    local label="$1" start out code took
    shift
    start=$(date +%s)
    out=$("$POLIS_BIN" "$@" < /dev/null 2>&1)
    code=$?
    took=$(( $(date +%s) - start ))
    if [ "$code" -ne 0 ] || [ "$took" -ge 15 ]; then
        log "  FAIL: $label: exit $code after ${took}s: $out"
        return 1
    fi
    if [[ "$out" != *"published on your site, but not announced"* ]]; then
        log "  FAIL: $label does not say the post is not announced: $out"
        return 1
    fi
}

test_post_is_not_held_by_a_silent_discovery_service() {
    if ! command -v python3 > /dev/null 2>&1; then
        mark_skip "python3 is needed for the fake discovery service"
        return 0
    fi
    setup_test_env "post_silent_ds"
    local ds_dir
    ds_dir=$(mktemp -d)
    trap 'stop_silent_ds "$ds_dir"; rm -rf "$ds_dir"; teardown_test_env' EXIT
    export DISCOVERY_SERVICE_URL POLIS_BASE_URL="https://test.example.com"
    DISCOVERY_SERVICE_URL=$(start_silent_ds "$ds_dir")

    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    local tmp
    tmp=$(mktemp)
    jq '.email = "a@test.example.com"' .well-known/polis > "$tmp" && mv "$tmp" .well-known/polis
    local marker=".polis/ds/${DISCOVERY_SERVICE_URL#http://}"
    mkdir -p "$marker" && echo '{}' > "$marker/registration.json"

    printf '# Hello\n\nworld\n' > hello.md
    run_unannounced "post" post hello.md || return 1
    local made
    made=$(find content/pub.polis.core/post -name hello.md -not -path '*/.versions/*')
    if [ -z "$made" ]; then
        log "  FAIL: the post is not on the site"
        return 1
    fi

    # Now nothing listens there at all.
    stop_silent_ds "$ds_dir"
    echo "more" >> "$made"
    run_unannounced "republish" republish "$made" || return 1
    return 0
}

run_test "Post Is Not Held By A Silent Discovery Service" test_post_is_not_held_by_a_silent_discovery_service

# run_silent <label> <exit code> <what it says> <polis arguments...>: the command
# ends within 15 seconds with that code, and says that.
run_silent() {
    local label="$1" want="$2" says="$3" start out code took
    shift 3
    start=$(date +%s)
    out=$("$POLIS_BIN" "$@" < /dev/null 2>&1)
    code=$?
    took=$(( $(date +%s) - start ))
    if [ "$code" -ne "$want" ] || [ "$took" -ge 15 ]; then
        log "  FAIL: $label: exit $code after ${took}s, want $want: $out"
        return 1
    fi
    if [[ "$out" != *"$says"* ]]; then
        log "  FAIL: $label does not say \"$says\": $out"
        return 1
    fi
}

test_no_command_is_held_by_a_silent_discovery_service() {
    if ! command -v python3 > /dev/null 2>&1; then
        mark_skip "python3 is needed for the fake discovery service"
        return 0
    fi
    setup_test_env "commands_silent_ds"
    local ds_dir
    ds_dir=$(mktemp -d)
    trap 'stop_silent_ds "$ds_dir"; rm -rf "$ds_dir"; teardown_test_env' EXIT
    export DISCOVERY_SERVICE_URL POLIS_BASE_URL="https://test.example.com"
    DISCOVERY_SERVICE_URL=$(start_silent_ds "$ds_dir")

    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    local tmp
    tmp=$(mktemp)
    jq '.email = "a@test.example.com"' .well-known/polis > "$tmp" && mv "$tmp" .well-known/polis
    printf '# Hello\n\nworld\n' > hello.md
    "$POLIS_BIN" post hello.md > /dev/null 2>&1 || return 1 # not registered yet: it tells nobody
    local marker=".polis/ds/${DISCOVERY_SERVICE_URL#http://}"
    mkdir -p "$marker" && echo '{}' > "$marker/registration.json"
    local post
    post=$(find content/pub.polis.core/post -name hello.md -not -path '*/.versions/*')

    # Another site, which does answer; and the discovery service's lookups, for
    # a request whose own lookups were answered before it went silent.
    local real_curl hash="sha256:aaaaaa00bbbbbb"
    real_curl=$(command -v curl)
    mkdir -p "$ds_dir/bin"
    cat > "$ds_dir/bin/curl" <<SHIM
#!/bin/bash
for a in "\$@"; do
    case "\$a" in
        https://bob.example/.well-known/polis) echo '{"public_key":"x"}'; exit 0 ;;
        https://bob.example/*) echo 200; exit 0 ;;
        *v1/relationships*status=pending*) [ -n "\$LOOKUPS" ] || continue
            echo '{"records":[{"source_url":"https://bob.example/c.md","target_url":"https://test.example.com/p.md","status":"pending"}]}'; exit 0 ;;
        *v1/content*type=pub.polis.comment*) [ -n "\$LOOKUPS" ] || continue
            echo '{"records":[{"url":"https://bob.example/c.md","version":"$hash","author":"bob.example"}]}'; exit 0 ;;
    esac
done
exec "$real_curl" "\$@"
SHIM
    chmod +x "$ds_dir/bin/curl"
    export PATH="$ds_dir/bin:$PATH"

    local failed=0 again="run the same command again"
    printf 'Yes.\n' > reply.md
    run_silent "comment" 0 "Republishing it with a change sends it" \
        comment reply.md https://bob.example/content/pub.polis.core/post/20260101/x.md || failed=1
    if [ -z "$(find content/pub.polis.core/comment -name 'reply*.md' -not -path '*/.versions/*')" ]; then
        log "  FAIL: the comment is not on the site"
        failed=1
    fi
    printf 'No.\n' > reply2.md
    run_silent "comment --json" 0 '"status": "not_sent"' \
        --json comment reply2.md https://bob.example/content/pub.polis.core/post/20260101/x.md || failed=1
    run_silent "follow" 0 "polis register announces it" follow https://bob.example || failed=1
    grep -q "bob.example" content/pub.polis.core/follow/following.json || { log "  FAIL: the follow is not saved"; failed=1; }
    run_silent "unfollow" 0 "polis unfollow https://bob.example announces it" unfollow https://bob.example || failed=1
    if grep -q "bob.example" content/pub.polis.core/follow/following.json; then
        log "  FAIL: the unfollow is not saved"
        failed=1
    fi
    run_silent "unpublish" 0 "polis unpublish --url https://test.example.com/$post" unpublish "$post" || failed=1
    if [ -e "$post" ]; then
        log "  FAIL: the post is still on the site"
        failed=1
    fi
    run_silent "blessing beseech" 1 "$again" blessing beseech aaaaaa-bbbbbb || failed=1
    run_silent "blessing grant" 1 "$again" blessing grant aaaaaa-bbbbbb || failed=1
    run_silent "blessing deny" 1 "$again" blessing deny aaaaaa-bbbbbb || failed=1
    export LOOKUPS=1
    run_silent "blessing grant, answered until the grant" 1 "may not be granted" blessing grant aaaaaa-bbbbbb || failed=1
    run_silent "blessing deny, answered until the denial" 1 "may not be denied" blessing deny "$hash" || failed=1
    unset LOOKUPS
    run_silent "register" 1 "run: polis register" register || failed=1
    run_silent "unregister" 1 "run: polis unregister" unregister --force || failed=1
    return $failed
}

run_test "No Command Is Held By A Silent Discovery Service" test_no_command_is_held_by_a_silent_discovery_service

# What unpublish sends is what the discovery service takes: the signed request
# names when it was made, and goes where posts are unpublished.
test_unpublish_asks_what_the_discovery_service_takes() {
    setup_test_env "unpublish_request"
    local ds_dir
    ds_dir=$(mktemp -d)
    trap 'rm -rf "$ds_dir"; teardown_test_env' EXIT
    export DISCOVERY_SERVICE_URL="https://ds.example" POLIS_BASE_URL="https://test.example.com"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    printf '# Hello\n\nworld\n' > hello.md
    "$POLIS_BIN" post hello.md > /dev/null 2>&1 || return 1
    mkdir -p .polis/ds/ds.example && echo '{}' > .polis/ds/ds.example/registration.json
    local post
    post=$(find content/pub.polis.core/post -name hello.md -not -path '*/.versions/*')
    cat > "$ds_dir/curl" <<SHIM
#!/bin/bash
printf '%s\n' "\$@" > "$ds_dir/asked"
printf '%s' "\$CODE"
SHIM
    chmod +x "$ds_dir/curl"
    local out
    out=$(CODE=200 PATH="$ds_dir:$PATH" "$POLIS_BIN" unpublish "$post" 2>&1) || { log "  FAIL: $out"; return 1; }
    if ! grep -q '^https://ds.example/v1/content/unpublish$' "$ds_dir/asked" || ! grep -q '"timestamp":"20' "$ds_dir/asked"; then
        log "  FAIL: asked $(cat "$ds_dir/asked")"
        return 1
    fi
    [[ "$out" == *"Removed from discovery service"* ]] || { log "  FAIL: $out"; return 1; }
}

run_test "Unpublish Asks What The Discovery Service Takes" test_unpublish_asks_what_the_discovery_service_takes
