#!/bin/bash
# test_signing_vectors.sh - the bash verifier against the published test vectors
#
# docs/signet/spec/test-vectors.json holds byte-exact signed artifacts generated
# by the Go implementation. This runs bash's OWN code over them: the frontmatter
# strip, the canonicalizer and verify_remote_signature. A vector bash can't
# verify is content a bash user would be told was tampered with.

VECTORS="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)/docs/signet/spec/test-vectors.json"

# Pull the verifier and what it calls out of the CLI, by name; sourcing the whole
# script would run it. A renamed function fails the test rather than skipping it.
_vector_source() {
    local f fns=""
    for f in extract_frontmatter_block strip_frontmatter_key markdown_object_type canonicalize_content verify_remote_signature; do
        fns=$(sed -n "/^$f()/,/^}/p" "$POLIS_BIN")
        if [ -z "$fns" ]; then
            log_error "$f is not in $POLIS_BIN"
            return 1
        fi
        eval "$fns"
    done
}

_vector() { jq -r --arg n "$1" --arg f "$2" '.vectors[] | select(.name == $n) | .[$f]' "$VECTORS"; }
_vector_key() { jq -r --arg n "$1" '(.vectors[] | select(.name == $n) | .key) as $k | .keys[] | select(.name == $k) | .public_key' "$VECTORS"; }

# Test: every markdown vector verifies through bash's verifier, and a change does not
test_vectors_markdown() {
    _vector_source || return 1
    local name file base key names seen=0
    names=$(jq -r '.vectors[] | select(.family == "markdown") | .name' "$VECTORS")
    for name in $names; do
        # `x` keeps the trailing newlines that $(...) would drop.
        file=$(_vector "$name" file; printf x); file="${file%$'\n'x}"
        base=$(jq -j --arg n "$name" '.vectors[] | select(.name == $n) | .signing_base' "$VECTORS"; printf x); base="${base%x}"
        key=$(_vector_key "$name")

        local rebuilt
        rebuilt=$(strip_frontmatter_key "$file" signature)
        [ "$(markdown_object_type "$file")" = "comment" ] && rebuilt=$(strip_frontmatter_key "$rebuilt" author)
        rebuilt=$(canonicalize_content "$rebuilt"; printf x); rebuilt="${rebuilt%x}"
        if [ "$rebuilt" != "$base" ]; then
            log_error "$name: bash rebuilds different signed bytes"
            diff <(printf '%s' "$base") <(printf '%s' "$rebuilt") | head -5
            return 1
        fi
        if ! verify_remote_signature "$file" "$key" "vector"; then
            log_error "$name: bash does not verify it"
            return 1
        fi
        if verify_remote_signature "$file"$'\n\nadded after signing' "$key" "vector"; then
            log_error "$name: bash accepted it with a line added"
            return 1
        fi
        seen=$((seen + 1))
    done
    if [ "$seen" -lt 2 ]; then
        log_error "expected a post and a comment vector, saw $seen"
        return 1
    fi
    log "  [OK] $seen markdown vectors verify"
}

# Test: the JSON families' published bytes and signatures verify with the tool bash uses
test_vectors_json() {
    local name names dir seen=0
    dir=$(mktemp -d)
    names=$(jq -r '.vectors[] | select(.family != "markdown") | .name' "$VECTORS")
    for name in $names; do
        echo "vector $(_vector_key "$name")" > "$dir/allowed"
        _vector "$name" signature > "$dir/sig"
        jq -j --arg n "$name" '.vectors[] | select(.name == $n) | .signing_base' "$VECTORS" > "$dir/base"
        if ! ssh-keygen -Y verify -f "$dir/allowed" -I vector -n file -s "$dir/sig" < "$dir/base" > /dev/null 2>&1; then
            log_error "$name: ssh-keygen does not verify it"
            rm -rf "$dir"
            return 1
        fi
        seen=$((seen + 1))
    done
    rm -rf "$dir"
    if [ "$seen" -lt 5 ]; then
        log_error "expected the JSON vectors, saw $seen"
        return 1
    fi
    log "  [OK] $seen JSON vectors verify"
}

# Test: bash rebuilds a tag's signed bytes exactly, escapes included
test_vectors_tag() {
    local fns file want got
    fns=$(sed -n '/^tag_canonical_json()/,/^}/p' "$POLIS_BIN")
    if [ -z "$fns" ]; then
        log_error "tag_canonical_json is not in $POLIS_BIN"
        return 1
    fi
    eval "$fns"
    file=$(mktemp)
    jq '.vectors[] | select(.name == "tag") | .fields' "$VECTORS" > "$file"
    want=$(_vector tag signing_base)
    got=$(tag_canonical_json "$file")
    if [ "$got" != "$want" ]; then
        log_error "bash rebuilds different bytes for the tag vector: $got"
        rm -f "$file"
        return 1
    fi

    jq '.vectors[] | select(.name == "tag") | .fields | .targets[0].uri = "https://bob.example/?a=1&b=<2>\u2028\u2029"' "$VECTORS" > "$file"
    got=$(tag_canonical_json "$file" | jq -Rr 'capture("\"uri\":\"(?<u>[^\"]*)\"").u')
    rm -f "$file"
    want='https://bob.example/?a=1\u0026b=\u003c2\u003e\u2028\u2029'
    if [ "$got" != "$want" ]; then
        log_error "the five escaped characters must be written as Go writes them: got $got"
        return 1
    fi
    log "  [OK] a tag's signed bytes match"
}

run_test "Published Tag Vector Rebuilds In Bash" test_vectors_tag
run_test "Published Markdown Vectors Verify In Bash" test_vectors_markdown
run_test "Published JSON Vectors Verify With ssh-keygen" test_vectors_json
