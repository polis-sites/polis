#!/bin/bash
# test_signed_requests.sh - what the commands that change something at the
# discovery service send it: blessing grant, blessing deny, follow, unfollow,
# unregister, and the registrations: register, post and comment.
#
# The service refuses a request whose signed bytes are not the ones it rebuilds,
# or that has no recent timestamp, so every request carries the timestamp that
# was signed. A blessing decision is compared with the form both sides pin
# (docs/general/reference/contract/), and where the service's own repository is
# checked out, its code checks every request: at POLIS_DS_REPO, else ../polis-ds.
# The test says so when it could not.

# The repository this file is in, found from the file itself: where the CLI
# sits differs between the trees this suite runs in, and this file's does not.
SIGNED_REQUESTS_REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"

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
        */v1/sites/check*) out="{\"is_registered\":${FAKE_REGISTERED:-true}}" ;;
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
    # A content registration signs its action, which the address it is sent to
    # already names, so the request itself does not carry it.
    jq -cj 'del(.signature) | if has("metadata") then {action: "content-register"} + . else . end' "$1" |
        ssh-keygen -Y verify -f "$2" -I test -n file -s "$1.sig" > /dev/null 2>&1 ||
        { log "  FAIL: the signature does not cover what was sent: $(cat "$1")"; return 1; }
}

# decision_matches_contract <file> <contract file>: a blessing decision has the
# contract's fields in the contract's order, which is the order they are signed in.
decision_matches_contract() {
    local want got fields='[.type, (del(.signature) | keys_unsorted)]'
    want=$(jq -c "first(.cases[] | .canonical | fromjson | select(has(\"agent\") | not)) | $fields" "$2")
    got=$(jq -c "$fields" "$1")
    [ -n "$want" ] && [ "$want" = "$got" ] ||
        { log "  FAIL: not the contract's form: want $want, sent $got"; return 1; }
}

# service_accepts_request <file> <public-key-file> <service source>: the
# service's own code rebuilds the signed bytes and checks them and the time.
service_accepts_request() {
    cat > "$1.ts" <<TS
import * as v from "file://$3";
const r = JSON.parse(await Deno.readTextFile("$1"));
const key = (await Deno.readTextFile("$2")).trim();
const signed = r.metadata
  ? JSON.stringify(v.contentRegisterCanonical(
    { type: r.type, url: r.url, version: r.version, author: r.author, metadata: r.metadata }, null, r.timestamp))
  : r.source_url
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
    # A relative POLIS_DS_REPO is relative to the repository, as it is for make
    local repo ds="${POLIS_DS_REPO:-../polis-ds}" service unchecked=""
    repo="$SIGNED_REQUESTS_REPO"
    [[ "$ds" == /* ]] || ds="$repo/$ds"
    service="$ds/core/validation.ts"
    if [ ! -f "$service" ]; then
        unchecked="no discovery service checkout at $ds (set POLIS_DS_REPO)"
    elif ! command -v deno > /dev/null 2>&1; then
        unchecked="deno is not installed"
    fi
    local contract="$repo/docs/general/reference/contract/relationship-signature.json"
    [ -f "$contract" ] || { log "  FAIL: no contract file at $contract"; return 1; }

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
            if [ "$action" != unregister ]; then
                decision_matches_contract "$file" "$contract" || return 1
            fi
            if [ -z "$unchecked" ]; then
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
    if [ -n "$unchecked" ]; then
        log "  [NOT CHECKED] the discovery service's own code did not run: $unchecked."
        log "  Blessing decisions were compared with the contract file; unregister has no case there."
    else
        log "  [OK] The discovery service's own code accepts every request"
    fi
}

# registration_matches_contract <file> <case> <contract file>: the request signs
# the case's fields in the case's order.
registration_matches_contract() {
    local want got
    want=$(jq -c "first(.cases[] | select(.name == \"$2\") | .canonical | fromjson | keys_unsorted | map(select(. != \"action\" or \"$2\" == \"site_timed\")))" "$3")
    got=$(jq -c 'del(.signature) | keys_unsorted' "$1")
    [ -n "$want" ] && [ "$want" = "$got" ] ||
        { log "  FAIL: not the contract's $2 form: want $want, sent $got"; return 1; }
}

test_registrations_carry_their_timestamp() {
    setup_test_env "signed_registrations"
    trap teardown_test_env EXIT
    local -x POLIS_BASE_URL="https://test.example.com" DISCOVERY_SERVICE_URL="https://ds.example.com"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    jq '.email = "test@example.com" | .author_name = "Test"' .well-known/polis > wk.tmp && mv wk.tmp .well-known/polis
    local bin="$PWD/fake-bin"
    mkdir "$bin"
    fake_curl "$bin"
    local -x PATH="$bin:$PATH"

    local key=.polis/keys/id_ed25519.pub signers="$bin/signers"
    echo "test $(cut -d' ' -f1,2 "$key")" > "$signers"
    local repo ds="${POLIS_DS_REPO:-../polis-ds}" service checked=true
    repo="$SIGNED_REQUESTS_REPO"
    [[ "$ds" == /* ]] || ds="$repo/$ds"
    service="$ds/core/validation.ts"
    { [ -f "$service" ] && command -v deno > /dev/null 2>&1; } || checked=false
    local contract="$repo/docs/general/reference/contract/registration-signature.json"
    [ -f "$contract" ] || { log "  FAIL: no contract file at $contract"; return 1; }

    echo "# Hello" > hello.md
    echo "A reply." > reply.md
    local what case out file found
    while IFS='|' read -r what case; do
        rm -f "$bin"/sent.*
        case "$what" in
            register) out=$(FAKE_REGISTERED=false "$POLIS_BIN" --json register < /dev/null 2>&1) ;;
            post)
                mkdir -p .polis/ds/ds.example.com && echo '{}' > .polis/ds/ds.example.com/registration.json
                out=$("$POLIS_BIN" --json post hello.md < /dev/null 2>&1) ;;
            comment) out=$("$POLIS_BIN" --json comment reply.md https://bob.example.com/content/pub.polis.core/post/20260101/p.md < /dev/null 2>&1) ;;
        esac || { log "  FAIL: polis $what failed: $out"; return 1; }
        found=false
        for file in "$bin"/sent.*.json; do
            [ -f "$file" ] || continue
            found=true
            signature_covers_request "$file" "$signers" || return 1
            registration_matches_contract "$file" "$case" "$contract" || return 1
            if [ "$checked" = true ]; then
                service_accepts_request "$file" "$PWD/$key" "$service" || return 1
            fi
        done
        [ "$found" = true ] || { log "  FAIL: polis $what sent no registration: $out"; return 1; }
    done <<'COMMANDS'
register|site_timed
post|content_timed
comment|content_timed
COMMANDS
    [ "$checked" = true ] || log "  [NOT CHECKED] the discovery service's own code did not run: no checkout, or no deno"
}

run_test "Signed Requests Carry Their Timestamp" test_signed_requests_carry_their_timestamp
run_test "Registrations Carry Their Timestamp" test_registrations_carry_their_timestamp
