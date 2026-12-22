#!/bin/bash
# test_blessing_workflow.sh - a comment's whole path between two sites: bob
# comments on alice's post, his comment asks for her blessing, and she sees the
# request and grants or denies it.
#
# Nothing here uses the network. The discovery service is a small stand-in that
# keeps state and holds requests to the rules the real one does:
#   - a comment is taken only from a registered site, about a registered site
#   - every write is signed by the site it speaks for
#   - pending requests are shown only to a signed query, and only to the two
#     sites concerned
#   - a request's actor is the COMMENTER, never the post's author
# A stand-in that is laxer than the service lets a command that cannot work pass.

# start_blessing_ds <dir>: serves the sites under <dir>/sites, and the
# discovery service itself. Prints its URL.
start_blessing_ds() {
    local dir="$1"
    cat > "$dir/fake_ds.py" <<'PY'
import datetime, http.server, json, os, re, subprocess, sys, tempfile, threading, urllib.parse
root = sys.argv[1]
registered, content, relationships = set(), {}, {}
BLESSING = "pub.polis.comment.blessing"

def host(url):
    return (urllib.parse.urlparse(url).hostname or "").lower()

def signed_by(domain, message, signature):
    """Whether signature is the domain's published key's, over message."""
    try:
        with open(os.path.join(root, "sites", domain, ".well-known/polis")) as f:
            key = json.load(f)["public_key"]
    except (OSError, KeyError, ValueError):
        return False
    # A header carries the signature on one line; ssh-keygen wants it wrapped.
    b64 = re.sub(r"-----(BEGIN|END) SSH SIGNATURE-----|\s", "", signature)
    armored = "-----BEGIN SSH SIGNATURE-----\n" + "\n".join(re.findall(".{1,70}", b64)) + "\n-----END SSH SIGNATURE-----\n"
    with tempfile.TemporaryDirectory() as t:
        with open(t + "/signers", "w") as f: f.write("site " + " ".join(key.split()[:2]) + "\n")
        with open(t + "/sig", "w") as f: f.write(armored)
        return subprocess.run(["ssh-keygen", "-Y", "verify", "-f", t + "/signers", "-I", "site", "-n", "file", "-s", t + "/sig"],
                              input=message.encode(), capture_output=True).returncode == 0

def compact(obj):
    return json.dumps(obj, separators=(",", ":"), ensure_ascii=False)

def fresh(ts):
    try:
        t = datetime.datetime.fromisoformat(ts.replace("Z", "+00:00"))
        return abs((datetime.datetime.now(datetime.timezone.utc) - t).total_seconds()) < 300
    except (AttributeError, TypeError, ValueError):
        return False

class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, code, obj):
        b = json.dumps(obj).encode()
        self.send_response(code); self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        u = urllib.parse.urlparse(self.path)
        q = {k: v[0] for k, v in urllib.parse.parse_qs(u.query).items()}
        if u.path.startswith("/sites/"):
            if not os.path.isfile(root + u.path):
                return self.send(404, {})
            with open(root + u.path) as f: text = f.read()
            return self.send(200, json.loads(text) if u.path.endswith("/.well-known/polis") else {})
        if u.path == "/v1/sites/check":
            return self.send(200, {"is_registered": q.get("domain") in registered, "domain": q.get("domain")})
        if u.path == "/v1/projections":
            return self.send(200, {"projections": []})
        if u.path == "/v1/content":
            rs = [r for r in content.values() if all(r.get(k) == q[k] for k in ("type", "actor") if k in q)]
            return self.send(200, {"count": len(rs), "records": rs})
        if u.path == "/v1/relationships":
            domain, ts, sig = (self.headers.get("X-Polis-" + h) for h in ("Domain", "Timestamp", "Signature"))
            if domain or ts or sig:
                if not (domain and ts and sig and fresh(ts) and
                        signed_by(domain, compact({"action": "query", "domain": domain, "timestamp": ts}), sig)):
                    return self.send(401, {"error": "Signature verification failed"})
            elif q.get("status", "granted") != "granted":
                return self.send(401, {"error": "Querying %s relationships requires authentication" % q["status"]})
            rs = [r for r in relationships.values()
                  if all(r.get(k) == q[k] for k in ("type", "actor", "status", "source_url", "target_url") if k in q)
                  and (r["status"] == "granted" or domain in (r["actor"], host(r["source_url"]), host(r["target_url"])))]
            return self.send(200, {"count": len(rs), "records": rs})
        self.send(404, {"error": "not found"})
    def do_POST(self):
        r = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
        signature = r.pop("signature", "")
        if self.path == "/v1/sites":
            registered.add(r["domain"])
            return self.send(201, {"success": True, "registry_url": "https://ds/x", "created_at": "now"})
        if self.path == "/v1/content":
            actor = host(r["url"])
            for d in [actor] + ([host(r["metadata"]["in_reply_to"])] if r["type"] == "pub.polis.comment" else []):
                if d not in registered:
                    return self.send(403, {"error": "Domain %s is not registered" % d})
            # What is signed names the action; the address the request is sent to does already.
            if "timestamp" not in r or not signed_by(actor, compact({"action": "content-register", **r}), signature):
                return self.send(401, {"error": "Signature verification failed"})
            now = datetime.datetime.now(datetime.timezone.utc).isoformat()
            content[r["url"]] = dict(r, actor=actor, created_at=now)
            answer = {"success": True}
            if r["type"] == "pub.polis.comment":
                m = r["metadata"]
                rel = relationships.setdefault((r["url"], m["in_reply_to"]), {
                    "id": len(relationships) + 1, "type": BLESSING, "source_url": r["url"], "target_url": m["in_reply_to"],
                    "actor": actor, "status": "pending", "created_at": now,
                    "metadata": {"root_post": m["root_post"], "comment_version": r["version"], "author": actor}})
                answer["relationship_status"] = rel["status"]
            return self.send(201, answer)
        if self.path == "/v1/relationships":
            if not fresh(r.get("timestamp")):
                return self.send(400, {"error": "timestamp is required"})
            rel = relationships.get((r["source_url"], r["target_url"]))
            if not rel:
                return self.send(404, {"error": "Relationship not found"})
            if not signed_by(host(r["target_url"]), compact(r), signature):
                return self.send(401, {"error": "Signature verification failed"})
            rel["status"] = "granted" if r["action"] == "grant" else "denied"
            return self.send(200, {"success": True, "status": rel["status"]})
        self.send(404, {"error": "not found"})

