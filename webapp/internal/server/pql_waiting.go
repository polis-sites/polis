// SPDX-License-Identifier: AGPL-3.0-only

package server

import (
	"net/http"
	"net/url"

	"github.com/polis-sites/polis/cli-go/pkg/blessing"
	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/metadata"
	"github.com/polis-sites/polis/cli-go/pkg/postpath"
	polisurl "github.com/polis-sites/polis/cli-go/pkg/url"
)

// ⛔ ONE POST HAS SEVERAL ADDRESSES, AND THEY ARE NEVER COMPARED AS TEXT. The
// site lists a post by its page (/posts/<date>/<slug>.html, or the address its
// author gave it); a comment names it by its signed source
// (/content/pub.polis.core/post/….md), and comments made before that was the
// rule by /posts/<date>/<slug>.md. ownPostKey is what two addresses of one
// post have in common; postAddresses is every form a comment may carry.

// ownPostKey is the source file one of this site's posts has now, from any
// address of it, an address it moved away from included. "" for an address
// that names no post (a comment, another page).
func (s *Server) ownPostKey(addr string) string {
	key, ok := postpath.SourceKeyOf(addr)
	if !ok {
		return ""
	}
	return metadata.CurrentPathFor(s.Site(), key)
}

// postAddresses is every full address the discovery service may hold a post's
// comments under, the one used today first. It matches addresses exactly, so
// a thread is asked for under each. An address that names no post is returned
// alone, as it came.
func postAddresses(addr string) []string {
	given := polisurl.NormalizeToMD(addr)
	u, err := url.Parse(given)
	key, ok := postpath.SourceKeyOf(given)
	if err != nil || u.Host == "" || !ok {
		return []string{given}
	}
	origin := u.Scheme + "://" + u.Host
	out := []string{origin + "/" + key}
	if _, own := postpath.FromSource(key); !own {
		out = append(out, polisurl.NormalizeToMD(origin+postpath.PageAddress(key)))
	}
	for _, a := range out {
		if a == given {
			return out
		}
	}
	return append(out, given)
}

// requestAddress is the post address a comment's blessing request was made
// with. The discovery service finds the request by its exact addresses, so a
// decision must repeat them, whatever form the caller has. When the request
// can't be read, it is the form requests are made with today.
func (s *Server) requestAddress(client *discovery.Client, commentURL, post string) string {
	if post == "" {
		return ""
	}
	forms := postAddresses(post)
	res, err := client.QueryRelationships("pub.polis.comment.blessing", map[string]string{
		"source_url": polisurl.NormalizeToMD(commentURL),
	})
	if err != nil {
		s.LogWarn("blessing request lookup failed, using the post's source address: %v", err)
		return forms[0]
	}
	want := s.ownPostKey(post)
	for _, rec := range res.Records {
		if rec.TargetURL == forms[0] {
			return rec.TargetURL
		}
	}
	for _, rec := range res.Records {
		if !s.isOwnPost(rec.TargetURL) {
			continue
		}
		root, _ := rec.Metadata["root_post"].(string)
		if want != "" && s.requestPostKey(rec.TargetURL, root) == want {
			return rec.TargetURL
		}
	}
	return forms[0]
}

// requestPostKey is the post of this site a request belongs under: the one it
// names or, for a reply to a comment, the post its thread is on. "" when
// neither is a post here.
func (s *Server) requestPostKey(inReplyTo, rootPost string) string {
	if key := s.ownPostKey(inReplyTo); key != "" {
		return key
	}
	if rootPost != "" && s.isOwnPost(rootPost) {
		return s.ownPostKey(rootPost)
	}
	return ""
}

// waitingByPost is the post author's own pending list, grouped by the post
// each request is on (ownPostKey): the comments waiting for this site's owner
// to bless or turn away.
//
// ⭐ ONE SOURCE FOR THE WAITING VIEW AND THE WAITING COUNT. "all comments on
// <post> to bless" and the waiting count on "all posts from me" both read
// this, so the number on a post's card and the list it opens cannot
// disagree.
//
// ⛔ Only the owner has waiting comments to see on their own site: asked by
// anyone else, the answer is empty (nil, nil), as "to bless" is in the
// stream. The discovery service answers the same question in full.
func (s *Server) waitingByPost(r *http.Request) (map[string][]blessing.IncomingRequest, error) {
	if s.DiscoveryURL == "" || !s.isOwnerReading(r) {
		return nil, nil
	}
	myDomain := extractDomainFromURL(s.GetBaseURL())
	if myDomain == "" {
		return nil, nil
	}
	pending, err := blessing.FetchPendingRequests(s.NewReadDSClient(r), myDomain)
	if err != nil {
		return nil, err
	}
	by := map[string][]blessing.IncomingRequest{}
	for _, p := range pending {
		if key := s.requestPostKey(p.InReplyTo, p.RootPost); key != "" {
			by[key] = append(by[key], p)
		}
	}
	return by, nil
}

// stampWaiting sets each of the owner's own posts' waiting count, for the
// owner only. ⚠️ A failed pending read leaves every count out rather than
// stamping zeros, which would say nothing waits.
func (s *Server) stampWaiting(r *http.Request, items []streamItemResponse) {
	waiting, err := s.waitingByPost(r)
	if err != nil {
		s.LogWarn("stream items: pending read for waiting counts failed: %v", err)
		return
	}
	if len(waiting) == 0 {
		return
	}
	for i := range items {
		if items[i].Type != "post" {
			continue
		}
		if key, ok := postpath.SourceKeyOf(items[i].URL); ok {
			items[i].Waiting = len(waiting[key])
		}
	}
}
