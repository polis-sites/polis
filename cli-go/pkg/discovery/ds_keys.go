// SPDX-License-Identifier: AGPL-3.0-only

package discovery

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultDSKeyTTL is how long a DSKeys entry is trusted before it is fetched
// again. It is the bound on how stale a cached DS key can be: a key the DS
// changes or withdraws is picked up within this long, or at the next run,
// whichever comes first.
const DefaultDSKeyTTL = 10 * time.Minute

// DSKeys fetches discovery-service public keys, at most once per
// (discovery service, key id) per TTL, for every caller that shares it.
//
// ⭐ One run, one fetch per key. Every registration and every witness names the
// same few DS keys, and the DS limits its key endpoint to 30 requests an hour
// per address. A fetch per site used that budget up and turned good
// attestations into "not checked". A run (a canary, a Judge sweep, one
// `polis validate`) builds one DSKeys and hands it to everything that verifies
// against a DS key.
//
// ⚠️ A FAILURE IS CACHED TOO, for the same TTL. One refusal is not retried for
// every site that names the same key: that retry is exactly what spends the
// limit. The caller reports the attestation as NOT CHECKED, as it would for
// any unreachable DS.
//
// Verification is not weakened: a key id names one key, the key is still fetched
// from the DS that signed, and an entry expires after TTL, so a key the DS
// rotates or withdraws is seen within TTL (DefaultDSKeyTTL). An empty key id
// means the DS's CURRENT key, which a rotation does change; it is cached under
// the same TTL.
type DSKeys struct {
	hc        *http.Client
	requestID string
	caller    string
	ttl       time.Duration
	now       func() time.Time

	mu        sync.Mutex
	entries   map[string]dsKeyEntry
	histories map[string]dsHistoryEntry
	fetches   int
}

type dsHistoryEntry struct {
	history *DSKeyHistory
	err     error
	at      time.Time
}

type dsKeyEntry struct {
	key string
	err error
	at  time.Time
}

// NewDSKeys returns an empty key set. hc nil means a default client with a 10s
// timeout. requestID, when set, is sent as X-Request-Id on every fetch.
func NewDSKeys(hc *http.Client, requestID string) *DSKeys {
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &DSKeys{hc: hc, requestID: requestID, ttl: DefaultDSKeyTTL, now: time.Now, entries: map[string]dsKeyEntry{}, histories: map[string]dsHistoryEntry{}}
}

// WithCaller names the role inside this program (`judge`) on every fetch's
// User-Agent (UserAgent), so a DS request log can tell one caller's key
// fetches from another's. It returns k.
func (k *DSKeys) WithCaller(role string) *DSKeys {
	k.caller = role
	return k
}

// WithTTL sets how long an entry is trusted; zero or less keeps the default.
// It returns k.
func (k *DSKeys) WithTTL(ttl time.Duration) *DSKeys {
	if ttl > 0 {
		k.ttl = ttl
	}
	return k
}

// TTL is the bound on a cached key's age.
func (k *DSKeys) TTL() time.Duration { return k.ttl }

// Fetches is the number of requests this set has made to discovery services'
// key endpoints (a current key, or a key by id). A key-history read
// (.well-known/polis, which is not rate-limited) is not counted.
func (k *DSKeys) Fetches() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.fetches
}

// Key returns the public key ds publishes under keyID ("" for its current key),
// fetching it only when this set holds no live entry for (ds, keyID).
//
// The lock is held across the fetch on purpose: concurrent callers asking for
// the same key wait for one fetch instead of each making their own.
func (k *DSKeys) Key(ds, keyID string) (string, error) {
	ds = strings.TrimRight(ds, "/")
	cacheKey := ds + "\x00" + keyID
	k.mu.Lock()
	defer k.mu.Unlock()
	if e, ok := k.entries[cacheKey]; ok && k.now().Sub(e.at) < k.ttl {
		return e.key, e.err
	}
	if keyID != "" {
		// ⭐ A key the DS's signed history names is taken from the history: the
		// chain of handovers is the evidence that it was the DS's key, which a
		// fetch by id alone cannot give. A key the history does not name (one
		// retired before the DS published a history), or a DS that publishes
		// none, or one whose history does not verify, falls back to the fetch by
		// id, exactly as before the history existed: the history adds evidence
		// and never withholds a key.
		if h := k.historyLocked(ds); h != nil {
			if e, ok := h.Lookup(keyID); ok {
				if key, err := ensureSSHFormat(e.Key); err == nil {
					k.entries[cacheKey] = dsKeyEntry{key: key, at: k.now()}
					return key, nil
				}
			}
		}
	}
	k.fetches++
	var key string
	var err error
	if keyID == "" {
		key, _, err = NewDSKeyCacheWithHTTP(ds, 0, k.hc).As(k.caller).GetKey()
	} else {
		key, err = fetchDSPublicKey(k.hc, ds, keyID, k.requestID, k.caller)
	}
	k.entries[cacheKey] = dsKeyEntry{key: key, err: err, at: k.now()}
	return key, err
}

// History returns ds's published key history, verified, or the reason it has
// none to offer (ErrNoDSKeyHistory for a DS that publishes none). It is read at
// most once per DS per TTL, failures included.
func (k *DSKeys) History(ds string) (*DSKeyHistory, error) {
	ds = strings.TrimRight(ds, "/")
	k.mu.Lock()
	defer k.mu.Unlock()
	k.historyLocked(ds)
	e := k.histories[ds]
	return e.history, e.err
}

// historyLocked is History with k.mu held; nil when there is no usable history.
func (k *DSKeys) historyLocked(ds string) *DSKeyHistory {
	if e, ok := k.histories[ds]; ok && k.now().Sub(e.at) < k.ttl {
		return e.history
	}
	h, err := fetchDSKeyHistory(k.hc, ds, k.requestID, k.caller)
	k.histories[ds] = dsHistoryEntry{history: h, err: err, at: k.now()}
	return h
}