s = http.server.HTTPServer(("127.0.0.1", 0), H)
with open(os.path.join(root, "port.tmp"), "w") as f: f.write(str(s.server_address[1]))
os.rename(os.path.join(root, "port.tmp"), os.path.join(root, "port"))
# A test that never stops this server must not leave it running: it exits by itself.
threading.Timer(120, os._exit, [0]).start()
s.serve_forever()
PY
    python3 "$dir/fake_ds.py" "$dir" > /dev/null 2>&1 &
    echo $! > "$dir/pid"
    local i
    for i in $(seq 1 50); do
        [ -s "$dir/port" ] && break
        sleep 0.1
    done
    [ -s "$dir/port" ] || return 1
    echo "http://127.0.0.1:$(cat "$dir/port")"
}

# as <site> <polis arguments>: runs polis as that site's owner.
as() {
    local site="$1"
    shift
    (cd "$BLESSING_DIR/sites/$site" && POLIS_BASE_URL="https://$site" "$POLIS_BIN" "$@" < /dev/null 2>&1)
}

# with_two_sites <test body>: alice and bob, both registered, and a post of
# alice's at $POST_URL. The variables are local: the suite's files share a shell.
with_two_sites() {
    if ! command -v python3 > /dev/null 2>&1; then
        mark_skip "python3 is needed for the fake discovery service"
        return 0
    fi
    setup_test_env "$1"
    local BLESSING_DIR="$PWD" POST_URL="" result=0
    local -x DISCOVERY_SERVICE_URL PATH="$PWD/bin:$PATH"
    mkdir -p sites/alice.example sites/bob.example bin
    if DISCOVERY_SERVICE_URL=$(start_blessing_ds "$PWD"); then
        # The two sites' own addresses are served by the stand-in too.
        cat > bin/curl <<SHIM
#!/bin/bash
args=()
for a in "\$@"; do
    case "\$a" in
        https://alice.example/* | https://bob.example/*) a="$DISCOVERY_SERVICE_URL/sites/\${a#https://}" ;;
    esac
    args+=("\$a")
done
exec "$(command -v curl)" "\${args[@]}"
SHIM
        chmod +x bin/curl
        # Not inside ||: a body checks every step itself.
        prepare_two_sites && "$1"
        result=$?
    else
        log_error "the fake discovery service did not start"
        result=1
    fi
    kill "$(cat "$BLESSING_DIR/pid")" 2> /dev/null
    teardown_test_env
    return $result
}

