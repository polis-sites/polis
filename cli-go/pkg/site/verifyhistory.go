// SPDX-License-Identifier: AGPL-3.0-only

package site

import (
	"fmt"
	"strings"
	"time"
)

// historyTimestampLayout is the one form every key-history timestamp is written
// in, which is what makes EntryAt's string comparison a time comparison.
const historyTimestampLayout = "2006-01-02T15:04:05Z"

// VerifyWithHistory is THE rule for resolving a signature to the key that made
// it, for every signing family.
//
// verify reports whether the artifact's signed bytes verify against a key — each
// type's own predicate, so nothing here rebuilds a signing base. The current key
// is tried first; only if it fails is the key the chain resolves for the
// artifact's CLAIMED signing time tried, and only inside that key's window.
//
// claimed is the artifact's own signing time and field names it for messages
// (`asserted` for an attestation, `updated` for a tag file or licence; a post or
// comment carries several and goes through VerifyWithClaims).
//
// Returns ok, and the retired entry that verified it — nil when the current key
// did. chain must already be trusted (sitecheck.ResolvingChain); nil means
// current key only.
//
// ⛔ This lives here and not in pkg/sitecheck so the JSON family can reach
// it: pkg/attestation and pkg/tag cannot import sitecheck, which imports them.
// It is the same walk, moved, not a second one — sitecheck's
// VerifySignatureWithHistory is now a wrapper.
//
// It is the one-claim form of VerifyWithClaims, kept for the signed JSON types,
// each of which carries exactly one signing time.
func VerifyWithHistory(verify func(key []byte) (bool, error), pubKey []byte, chain *KeyHistoryBlock, claimed, field string) (bool, *KeyHistoryEntry, error) {
	ok, retired, _, err := VerifyWithClaims(verify, pubKey, chain, []SigningClaim{{Time: claimed, Field: field}})
	return ok, retired, err
}

// SigningClaim is one time an artifact claims to have been signed at, inside
// its own signature, and the field it was read from (for messages).
type SigningClaim struct {
	Time  string
	Field string
}

// VerifyWithClaims is VerifyWithHistory for an artifact that carries more than
// one claimed signing time — a post or comment, which keeps its `published:`
// when it is re-signed and records the re-signing as `updated:` or as a new
// version-history entry. The claims are tried in the order given (the most
// recent signing first); the first that resolves a retired key that verifies
// wins, and the claim it was is returned.
//
// ⛔ EVERY CLAIM IS HELD TO ITS WINDOW. A retired key's signature verifies only
// through a claim that falls inside that key's window, so trying several claims
// gives a holder of a retired key nothing it did not have: it could already set
// `published:` inside its window.
//
// ⭐ THE BOUNDARY SECOND BELONGS TO BOTH KEYS. Windows are half-open and
// whole-second, so a signature made in the same second as a rotation claims the
// time that ends the old window and begins the new. A claim equal to a retired
// entry's valid_until therefore also tries that entry, after the one the walk
// lands on. That is what lets an artifact signed in a rotation's own second —
// or under a key whose window is zero-width — verify.
//
// Malformed and empty claims are skipped, never an error of the walk; when no
// claim resolves, the error names each one and why.
func VerifyWithClaims(verify func(key []byte) (bool, error), pubKey []byte, chain *KeyHistoryBlock, claims []SigningClaim) (bool, *KeyHistoryEntry, SigningClaim, error) {
	// The common path, unchanged.
	valid, verr := verify(pubKey)
	if verr == nil && valid {
		return true, nil, SigningClaim{}, nil
	}
	if chain == nil || len(chain.History) == 0 {
		return false, nil, SigningClaim{}, verr
	}

	// Distinct, non-empty claims, in order.
	var distinct []SigningClaim
	seen := map[string]bool{}
	var fields []string
	for _, c := range claims {
		fields = append(fields, c.Field)
		if c.Time == "" || seen[c.Time] {
			continue
		}
		seen[c.Time] = true
		distinct = append(distinct, c)
	}
	if len(distinct) == 0 {
		return false, nil, SigningClaim{}, fmt.Errorf("does not verify against the current key, and the artifact claims no signing time (`%s`), so the key history cannot say which earlier key to try", strings.Join(fields, "`, `"))
	}

	var reasons, short []string
	for _, c := range distinct {
		long, brief, entry := tryClaim(verify, chain, c.Time)
		if entry != nil {
			return true, entry, c, nil
		}
		reasons = append(reasons, long)
		short = append(short, fmt.Sprintf("`%s` %s: %s", c.Field, c.Time, brief))
	}
	if len(distinct) == 1 {
		return false, nil, SigningClaim{}, fmt.Errorf("does not verify against the current key, %s", reasons[0])
	}
	return false, nil, SigningClaim{}, fmt.Errorf("does not verify against the current key, and none of its claimed signing times resolves a retired key that verifies it — %s", strings.Join(short, "; "))
}

