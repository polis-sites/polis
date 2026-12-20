// SPDX-License-Identifier: AGPL-3.0-only

package ops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/polis-sites/polis/cli-go/pkg/announce"
	"github.com/polis-sites/polis/cli-go/pkg/comment"
	"github.com/polis-sites/polis/cli-go/pkg/connection"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/publish"
	"github.com/polis-sites/polis/cli-go/pkg/remote"
	"github.com/polis-sites/polis/cli-go/pkg/signing"
	sitepkg "github.com/polis-sites/polis/cli-go/pkg/site"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// How the discovery service below behaves.
const (
	dsWell   = iota
	dsSilent // accepts the connection, does nothing, never answers
	dsDeaf   // does what it is asked, and never answers
	dsRefuse // answers every write 403
)

type dsRelation struct {
	status, updated, agent string
}

// modelDS keeps what the real discovery service would: the content it lists,
// how often a follow was announced less how often its end was, and blessings.
type modelDS struct {
	*httptest.Server
	mu        sync.Mutex
	mode      int
	hold      map[string]chan struct{} // path: requests wait for it to close
	gone      chan struct{}
	content   map[string]string // address -> version, while listed
	follows   map[string]int
	relations map[string]*dsRelation // by the comment's address
	writes    []string
	priv, pub []byte
}

func newModelDS(t *testing.T) *modelDS {
	t.Helper()
	d := &modelDS{gone: make(chan struct{}), hold: map[string]chan struct{}{}, content: map[string]string{}, follows: map[string]int{}, relations: map[string]*dsRelation{}}
	var err error
	if d.priv, d.pub, err = signing.GenerateKeypair(); err != nil {
		t.Fatal(err)
	}
	d.Server = httptest.NewServer(d)
	t.Cleanup(d.Close)
	t.Cleanup(func() { close(d.gone) })
	return d
}

func (d *modelDS) set(mode int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mode = mode
}

func (d *modelDS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL, Version, Type, Action, Agent string
		SourceURL                         string `json:"source_url"`
		Payload                           struct {
			Target string `json:"target_domain"`
		}
	}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	d.mu.Lock()
	mode, wait := d.mode, d.hold[r.URL.Path]
	d.mu.Unlock()
	if wait != nil {
		<-wait
	}
	status, answer := http.StatusOK, map[string]any{"success": true}
	if r.Method == http.MethodPost && mode == dsRefuse {
		status, answer = http.StatusForbidden, map[string]any{"error": "no"}
	} else if mode != dsSilent {
		status, answer = d.do(r, body.Type, body.URL, body.Version, body.SourceURL, body.Action, body.Agent, body.Payload.Target)
	}
	if mode == dsSilent || mode == dsDeaf {
		select {
		case <-d.gone:
		case <-r.Context().Done():
		}
		panic(http.ErrAbortHandler)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(answer)
}

func (d *modelDS) do(r *http.Request, typ, url, version, source, action, agent, target string) (int, map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := r.URL.Query()
	signed := func(data map[string]any) map[string]any {
		raw, _ := json.Marshal(data)
		var plain map[string]any
		_ = json.Unmarshal(raw, &plain)
		sig, _ := signing.SignContent([]byte(discovery.BuildCanonicalJSON(plain)), d.priv)
		plain["ds_signature"], plain["ds_key_id"] = sig, "k1"
		return plain
	}
	if r.Method == http.MethodPost {
		d.writes = append(d.writes, strings.TrimSpace(r.URL.Path+" "+typ+action+" "+url+source+target))
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /.well-known/polis":
		return 200, map[string]any{"public_key": string(d.pub), "key_id": "k1"}
	case "GET /v1/content/check":
		v, ok := d.content[q.Get("url")]
		return 200, map[string]any{"exists": ok, "version": v}
	case "GET /v1/content":
		recs := []any{}
		for u, v := range d.content {
			recs = append(recs, map[string]any{"url": u, "version": v})
		}
		return 200, signed(map[string]any{"count": len(recs), "records": recs})
	case "POST /v1/content":
		d.content[url] = version
		return 200, map[string]any{"success": true, "status": "created", "relationship_status": "pending"}
	case "POST /v1/content/unpublish":
		if _, ok := d.content[url]; !ok {
			return 404, map[string]any{"error": "Content not found"}
		}
		delete(d.content, url)
	case "POST /v1/stream":
		if typ == "pub.polis.follow.announced" {
			d.follows[target]++
		} else if typ == "pub.polis.follow.removed" {
			d.follows[target]--
		}
	case "GET /v1/relationships/followed":
		targets := []string{}
		for t, n := range d.follows {
			if n > 0 {
				targets = append(targets, t)
			}
		}
		return 200, signed(map[string]any{"targets": targets})
	case "GET /v1/relationships":
		recs := []any{}
		for u, rel := range d.relations {
			if rel.status == q.Get("status") {
				recs = append(recs, map[string]any{"id": 1, "source_url": u, "target_url": "https://alice.example/p.md", "status": rel.status, "updated_at": rel.updated})
			}
		}
		return 200, signed(map[string]any{"count": len(recs), "records": recs})
	case "POST /v1/relationships":
		d.relations[source] = &dsRelation{status: map[string]string{"grant": "granted", "deny": "denied"}[action],
			updated: time.Now().UTC().Format(time.RFC3339Nano), agent: agent}
	}
	return 200, map[string]any{"success": true}
}

