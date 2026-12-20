#!/bin/bash
# test_unknown_arguments.sh - post, republish and comment refuse what they do
# not take: an unknown flag or an argument too many is an error, and nothing
# is written. Every documented form still works.

# Every file here and its hash, to compare before and after a refusal.
site_state() {
    find . -type f ! -name site.before ! -name site.after -print0 | sort -z | xargs -0 sha256sum
}

# refused <text the message must hold> <command line...>: the command fails
# with that message, as JSON under --json, and leaves the site as it was.
refused() {
    local want="$1" out code
    shift
    site_state > site.before
    out=$("$POLIS_BIN" "$@" 2>&1 < /dev/null)
    code=$?
    if [ "$code" -eq 0 ] || ! echo "$out" | grep -qF -- "$want"; then
        log "  FAIL: polis $*: exit $code, want a refusal saying '$want': $out"
        return 1
    fi
    out=$("$POLIS_BIN" --json "$@" 2>&1 < /dev/null)
    code=$?
    if [ "$code" -eq 0 ] || ! echo "$out" | jq -e --arg c "$1" --arg m "$want" \
        '.status == "error" and .command == $c and .error.code == "INVALID_INPUT" and (.error.message | contains($m))' > /dev/null; then
        log "  FAIL: polis --json $*: exit $code, want the error as JSON: $out"
        return 1
    fi
    site_state > site.after
    if ! diff site.before site.after > /dev/null; then
        log "  FAIL: polis $* changed the site: $(diff site.before site.after)"
        return 1
    fi
}

test_unknown_arguments_are_refused() {
    setup_test_env "unknown_arguments_refused"
    trap teardown_test_env EXIT
    export POLIS_BASE_URL="https://test.example.com"
    export DISCOVERY_SERVICE_URL="none"
    local url="https://other.example.com/posts/20260101/hello.html"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    printf '# One\n\nFirst.\n' > published.md
    local post
    post=$("$POLIS_BIN" --json post published.md 2>/dev/null | jq -r '.data.file_path')
    assert_file_exists "$post" || return 1
    printf 'Edited.\n' >> "$post" # so a republish that ran would write
    printf '# Two\n\nSecond.\n' > a.md
    printf '# Three\n\nThird.\n' > b.md

    # The terms the author asked for: the message says which CLI has them.
    refused "use the Go CLI" post a.md --license open || return 1
    refused "use the Go CLI" post --license open a.md || return 1
    refused "use the Go CLI" post a.md --license=open || return 1
    refused "use the Go CLI" republish "$post" --license open || return 1
    refused "use the Go CLI" comment a.md "$url" --license open || return 1

    refused "Unknown flag: --nope" post a.md --nope || return 1
    refused "Unknown flag: --nope" post --nope a.md || return 1
    refused "Unknown flag: --titel" post - --titel X || return 1
    refused "Unexpected argument: b.md" post a.md b.md || return 1
    refused "Unknown flag: --nope" republish "$post" --nope || return 1
    refused "Unknown flag: --nope" republish --nope "$post" || return 1
    refused "Unexpected argument: b.md" republish "$post" b.md || return 1
    refused "Unknown flag: --nope" comment a.md "$url" --nope || return 1
    refused "Unexpected argument: b.md" comment a.md "$url" b.md || return 1
    refused "Unexpected argument: $url" comment a.md "$url" --reply-to "$url" || return 1
    log "  [OK] refused, and nothing written"
}

# published <command line...>: the command succeeds, with a JSON answer.
published() {
    local out
    out=$("$POLIS_BIN" "$@" 2>err.txt)
    if ! echo "$out" | jq -e '.status == "success"' > /dev/null 2>&1; then
        log "  FAIL: polis $*: $out $(cat err.txt)"
        return 1
    fi
    LAST_FILE=$(echo "$out" | jq -r '.data.file_path')
}

test_documented_forms_still_work() {
    setup_test_env "documented_forms"
    trap teardown_test_env EXIT
    export POLIS_BASE_URL="https://test.example.com"
    export DISCOVERY_SERVICE_URL="none"
    local url="https://other.example.com/posts/20260101/hello.html"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    local f LAST_FILE
    for f in a b c d e; do printf '# Post %s\n\nBody %s.\n' "$f" "$f" > "$f.md"; done

    published --json post a.md || return 1
    published post b.md --json || return 1
    published post c.md --json --filename chosen || return 1
    [ "$(basename "$LAST_FILE")" = "chosen.md" ] || { log "  FAIL: --filename chosen wrote $LAST_FILE"; return 1; }
    published --json post --path /writing/d d.md --json || return 1
    printf 'More.\n' >> "$LAST_FILE"
    published republish "$LAST_FILE" --json || return 1
    printf 'No heading.\n' | published --json post - --title "A Title" --filename piped.md || return 1
    published post - --json <<< "# From stdin" || return 1

    published --json comment e.md "$url" || return 1
    printf 'Reply.\n' > r.md
    published comment r.md --reply-to "$url" --json || return 1
    printf 'Reply two.\n' | published --json comment - "$url" --filename my-reply.md --title "My Reply" || return 1
    log "  [OK] every documented form"
}

run_test "Unknown Arguments Are Refused" test_unknown_arguments_are_refused
run_test "Documented Forms Still Work" test_documented_forms_still_work
