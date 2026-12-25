#!/bin/bash
# test_init.sh - Unit tests for 'polis init' command
#
# Tests covered:
#   - Basic initialization creates correct structure
#   - Custom directory paths work
#   - Double-init returns error

# Test: Basic init creates correct structure
test_init_basic() {
    setup_test_env "init_basic"
    trap teardown_test_env EXIT

    local result
    result=$("$POLIS_BIN" --json init 2>&1)
    local exit_code=$?

    # Check exit code
    assert_exit_code 0 "$exit_code" || return 1

    # Validate JSON response
    assert_valid_json "$result" || return 1
    assert_json_field "$result" ".status" "success" || return 1
    assert_json_field "$result" ".command" "init" || return 1

    # Verify directories created
    assert_dir_exists ".polis/keys" || return 1
    assert_dir_exists "content/pub.polis.core/post" || return 1
    assert_dir_exists "content/pub.polis.core/comment" || return 1
    assert_dir_exists "content/pub.polis.core/follow" || return 1
    assert_dir_exists "site/snippets" || return 1
    # Themes live inside the per-tenant installed bundle. The legacy site/themes/
    # path is deliberately removed by the bundle refactor (Patrol/Medic/Tailor
    # delete it), so assert the bundle path and guard against its return.
    assert_dir_exists ".polis/bundles/pub.polis.core/themes" || return 1
    assert_dir_not_exists "site/themes" || return 1
    assert_dir_exists ".well-known" || return 1

    # Verify key files created
    assert_file_exists ".polis/keys/id_ed25519" || return 1
    assert_file_exists ".polis/keys/id_ed25519.pub" || return 1

    # Verify config files created
    assert_file_exists ".well-known/polis" || return 1
    assert_file_exists "content/pub.polis.core/index.jsonl" || return 1
    assert_file_exists "content/pub.polis.core/comment/blessed.json" || return 1
    assert_file_exists "content/pub.polis.core/follow/following.json" || return 1

    # Verify .well-known/polis contains valid JSON with public key and bundle registry
    assert_file_contains ".well-known/polis" '"public_key"' || return 1
    assert_file_contains ".well-known/polis" '"version"' || return 1
    assert_file_contains ".well-known/polis" '"bundles"' || return 1

    # GitHub Pages serves .well-known/ only with an (empty) .nojekyll
    assert_file_exists ".nojekyll" || return 1
    if [ -s ".nojekyll" ]; then
        echo "  .nojekyll is not empty" >&2
        return 1
    fi

    return 0
}

# Test: Init with custom directories
test_init_custom_dirs() {
    setup_test_env "init_custom_dirs"
    trap teardown_test_env EXIT

    local result
    result=$("$POLIS_BIN" --json init \
        --posts-dir articles \
        --comments-dir replies 2>&1)
    local exit_code=$?

    assert_exit_code 0 "$exit_code" || return 1
    assert_valid_json "$result" || return 1
    assert_json_field "$result" ".status" "success" || return 1

    # Verify custom directories created
    assert_dir_exists "articles" || return 1
    assert_dir_exists "replies" || return 1

    # Default content directories should NOT exist
    assert_file_not_exists "content/pub.polis.core/post" || return 1
    assert_file_not_exists "content/pub.polis.core/comment" || return 1

    return 0
}

# Test: Init fails if already initialized
test_init_already_initialized() {
    setup_test_env "init_already_initialized"
    trap teardown_test_env EXIT

    # First init should succeed
    "$POLIS_BIN" --json init > /dev/null 2>&1

    # Second init should fail
    local result
    result=$("$POLIS_BIN" --json init 2>&1)
    local exit_code=$?

    assert_exit_code 1 "$exit_code" || return 1
    assert_valid_json "$result" || return 1
    assert_json_field "$result" ".status" "error" || return 1

    # Should be INVALID_STATE or similar error
    local error_code
    error_code=$(echo "$result" | jq -r '.error.code')
    log "  Error code: $error_code"

    # Accept any error indicating already initialized
    [[ -n "$error_code" && "$error_code" != "null" ]] || return 1

    return 0
}