prepare_two_sites() {
    local site out
    for site in alice.example bob.example; do
        out=$(as "$site" --json init) || { log_error "init $site: $out"; return 1; }
        jq --arg e "me@$site" '.email = $e' "sites/$site/.well-known/polis" > well-known.tmp &&
            mv well-known.tmp "sites/$site/.well-known/polis" || return 1
        out=$(as "$site" --json register) || { log_error "register $site: $out"; return 1; }
    done
    create_sample_post "my-post.md" "E2E Test Post" > /dev/null
    mv my-post.md sites/alice.example/
    out=$(as alice.example --json post my-post.md)
    assert_json_success "$out" "post" || return 1
    POST_URL="https://alice.example/$(echo "$out" | jq -r '.data.file_path')"
}

# bob_comments: bob comments on the post. Sets COMMENT_VERSION and COMMENT_URL.
bob_comments() {
    local out
    create_sample_comment "my-comment.md" "E2E Test Comment" > /dev/null
    mv my-comment.md sites/bob.example/
    out=$(as bob.example --json comment my-comment.md "$POST_URL")
    assert_json_success "$out" "comment" || { log_error "$out"; return 1; }
    assert_equals "pending" "$(echo "$out" | jq -r '.data.beseech.discovery_response.status')" "the beseech is pending" || return 1
    COMMENT_VERSION=$(echo "$out" | jq -r '.data.content_hash')
    COMMENT_URL="https://bob.example/$(echo "$out" | jq -r '.data.file_path')"
}

# requests_of <site>: how many requests that site has waiting for its decision
requests_of() { as "$1" --json blessing requests | jq -r '.data.count'; }

# short_hash_of <version>: the form the table shows and grant and deny take
short_hash_of() {
    local hash="${1#sha256:}"
    echo "${hash:0:6}-${hash: -6}"
}

test_comment_with_beseech() {
    local COMMENT_VERSION COMMENT_URL out
    bob_comments || return 1

    # Bob can ask again by hash; alice, who only received it, cannot.
    out=$(as bob.example --json blessing beseech "$(short_hash_of "$COMMENT_VERSION")")
    assert_json_success "$out" "beseech" || { log_error "$out"; return 1; }
    out=$(as alice.example --json blessing beseech "$COMMENT_VERSION")
    assert_equals "NOT_FOUND" "$(echo "$out" | jq -r '.error.code')" "alice cannot ask for bob"
}

test_blessing_requests() {
    local COMMENT_VERSION COMMENT_URL out
    assert_equals "0" "$(requests_of alice.example)" "no request before the comment" || return 1
    bob_comments || return 1

    out=$(as alice.example --json blessing requests)
    assert_json_success "$out" "blessing-requests" || { log_error "$out"; return 1; }
    # The envelope must never carry the discovery service's wire key.
    assert_equals "false" "$(echo "$out" | jq '.data | has("records")')" "no .data.records" || return 1
    assert_equals "1" "$(echo "$out" | jq '.data.count')" "one request" || return 1
    assert_equals "$COMMENT_URL|$COMMENT_VERSION|$POST_URL|bob.example" \
        "$(echo "$out" | jq -r '.data.requests[0] | [.comment_url, .comment_version, .in_reply_to, .author] | join("|")')" \
        "the request names bob's comment" || return 1

    # The table shows the hash that grant and deny take.
    out=$(as alice.example blessing requests)
    [[ "$out" == *"$(short_hash_of "$COMMENT_VERSION")"* ]] || { log_error "the table has no hash: $out"; return 1; }

    # Bob's own comment is not a request for bob to decide.
    assert_equals "0" "$(requests_of bob.example)" "bob has no request" || return 1
}

