#!/bin/bash
# test_signed_requests.sh - what the commands that change something at the
# discovery service send it: blessing grant, blessing deny, follow, unfollow
# and unregister.
#
# The service refuses a request whose signed bytes are not the ones it rebuilds,
# or that has no recent timestamp, so every request carries the timestamp that
# was signed. Where the service's own source is beside this one, its code does
# the checking.

# fake_curl <dir>: a curl that answers for one post, one comment awaiting a
# blessing and its author, and keeps each body POSTed, one file per request.
fake_curl() {
    cat > "$1/curl" <<'CURL'
#!/bin/bash
dir=$(dirname "$0")
url="" data="" format=""
while [ $# -gt 0 ]; do
    case "$1" in
        --data) data="$2"; shift ;;
        -w) format="$2"; shift ;;
        -o|--max-time|--request|--header|-H|-X) shift ;;
        http*) url="$1" ;;
    esac
    shift
done
comment=https://bob.example.com/c.md
post=https://test.example.com/p.md
out='{}'
if [ -n "$data" ]; then
    printf '%s' "$data" > "$dir/sent.$(date +%s%N).json"
    out='{"success":true}'
else
    case "$url" in
        *relationships*status=denied*) out='{"records":[]}' ;;
        *relationships*) out="{\"records\":[{\"source_url\":\"$comment\",\"target_url\":\"$post\",\"status\":\"pending\",\"metadata\":{\"comment_author\":\"bob.example.com\"}}]}" ;;
        *content*) out="{\"records\":[{\"url\":\"$comment\",\"version\":\"sha256:abc123\",\"author\":\"bob.example.com\"}]}" ;;
        */v1/sites/check*) out='{"is_registered":true}' ;;
        */.well-known/polis) out='{"domain":"bob.example.com","author":"bob.example.com","email":"bob@example.com"}' ;;
    esac
fi
[ "$format" = "%{http_code}" ] && { printf 200; exit 0; }
printf '%s' "$out"
[ -n "$format" ] && printf '\n200'
exit 0
CURL
    chmod +x "$1/curl"
}

# signature_covers_request <file> <allowed-signers>: the signature is over the
# request itself, less the signature, with its recent timestamp.
signature_covers_request() {
    local ts
    ts=$(jq -r '.timestamp // empty' "$1")
    [ -n "$ts" ] || { log "  FAIL: no timestamp: $(cat "$1")"; return 1; }
    jq -r '.signature' "$1" > "$1.sig"
    jq -cj 'del(.signature)' "$1" |
        ssh-keygen -Y verify -f "$2" -I test -n file -s "$1.sig" > /dev/null 2>&1 ||
        { log "  FAIL: the signature does not cover what was sent: $(cat "$1")"; return 1; }
}

# service_accepts_request <file> <public-key-file> <service source>: the
# service's own code rebuilds the signed bytes and checks them and the time.
service_accepts_request() {
    cat > "$1.ts" <<TS
import * as v from "file://$3";
const r = JSON.parse(await Deno.readTextFile("$1"));
const key = (await Deno.readTextFile("$2")).trim();
const signed = r.source_url
  ? v.buildRelationshipCanonicalJSON(r.type, r.source_url, r.target_url, r.action, r.timestamp)
  : v.buildSiteCanonicalJSON(r.version, r.action, r.domain, r.timestamp);
const late = v.validateSignedRequestTimestamp(r.timestamp);
if (late) { console.error(late); Deno.exit(1); }
if (!(await v.verifyEd25519Signature(signed, r.signature, key))) { console.error("signature refused over " + signed); Deno.exit(1); }
TS
    local out
    out=$(deno run --no-config --no-lock --quiet --allow-read --allow-env "$1.ts" 2>&1) ||
        { log "  FAIL: the discovery service would refuse $(cat "$1"): $out"; return 1; }
}

test_signed_requests_carry_their_timestamp() {
    setup_test_env "signed_requests"
    trap teardown_test_env EXIT
    # local: the tests share one shell, and the next one needs the real curl
    local -x POLIS_BASE_URL="https://test.example.com" DISCOVERY_SERVICE_URL="https://ds.example.com"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    mkdir -p .polis/ds/ds.example.com && echo '{}' > .polis/ds/ds.example.com/registration.json
    local bin="$PWD/fake-bin"
    mkdir "$bin"
    fake_curl "$bin"
    local -x PATH="$bin:$PATH"

    local key=.polis/keys/id_ed25519.pub signers="$bin/signers"
    echo "test $(cut -d' ' -f1,2 "$key")" > "$signers"
    local service
    service="$(cd "$(dirname "$POLIS_BIN")/../.." && pwd)/discovery-service/core/validation.ts"

    local command action out file found
    while IFS='|' read -r command action; do
        rm -f "$bin"/sent.*
        # shellcheck disable=SC2086 # the command is words
        out=$("$POLIS_BIN" --json $command < /dev/null 2>&1) ||
            { log "  FAIL: polis $command failed: $out"; return 1; }
        found=false
        for file in "$bin"/sent.*.json; do
            [ -f "$file" ] && [ "$(jq -r '.action // empty' "$file")" = "$action" ] || continue
            found=true
            signature_covers_request "$file" "$signers" || return 1
            if [ -f "$service" ] && command -v deno > /dev/null 2>&1; then
                service_accepts_request "$file" "$PWD/$key" "$service" || return 1
            fi
        done
        [ "$found" = true ] || { log "  FAIL: polis $command sent no $action request: $out"; return 1; }
    done <<'COMMANDS'
blessing grant sha256:abc123|grant
blessing deny sha256:abc123|deny
follow https://bob.example.com|grant
unfollow https://bob.example.com|deny
unregister --force|unregister
COMMANDS
}

run_test "Signed Requests Carry Their Timestamp" test_signed_requests_carry_their_timestamp