# Test: Init creates default avatar in .well-known/polis
test_init_creates_avatar() {
    setup_test_env "init_avatar"
    trap teardown_test_env EXIT

    local result
    result=$("$POLIS_BIN" --json init 2>&1)
    local exit_code=$?

    assert_exit_code 0 "$exit_code" || return 1

    # Verify .well-known/polis has avatar field
    assert_file_contains ".well-known/polis" '"avatar"' || return 1

    # Extract and validate avatar bg and fg
    local avatar_bg avatar_fg
    avatar_bg=$(jq -r '.avatar.bg' ".well-known/polis")
    avatar_fg=$(jq -r '.avatar.fg' ".well-known/polis")

    # bg should be a 7-char hex color (#rrggbb)
    if [[ ! "$avatar_bg" =~ ^#[0-9a-fA-F]{6}$ ]]; then
        log "  FAIL: avatar.bg should be #rrggbb, got: $avatar_bg"
        return 1
    fi

    # fg should be white
    if [[ "$avatar_fg" != "#ffffff" ]]; then
        log "  FAIL: avatar.fg should be #ffffff, got: $avatar_fg"
        return 1
    fi

    return 0
}

# Test: a random theme pick never lands on a reserved theme (sols, stardust)
test_random_theme_never_reserved() {
    setup_test_env "init_theme_reserved"
    trap teardown_test_env EXIT

    # The theme is picked by `polis render`, which needs pandoc and stops without it.
    if ! command -v pandoc > /dev/null 2>&1; then
        mark_skip "pandoc is needed to render"
        return 0
    fi

    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    # bash init installs no themes (they arrive from the Go CLI or a
    # migration), so install one ordinary theme beside the two reserved ones.
    local themes_dir=".polis/bundles/pub.polis.core/themes" t
    for t in sols stardust vice; do
        mkdir -p "$themes_dir/$t" && echo "body{}" > "$themes_dir/$t/$t.css"
    done
    mkdir -p .polis/bundles
    echo '{"active_theme":"","installed_bundles":[]}' > .polis/bundles/registry.json

    local i picked
    for i in 1 2 3 4 5 6 7 8 9 10; do
        jq '.active_theme = ""' .polis/bundles/registry.json > reg.tmp && mv reg.tmp .polis/bundles/registry.json
        POLIS_BASE_URL="https://example.com" "$POLIS_BIN" render > /dev/null 2>&1
        picked=$(jq -r '.active_theme' .polis/bundles/registry.json)
        case "$picked" in
            *vice) ;;
            *sols|*stardust)
                log "  FAIL: random pick $i chose reserved theme $picked"
                return 1 ;;
            *)
                log "  FAIL: random pick $i chose nothing usable: '$picked'"
                return 1 ;;
        esac
    done
    return 0
}

# Test: write_active_theme records the FQN once, whether given the short name
# or the fully-qualified one (a qualified name used to be prefixed again,
# giving pub.polis.themes.pub.polis.themes.vice). bash init takes no --theme,
# so the writer is extracted from the CLI and called directly.
test_write_active_theme_accepts_both_forms() {
    setup_test_env "init_theme_forms"
    trap teardown_test_env EXIT

    local fn
    fn=$(sed -n '/^write_active_theme()/,/^}/p' "$POLIS_BIN")
    if ! echo "$fn" | grep -q '^write_active_theme()'; then
        log "  FAIL: write_active_theme not found in $POLIS_BIN"
        return 1
    fi
    eval "$fn"

    local REGISTRY="$PWD/registry.json" input got
    for input in vice pub.polis.themes.vice; do
        rm -f "$REGISTRY"
        write_active_theme "$input" || { log "  FAIL: write_active_theme $input failed"; return 1; }
        got=$(jq -r '.active_theme' "$REGISTRY")
        if [ "$got" != "pub.polis.themes.vice" ]; then
            log "  FAIL: write_active_theme $input recorded '$got', want pub.polis.themes.vice"
            return 1
        fi
    done
    unset -f write_active_theme
    return 0
}

# Init in a repository that already has a .gitignore: git must not stage the
# private key or .env, the file keeps its own lines, and init says what it added.
test_init_existing_gitignore() {
    setup_test_env "init_existing_gitignore"
    trap teardown_test_env EXIT

    local i=0 body result staged
    for body in 'node_modules' $'node_modules\n' $'.polis/\n.env*\n!.polis/\n' $'.env\r\n' ''; do
        i=$((i + 1))
        mkdir "repo$i" && cd "repo$i" || return 1
        git init -q . || return 1
        printf '%s' "$body" > .gitignore
        result=$("$POLIS_BIN" init 2>&1) || { echo "  init failed: $result" >&2; return 1; }
        echo "POLIS_BASE_URL=https://example.com" > .env
        staged=$(git add -An . 2>&1)
        if echo "$staged" | grep -qE "'(\.polis/|\.env)"; then
            echo "  case $i: git would add: $staged" >&2
            return 1
        fi
        if [ "$(head -c ${#body} .gitignore)" != "$(printf '%s' "$body")" ]; then
            echo "  case $i: the owner's lines were changed" >&2
            return 1
        fi
        echo "$result" | grep -q "Added to your .gitignore" || { echo "  case $i: init did not say what it added" >&2; return 1; }
        cd .. || return 1
    done

    # Already complete: left alone.
    mkdir complete && cd complete || return 1
    printf '.env*\n/.polis\n' > .gitignore
    "$POLIS_BIN" init >/dev/null 2>&1 || return 1
    [ "$(cat .gitignore)" = $'.env*\n/.polis' ] || { echo "  a complete .gitignore was changed" >&2; return 1; }
    cd .. || return 1

    # git does not read a linked .gitignore: init must not claim it protects.
    mkdir linked && cd linked || return 1
    echo node_modules > ../shared-ignore
    ln -s ../shared-ignore .gitignore
    result=$("$POLIS_BIN" init 2>&1) || return 1
    if echo "$result" | grep -q "not committed to git"; then
        echo "  init claims git leaves the key out, and it does not" >&2
        return 1
    fi
    echo "$result" | grep -q "does not keep your private key out of git" || return 1
    cd .. || return 1

    # A key folder of the owner's choosing is outside what init ignores.
    mkdir elsewhere && cd elsewhere || return 1
    result=$("$POLIS_BIN" init --keys-dir mykeys 2>&1) || return 1
    if echo "$result" | grep -q "not committed to git"; then
        echo "  init claims git leaves mykeys/ out, and it does not" >&2
        return 1
    fi
    echo "$result" | grep -q "Add that folder to .gitignore" || return 1
    return 0
}