test_blessing_grant() {
    local COMMENT_VERSION COMMENT_URL out blessed=sites/alice.example/content/pub.polis.core/comment/blessed.json
    bob_comments || return 1

    # Only the post's author can decide it.
    out=$(as bob.example --json blessing grant "$COMMENT_VERSION")
    assert_equals "NOT_FOUND" "$(echo "$out" | jq -r '.error.code')" "bob cannot bless his own comment" || return 1

    out=$(as alice.example --json blessing grant "$(short_hash_of "$COMMENT_VERSION")")
    assert_json_success "$out" "blessing-grant" || { log_error "$out"; return 1; }
    assert_equals "$COMMENT_VERSION" "$(echo "$out" | jq -r '.data.comment_version')" "the version granted" || return 1
    assert_equals "$COMMENT_URL" "$(jq -r '.comments[].blessed[].url' "$blessed")" "blessed.json has the comment" || return 1
    assert_equals "0" "$(requests_of alice.example)" "nothing is left waiting" || return 1
    assert_equals "granted" "$(curl -s "$DISCOVERY_SERVICE_URL/v1/relationships" | jq -r '.records[0].status')" \
        "the discovery service has the grant"
}

test_blessing_deny() {
    local COMMENT_VERSION COMMENT_URL out blessed=sites/alice.example/content/pub.polis.core/comment/blessed.json
    bob_comments || return 1

    out=$(as alice.example --json blessing deny "$(short_hash_of "$COMMENT_VERSION")")
    assert_json_success "$out" "blessing-deny" || { log_error "$out"; return 1; }
    assert_equals "$COMMENT_VERSION" "$(echo "$out" | jq -r '.data.comment_version')" "the version denied" || return 1
    assert_equals "0" "$(jq '[.comments[]?.blessed[]?] | length' "$blessed")" "blessed.json is empty" || return 1
    assert_equals "0" "$(requests_of alice.example)" "nothing is left waiting" || return 1
    # A denial is public to nobody, so an unsigned query must not show it as granted.
    assert_equals "0" "$(curl -s "$DISCOVERY_SERVICE_URL/v1/relationships" | jq -r '.count')" "nothing was granted"
}

test_blessing_hash_validation() {
    local COMMENT_VERSION COMMENT_URL hash out
    bob_comments || return 1
    for hash in 42 invalid-hash; do
        out=$(as alice.example --json blessing grant "$hash")
        assert_equals "NOT_FOUND" "$(echo "$out" | jq -r '.error.code')" "grant $hash" || return 1
    done
    assert_equals "1" "$(requests_of alice.example)" "the request still waits"
}

# Bash cannot evaluate the site's rules, so a follow decides no comment: one
# waiting still waits, and one the owner denied stays denied.
test_follow_decides_no_comment() {
    local COMMENT_VERSION COMMENT_URL out
    bob_comments || return 1
    out=$(as alice.example --json follow https://bob.example)
    assert_json_success "$out" "follow" || { log_error "$out"; return 1; }
    assert_equals "1" "$(requests_of alice.example)" "the comment still waits" || return 1

    out=$(as alice.example --json blessing deny "$COMMENT_VERSION")
    assert_json_success "$out" "blessing-deny" || { log_error "$out"; return 1; }
    as alice.example --json unfollow https://bob.example > /dev/null
    as alice.example --json follow https://bob.example > /dev/null
    assert_equals "0" "$(curl -s "$DISCOVERY_SERVICE_URL/v1/relationships" | jq -r '.count')" "the denial stands"
}

test_notifications_list_own_requests() {
    local COMMENT_VERSION COMMENT_URL out
    bob_comments || return 1
    out=$(as bob.example --json notifications)
    assert_json_success "$out" "notifications" || { log_error "$out"; return 1; }
    assert_equals "bob.example|$POST_URL|$COMMENT_URL" \
        "$(echo "$out" | jq -r '.data.pending_blessings[] | [.author, .in_reply_to, .comment_url] | join("|")')" \
        "bob's request is listed" || return 1

    # He cannot bless his own comment, so the text suggests no blessing command.
    out=$(as bob.example notifications)
    [[ "$out" == *"Your Comments Awaiting a Blessing (1)"*"$COMMENT_URL"*"$POST_URL"* && "$out" != *"polis blessing"* ]] ||
        { log_error "the text does not say whose comment waits: $out"; return 1; }
}

run_test "Comment with Beseech" "with_two_sites test_comment_with_beseech"
run_test "Blessing Requests" "with_two_sites test_blessing_requests"
run_test "Blessing Grant" "with_two_sites test_blessing_grant"
run_test "Blessing Deny" "with_two_sites test_blessing_deny"
run_test "Blessing Hash Validation" "with_two_sites test_blessing_hash_validation"
run_test "Follow Decides No Comment" "with_two_sites test_follow_decides_no_comment"
run_test "Notifications List Own Requests" "with_two_sites test_notifications_list_own_requests"