// tryClaim resolves one claimed time to the retired entries it may name and
// verifies against each. On failure it returns the reason, in a long form (the
// message a one-claim artifact has always carried) and a short one.
func tryClaim(verify func(key []byte) (bool, error), chain *KeyHistoryBlock, claimed string) (string, string, *KeyHistoryEntry) {
	// The artifact's claim is compared as a string against the history's, so it
	// must be in the history's form. Parsing it here is safe — it is the
	// artifact's field, never a history string that went into a signature.
	if t, perr := time.Parse(historyTimestampLayout, claimed); perr != nil || t.Format(historyTimestampLayout) != claimed {
		return fmt.Sprintf("and the claimed signing time %q is not in the key history's timestamp form (%s), so it cannot be placed in the history", claimed, historyTimestampLayout),
			"not in the key history's timestamp form", nil
	}

	candidates := RetiredEntriesFor(chain, claimed)
	if len(candidates) == 0 {
		if _, ok := chain.EntryAt(claimed); !ok {
			return fmt.Sprintf("and the claimed signing time %s falls outside every key's window in the site's published history", claimed),
				"outside every key's window", nil
		}
		// A retired key's window has an end, and a signature claiming a time
		// after it is not resolved to that key — which is how the window is
		// enforced even though the claim inside it cannot be checked.
		return fmt.Sprintf("and the claimed signing time %s falls inside the current key's window, so no retired key applies", claimed),
			"inside the current key's window", nil
	}

	var epochs []string
	for i := range candidates {
		ok, rerr := verify([]byte(candidates[i].Key))
		if rerr == nil && ok {
			return "", "", &candidates[i]
		}
		epochs = append(epochs, fmt.Sprintf("epoch %d's key", candidates[i].Epoch))
	}
	tried := strings.Join(epochs, " or ")
	return fmt.Sprintf("nor against %s, which the site's published history resolves for the claimed signing time %s", tried, claimed),
		tried + " does not verify it", nil
}

// RetiredEntriesFor is every retired entry a claimed signing time may name:
// the one the walk lands on (EntryAt), when it is retired, then each retired
// entry whose window ENDS at that time — the boundary second, which belongs to
// both keys. A zero-width window (valid_from == valid_until) is reachable only
// this way.
func RetiredEntriesFor(chain *KeyHistoryBlock, claimed string) []KeyHistoryEntry {
	if chain == nil || claimed == "" {
		return nil
	}
	var out []KeyHistoryEntry
	landed, ok := chain.EntryAt(claimed)
	if ok && landed.ValidUntil != "" {
		out = append(out, landed)
	}
	for _, e := range chain.History {
		if e.ValidUntil != claimed {
			continue
		}
		if ok && e.Epoch == landed.Epoch {
			continue
		}
		out = append(out, e)
	}
	return out
}

// ZeroWidthWindows returns every retired entry whose window is empty
// (valid_from == valid_until): a rotation made in the same second as the one
// before it. ⛔ Such a chain is still valid and is never rebuilt — its handover
// signatures cover these exact strings. It is reported, because only the
// boundary rule lets anything signed under that key verify, and a verifier that
// predates the rule cannot reach it at all.
func ZeroWidthWindows(chain *KeyHistoryBlock) []KeyHistoryEntry {
	if chain == nil {
		return nil
	}
	var out []KeyHistoryEntry
	for _, e := range chain.History {
		if e.ValidUntil != "" && e.ValidUntil == e.ValidFrom {
			out = append(out, e)
		}
	}
	return out
}