// owedSite is a registered site whose announcements wait briefly, then go on in
// the background as a server's do.
type owedSite struct {
	OwedSite
	ds     *modelDS
	tasks  sync.WaitGroup
	author string // another site's address, to follow
	client *http.Client
}

const owedBase = "https://alice.example"

func newOwedSite(t *testing.T) *owedSite {
	t.Helper()
	ds := newModelDS(t)
	dir := t.TempDir()
	if _, err := sitepkg.Init(storage.At(dir), sitepkg.InitOptions{BaseURL: owedBase, SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(filepath.Join(dir, ".polis", "keys", "id_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	site := storage.At(dir)
	if err := discovery.WriteRegistrationMarker(site, ds.URL, "alice.example", ""); err != nil {
		t.Fatal(err)
	}
	author := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version":"1","author":"Bob","public_key":"ssh-ed25519 AAAA"}`))
	}))
	t.Cleanup(author.Close)
	return &owedSite{OwedSite: OwedSite{Site: site, PrivateKey: key, BaseURL: owedBase, DiscoveryURL: ds.URL}, ds: ds, author: author.URL, client: author.Client()}
}

func (s *owedSite) host() *publish.Announcer {
	return &publish.Announcer{Wait: 100 * time.Millisecond, Background: &s.tasks}
}

func (s *owedSite) post(t *testing.T, text string) *publish.PublishResult {
	t.Helper()
	res, err := publish.PublishPost(s.Site, text, "hello", s.PrivateKey, &publish.Config{DiscoveryURL: s.DiscoveryURL, BaseURL: s.BaseURL, Announcer: s.host()})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (s *owedSite) unpublish(t *testing.T, path string) *UnpublishResult {
	t.Helper()
	start := time.Now()
	res, err := Unpublish(s.Site, path, s.BaseURL, s.DiscoveryURL, s.PrivateKey, Announcing(s.host(), nil, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("unpublishing took %s", took)
	}
	return res
}

func (s *owedSite) comment(t *testing.T) (*comment.SignedComment, CommentSent) {
	t.Helper()
	signed, sent, err := WriteComment(CommentSite{Site: s.Site, PrivateKey: s.PrivateKey, BaseURL: s.BaseURL, DiscoveryURL: s.DiscoveryURL,
		Announcer: Announcing(s.host(), nil, "", nil)}, &comment.CommentDraft{InReplyTo: "https://bob.example/content/pub.polis.core/post/20260101/x.md", Content: "Yes."})
	if err != nil {
		t.Fatal(err)
	}
	return signed, sent
}

func (s *owedSite) followSite() FollowSite {
	return FollowSite{Site: s.Site, PrivateKey: s.PrivateKey, BaseURL: s.BaseURL, DiscoveryURL: s.DiscoveryURL,
		DS: discovery.NewAuthenticatedClient(s.DiscoveryURL, "alice.example", s.PrivateKey), Remote: remote.NewClientWithHTTP(s.client), Announcer: s.host()}
}

func (s *owedSite) follow(t *testing.T, ctx context.Context) string {
	t.Helper()
	res, err := Follow(ctx, s.followSite(), s.author)
	if err != nil {
		t.Fatal(err)
	}
	return res.Discovery
}

func (s *owedSite) unfollow(t *testing.T) string {
	t.Helper()
	res, err := Unfollow(context.Background(), s.followSite(), s.author)
	if err != nil {
		t.Fatal(err)
	}
	return res.Discovery
}

func (s *owedSite) followed() int {
	s.ds.mu.Lock()
	defer s.ds.mu.Unlock()
	return s.ds.follows[discovery.ExtractDomainFromURL(s.author)]
}

func (s *owedSite) listed(path string) string {
	s.ds.mu.Lock()
	defer s.ds.mu.Unlock()
	return s.ds.content[owedBase+"/"+path]
}

func (s *owedSite) owes(t *testing.T) []announce.Item {
	t.Helper()
	items, err := announce.Owed(s.Site, s.DiscoveryURL)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// sendOwed is a later pass, with the service answering again.
func (s *owedSite) sendOwed(t *testing.T) OwedSent {
	t.Helper()
	s.ds.set(dsWell)
	out, err := SendOwed(s.OwedSite, 0)
	if err != nil || out.Left != 0 {
		t.Errorf("SendOwed = %+v, %v", out, err)
	}
	return out
}

// drop runs the background out, every request it makes dropped unanswered.
func (s *owedSite) drop() {
	done := make(chan struct{})
	go func() { s.tasks.Wait(); close(done) }()
	for {
		s.ds.CloseClientConnections()
		select {
		case <-done:
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// A post taken down while the discovery service is silent: it is off the site
// at once, the answer says what is pending, and the service is told later.
func TestAnUnpublishIsSentLater(t *testing.T) {
	s := newOwedSite(t)
	p := s.post(t, "# Hello\n\none\n")
	if p.Discovery != publish.DiscoveryRegistered {
		t.Fatalf("setup: %+v", p)
	}
	s.ds.set(dsSilent)
	if res := s.unpublish(t, p.Path); res.Discovery != announce.Pending {
		t.Errorf("discovery = %q, want pending", res.Discovery)
	}
	if ok, _ := s.Site.Store().Exists(t.Context(), p.Path); ok {
		t.Error("the post is still on the site")
	}
	s.drop()
	if s.listed(p.Path) == "" || len(s.owes(t)) != 1 {
		t.Fatalf("setup: listed %q, owed %v", s.listed(p.Path), s.owes(t))
	}
	if out := s.sendOwed(t); out.Unpublished != 1 || s.listed(p.Path) != "" {
		t.Errorf("sent %+v; still listed: %q", out, s.listed(p.Path))
	}
}

// An unpublish the service did, whose answer was lost, is settled by asking
// again, not reported as a failure for ever.
func TestAnUnpublishThatLandedUnansweredIsSettled(t *testing.T) {
	s := newOwedSite(t)
	p := s.post(t, "# Hello\n\none\n")
	s.ds.set(dsDeaf)
	s.unpublish(t, p.Path)
	s.drop()
	if s.listed(p.Path) != "" || len(s.owes(t)) != 1 {
		t.Fatalf("setup: listed %q, owed %v", s.listed(p.Path), s.owes(t))
	}
	s.sendOwed(t)
}

// ⛔ A registration still being made when its post is taken down never lands
// after the unpublish, and the unpublish does not wait for it.
func TestARegistrationNeverLandsAfterTheUnpublish(t *testing.T) {
	s := newOwedSite(t)
	release := make(chan struct{})
	s.ds.hold["/v1/content"] = release
	p := s.post(t, "# Hello\n\none\n")
	if p.Discovery != publish.DiscoveryPending {
		t.Fatalf("setup: %+v", p)
	}
	if res := s.unpublish(t, p.Path); res.Discovery != announce.Pending {
		t.Errorf("discovery = %q, want pending", res.Discovery)
	}
	close(release)
	s.tasks.Wait()
	if v := s.listed(p.Path); v != "" {
		t.Errorf("the service lists a post that was taken down: %s\n%v", v, s.ds.writes)
	}
	if owed := s.owes(t); len(owed) != 0 {
		t.Errorf("still owed: %v", owed)
	}
	// Nor a later try of a registration that failed.
	if n, left, err := publish.RegisterOwedPosts(s.Site, s.PrivateKey, &publish.Config{DiscoveryURL: s.DiscoveryURL, BaseURL: s.BaseURL}, 0); n != 0 || left != 0 || err != nil {
		t.Errorf("a post that is gone was registered: %d, %d, %v", n, left, err)
	}
}

// ⛔ A late unpublish never takes down a post published again since, at the
// same address with the same words; the service ends with it listed.
func TestALateUnpublishSparesAPostPublishedAgain(t *testing.T) {
	for name, again := range map[string]int{"the service answers": dsWell, "the service is still silent": dsSilent} {
		t.Run(name, func(t *testing.T) {
			s := newOwedSite(t)
			p := s.post(t, "# Hello\n\none\n")
			s.ds.set(dsSilent)
			taken := s.unpublish(t, p.Path)
			s.drop()
			// Publishing a draft removes it, which frees its address.
			if err := s.Site.Store().Delete(t.Context(), taken.DraftKey); err != nil {
				t.Fatal(err)
			}
			s.ds.set(again)
			back := s.post(t, "# Hello\n\none\n")
			if back.Path != p.Path {
				t.Fatalf("setup: published again at %s, not %s", back.Path, p.Path)
			}
			s.drop()
			s.sendOwed(t)
			if _, left, err := publish.RegisterOwedPosts(s.Site, s.PrivateKey, &publish.Config{DiscoveryURL: s.DiscoveryURL, BaseURL: s.BaseURL}, 0); left != 0 || err != nil {
				t.Errorf("left %d, %v", left, err)
			}
			if v := s.listed(p.Path); v != back.Version {
				t.Errorf("the service lists %q, want %q\n%v", v, back.Version, s.ds.writes)
			}
		})
	}
}

// A comment made while the service is silent is on the site, its answer says it
// was not sent, and it is sent later, once, as it then stands.
func TestACommentIsSentLater(t *testing.T) {
	s := newOwedSite(t)
	s.ds.set(dsSilent)
	start := time.Now()
	signed, sent := s.comment(t)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("commenting took %s", took)
	}
	fields := CommentSentFields(sent, nil)
	if fields["sent"] != false || fields["discovery"] != announce.Pending || fields["message"] == "" || fields["send_error"] != nil {
		t.Errorf("the answer = %v", fields)
	}
	s.drop()
	owed := s.owes(t)
	if len(owed) != 1 || owed[0].Kind != announce.Comment || !strings.HasSuffix(owed[0].Of, signed.Meta.ID+".md") {
		t.Fatalf("owed = %v", owed)
	}
	s.ds.set(dsWell)
	if out := s.sendOwed(t); out.Comments != 1 || s.listed(owed[0].Of) != signed.Meta.CommentVersion {
		t.Errorf("sent %+v, listed %q", out, s.listed(owed[0].Of))
	}
	// Taken down before it was ever sent: nothing is sent for it.
	s.ds.set(dsSilent)
	signed2, _ := s.comment(t)
	s.drop()
	path := ""
	for _, o := range s.owes(t) {
		path = o.Of
	}
	if signed2.Meta.ID == signed.Meta.ID || !strings.Contains(path, signed2.Meta.ID) {
		t.Fatalf("setup: %s, owed %s", signed2.Meta.ID, path)
	}
	s.unpublish(t, path)
	s.drop()
	if out := s.sendOwed(t); out.Comments != 0 || s.listed(path) != "" {
		t.Errorf("sent %+v; a comment that was taken down is listed: %q", out, s.listed(path))
	}
}

// A comment the service has, though its answer was lost, is not sent twice.
func TestACommentThatLandedUnansweredIsNotSentAgain(t *testing.T) {
	s := newOwedSite(t)
	s.ds.set(dsDeaf)
	s.comment(t)
	s.drop()
	if out := s.sendOwed(t); out.Comments != 0 {
		t.Errorf("sent %+v again", out)
	}
}

// What the service refuses is said, as it always was, and not asked again.
func TestARefusalIsSaidAndNotOwed(t *testing.T) {
	s := newOwedSite(t)
	p := s.post(t, "# Hello\n\none\n")
	s.ds.set(dsRefuse)
	if _, sent := s.comment(t); sent.Err == nil || !strings.Contains(sent.Err.Error(), "403") || !strings.HasPrefix(sent.Discovery, announce.Failed) {
		t.Errorf("a refused comment = %+v", sent)
	}
	if got := s.follow(t, context.Background()); !strings.HasPrefix(got, announce.Failed) {
		t.Errorf("a refused follow = %q", got)
	}
	if res := s.unpublish(t, p.Path); !strings.HasPrefix(res.Discovery, announce.Failed) {
		t.Errorf("a refused unpublish = %q", res.Discovery)
	}
	if owed := s.owes(t); len(owed) != 0 {
		t.Errorf("owed after a refusal: %v", owed)
	}
}

// A follow and an unfollow made while the service is silent are told it later.
func TestAFollowAndAnUnfollowAreSentLater(t *testing.T) {
	s := newOwedSite(t)
	s.ds.set(dsSilent)
	start := time.Now()
	if got := s.follow(t, context.Background()); got != announce.Pending {
		t.Errorf("discovery = %q, want pending", got)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("following took %s", took)
	}
	s.drop()
	if out := s.sendOwed(t); out.Follows != 1 || s.followed() != 1 {
		t.Errorf("sent %+v, followed %d", out, s.followed())
	}
	s.ds.set(dsSilent)
	if got := s.unfollow(t); got != announce.Pending {
		t.Errorf("discovery = %q, want pending", got)
	}
	s.drop()
	if out := s.sendOwed(t); out.Follows != 1 || s.followed() != 0 {
		t.Errorf("sent %+v, followed %d", out, s.followed())
	}
}

// An unfollow made with the bash CLI, which keeps no list, is announced by the
// same command here, though the author is already off the list.
func TestUnfollowingAnAuthorAlreadyGoneAnnouncesIt(t *testing.T) {
	s := newOwedSite(t)
	s.ds.follows[discovery.ExtractDomainFromURL(s.author)] = 1
	if got := s.unfollow(t); got != announce.Registered || s.followed() != 0 {
		t.Errorf("discovery = %q, followed %d", got, s.followed())
	}
}

// ⛔ However follows and unfollows overlap, and whatever became of each
// announcement, the service ends as the follow list does: never an announce
// after the unfollow, never one counted twice, never an end without a start.
func TestALateFollowNeverUndoesAnUnfollow(t *testing.T) {
	for name, mode := range map[string]int{"never reached it": dsSilent, "reached it, unanswered": dsDeaf} {
		t.Run(name, func(t *testing.T) {
			for _, again := range []bool{false, true} {
				s := newOwedSite(t)
				s.ds.set(mode)
				s.follow(t, context.Background())
				s.unfollow(t)
				want := 0
				if again {
					s.follow(t, context.Background())
					want = 1
				}
				s.drop()
				s.sendOwed(t)
				if got := s.followed(); got != want {
					t.Errorf("followed again %v: the service counts %d, want %d\n%v", again, got, want, s.ds.writes)
				}
			}
		})
	}
	t.Run("the first is still being sent", func(t *testing.T) {
		s := newOwedSite(t)
		release := make(chan struct{})
		s.ds.hold["/v1/stream"] = release
		s.follow(t, context.Background())
		s.unfollow(t)
		close(release)
		s.tasks.Wait()
		if got := s.followed(); got != 0 || len(s.owes(t)) != 0 {
			t.Errorf("the service counts %d, owed %v\n%v", got, s.owes(t), s.ds.writes)
		}
	})
}

// ⛔ A late follow blesses what it would have blessed then, and never overturns
// what the owner decided since.
func TestALateFollowNeverOverturnsALaterDecision(t *testing.T) {
	s := newOwedSite(t)
	waiting, denied := s.author+"/a.md", s.author+"/b.md"
	before := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	s.ds.relations[waiting] = &dsRelation{status: "pending", updated: before}
	s.ds.relations[denied] = &dsRelation{status: "pending", updated: before}
	s.ds.set(dsSilent)
	s.follow(t, context.Background())
	s.drop()
	s.ds.relations[denied] = &dsRelation{status: "denied", updated: time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)}
	s.sendOwed(t)
	if got := s.ds.relations[waiting].status; got != "granted" {
		t.Errorf("the comment waiting then is %s, want granted", got)
	}
	if got := s.ds.relations[denied].status; got != "denied" {
		t.Errorf("the comment denied since is %s", got)
	}
}

// ⛔ The blessings an agent's follow causes are sent later only while its grant
// stands, and marked; withdrawn, the follow itself (in the owner's signed
// list) is still announced and nothing more is decided for the owner.
func TestALateFollowUsesNoWithdrawnGrant(t *testing.T) {
	for name, withdrawn := range map[string]bool{"the grant stands": false, "the grant was withdrawn": true} {
		t.Run(name, func(t *testing.T) {
			s := newOwedSite(t)
			cfg := connection.Config{Site: s.Site, BaseURL: owedBase, PrivateKey: s.PrivateKey}
			grant, err := connection.Issue(cfg, "Claude Desktop", "", []string{"read", "follow"})
			if err != nil {
				t.Fatal(err)
			}
			live, err := connection.Resolve(s.Site, grant.URL)
			if err != nil {
				t.Fatal(err)
			}
			ctx := WithGrantSlot(context.Background())
			if !SetGrant(ctx, live) {
				t.Fatal("no grant slot")
			}
			u := s.author + "/a.md"
			s.ds.relations[u] = &dsRelation{status: "pending", updated: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)}
			s.ds.set(dsSilent)
			s.follow(t, ctx)
			s.drop()
			if owed := s.owes(t); len(owed) != 1 || owed[0].Grant != grant.URL {
				t.Fatalf("owed = %v", owed)
			}
			want, agent := "granted", "Claude Desktop"
			if withdrawn {
				if err := connection.Withdraw(cfg, grant.ID); err != nil {
					t.Fatal(err)
				}
				want, agent = "pending", ""
			}
			s.sendOwed(t)
			if got := s.ds.relations[u]; got.status != want || got.agent != agent {
				t.Errorf("the comment is %+v, want %s by %q", got, want, agent)
			}
			if s.followed() != 1 {
				t.Errorf("the follow is announced %d times", s.followed())
			}
		})
	}
}

// A post moved while the service was silent, then taken down, is taken down at
// the address the service knows.
func TestUnpublishingAPostWhoseMoveWasNeverTold(t *testing.T) {
	s := newOwedSite(t)
	p := s.post(t, "# Hello\n\none\n")
	s.ds.set(dsSilent)
	to := "/writing/hello"
	moved, err := publish.RepublishPostAtAs(s.Site, p.Path, "# Hello\n\ntwo\n", &to, s.PrivateKey, discovery.AgentMarker{},
		&publish.Config{DiscoveryURL: s.DiscoveryURL, BaseURL: s.BaseURL, Announcer: s.host()})
	if err != nil {
		t.Fatal(err)
	}
	s.drop()
	s.unpublish(t, moved.Path)
	s.drop()
	s.sendOwed(t)
	if v := s.listed(p.Path); v != "" {
		t.Errorf("the service still lists the post at its old address: %s", v)
	}
}

// With no background, as on the command line, the wait is the whole of it.
func TestWithNoBackgroundAnAnnouncementStopsAtTheWait(t *testing.T) {
	s := newOwedSite(t)
	p := s.post(t, "# Hello\n\none\n")
	s.ds.set(dsSilent)
	host := &publish.Announcer{Wait: 200 * time.Millisecond}
	start := time.Now()
	res, err := Unpublish(s.Site, p.Path, s.BaseURL, s.DiscoveryURL, s.PrivateKey, Announcing(host, nil, "", nil))
	if err != nil || !strings.HasPrefix(res.Discovery, announce.Failed) || !strings.HasSuffix(res.Discovery, discovery.ErrNotInTime.Error()) {
		t.Errorf("unpublish = %+v, %v", res, err)
	}
	c := s.followSite()
	c.Announcer = host
	f, err := Follow(context.Background(), c, s.author)
	if err != nil || !strings.HasPrefix(f.Discovery, announce.Failed) {
		t.Errorf("follow = %+v, %v", f, err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %s", took)
	}
	if owed := s.owes(t); len(owed) != 2 {
		t.Errorf("owed = %v", owed)
	}
}
