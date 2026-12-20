// SPDX-License-Identifier: AGPL-3.0-only

package stream

import (
	"fmt"
	"path"
	"strings"

	"github.com/polis-sites/polis/cli-go/pkg/discovery"
	"github.com/polis-sites/polis/cli-go/pkg/notification"
)

// The site's record of activity about its owner: comments on their posts,
// blessing requests and decisions, new and lost followers. The sync writes it
// from the events it already fetches (every event involving the site comes
// back in the one unified query), so recording costs no discovery-service
// call, and reading it ("all activity about me") reads a local file.
//
// ⭐ ONLY WHAT IS ABOUT THE OWNER. A rule is recorded when its relevance is
// the owner's domain as an event's target (target_domain) or source
// (source_domain). A followed author's new post (followed_author) is not
// recorded: it is in the network feed already, and in a capped file it would
// push out what the feed does not hold.

// ActivityEventTypes are the event types the recorded rules can match.
func ActivityEventTypes(rules []notification.Rule) []string {
	seen := map[string]bool{}
	var types []string
	for _, r := range recordedRules(rules) {
		if !seen[r.EventType] {
			seen[r.EventType] = true
			types = append(types, r.EventType)
		}
	}
	return types
}

func recordedRules(rules []notification.Rule) []notification.Rule {
	var out []notification.Rule
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		switch r.Filter.Relevance {
		case "target_domain", "source_domain":
			out = append(out, r)
		}
	}
	return out
}

// ActivityAbout turns events into the entries they record for myDomain, in
// the events' order. An event the owner made themselves records nothing.
func ActivityAbout(myDomain string, rules []notification.Rule, events []discovery.StreamEvent) []notification.StateEntry {
	byType := map[string][]notification.Rule{}
	for _, r := range recordedRules(rules) {
		byType[r.EventType] = append(byType[r.EventType], r)
	}
	me := strings.ToLower(strings.TrimSpace(myDomain))
	var out []notification.StateEntry
	for _, evt := range events {
		actor := strings.ToLower(strings.TrimSpace(evt.Actor))
		if me == "" || actor == "" || actor == me {
			continue
		}
		for _, rule := range byType[evt.Type] {
			about, _ := evt.Payload[rule.Filter.Relevance].(string)
			if strings.ToLower(strings.TrimSpace(about)) != me {
				continue
			}
			id := activityID(rule.ID, actor, evt)
			if id == "" {
				continue
			}
			var eventIDs []int
			if n, err := evt.ID.Int64(); err == nil {
				eventIDs = []int{int(n)}
			}
			created := notification.PublishedRFC3339(evt.Timestamp)
			if created == "" {
				created = evt.Timestamp
			}
			out = append(out, notification.StateEntry{
				ID:        id,
				RuleID:    rule.ID,
				Actor:     actor,
				Icon:      rule.Template.Icon,
				Message:   fillTemplate(rule.Template.Message, actor, evt.Payload),
				Payload:   evt.Payload,
				EventIDs:  eventIDs,
				CreatedAt: created,
			})
		}
	}
	return out
}

// activityID is an entry's dedupe key, "<rule>:<what it is about>": the
// comment for a comment or blessing event (the owner app's links read the
// comment back from it), and the follower plus the event for a follow, whose
// repeats Append judges by the follower's previous entry instead.
func activityID(ruleID, actor string, evt discovery.StreamEvent) string {
	if strings.HasPrefix(evt.Type, "pub.polis.follow.") {
		return fmt.Sprintf("%s:%s:%s", ruleID, actor, evt.ID.String())
	}
	for _, k := range []string{"source_url", "comment_url", "url"} {
		if v, _ := evt.Payload[k].(string); strings.TrimSpace(v) != "" {
			return ruleID + ":" + strings.TrimSpace(v)
		}
	}
	if s := evt.ID.String(); s != "" {
		return ruleID + ":event:" + s
	}
	return ""
}

// fillTemplate fills a rule's message: {{actor}}, and {{post_name}}, the slug
// of the post the event is about (its root post, else what it replies to).
func fillTemplate(tmpl, actor string, payload map[string]interface{}) string {
	post := ""
	for _, k := range []string{"root_post", "target_url", "in_reply_to"} {
		if v, _ := payload[k].(string); strings.TrimSpace(v) != "" {
			post = strings.TrimSuffix(path.Base(strings.TrimSpace(v)), ".md")
			break
		}
	}
	if post == "" {
		post = "your post"
	}
	r := strings.NewReplacer("{{actor}}", actor, "{{post_name}}", post)
	return r.Replace(tmpl)
}