# Test: .polis and the private key are owner-only whatever the umask
test_init_private_modes_under_open_umask() {
    setup_test_env "init_private_modes"
    trap teardown_test_env EXIT

    local mask path want got
    for mask in 002 000; do
        mkdir "site_$mask" && cd "site_$mask" || return 1
        ( umask "$mask" && "$POLIS_BIN" --json init >/dev/null 2>&1 ) || {
            echo "  init failed under umask $mask" >&2
            return 1
        }
        for path in .polis:700 .polis/keys:700 .polis/keys/id_ed25519:600; do
            want="${path##*:}"
            got=$(stat -c '%a' "${path%:*}" 2>/dev/null || stat -f '%Lp' "${path%:*}")
            if [ "$got" != "$want" ]; then
                echo "  umask $mask: ${path%:*} is $got, want $want" >&2
                return 1
            fi
        done
        cd .. || return 1
    done
    return 0
}

# Run tests
# Test: init on a localhost address doesn't send the site to register (nothing
# outside this computer can reach it), and says how to publish it later
test_init_localhost_hint() {
    setup_test_env "init_localhost_hint"
    trap teardown_test_env EXIT

    local out
    out=$(POLIS_BASE_URL="http://localhost:8765" "$POLIS_BIN" init 2>&1)
    assert_exit_code 0 "$?" || return 1
    if echo "$out" | grep -q "polis register"; then
        echo "  init on localhost suggests polis register:" >&2
        echo "$out" >&2
        return 1
    fi
    echo "$out" | grep -q "only this computer can reach it" || { echo "  no 'only this computer' line:" >&2; echo "$out" >&2; return 1; }
    echo "$out" | grep -q "To publish it later" || { echo "  no 'To publish it later' line" >&2; return 1; }

    # A public address still gets the register hint
    teardown_test_env
    setup_test_env "init_public_hint"
    out=$(POLIS_BASE_URL="https://alice.example.com" "$POLIS_BIN" init 2>&1)
    echo "$out" | grep -q "register with: polis register" || { echo "  a public site lost its register hint:" >&2; echo "$out" >&2; return 1; }
}

# Test: a base address with a path is refused before anything is written
test_init_refuses_address_with_path() {
    setup_test_env "init_address_with_path"
    trap teardown_test_env EXIT

    local addr out
    for addr in "https://example.com/blog" "https://example.com?x=1" "https://me:pw@example.com" "example.com"; do
        if out=$(POLIS_BASE_URL="$addr" "$POLIS_BIN" init 2>&1); then
            echo "  init accepted $addr" >&2
            return 1
        fi
        echo "$out" | grep -q "root of a domain" || { echo "  $addr: no reason given: $out" >&2; return 1; }
        [ ! -e .polis ] && [ ! -e .well-known ] || { echo "  $addr: files were written" >&2; return 1; }
    done
    POLIS_BASE_URL="https://example.com/" "$POLIS_BIN" init > /dev/null 2>&1 || { echo "  a trailing slash was refused" >&2; return 1; }
}

run_test "Init Private Modes Under An Open Umask" test_init_private_modes_under_open_umask
run_test "Init On Localhost Does Not Suggest Register" test_init_localhost_hint
run_test "Init Refuses An Address That Is Not A Site Root" test_init_refuses_address_with_path
run_test "Init Keeps The Key Out Of An Existing Repository" test_init_existing_gitignore
run_test "Write Active Theme Accepts Both Forms" test_write_active_theme_accepts_both_forms
run_test "Random Theme Never Reserved" test_random_theme_never_reserved
run_test "Init Basic" test_init_basic
run_test "Init Custom Directories" test_init_custom_dirs
run_test "Init Already Initialized" test_init_already_initialized
run_test "Init Creates Avatar" test_init_creates_avatar
