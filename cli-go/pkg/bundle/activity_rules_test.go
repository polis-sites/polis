// SPDX-License-Identifier: AGPL-3.0-only

package bundle

import "testing"

// A registry that has never had the notifications field records with the
// shipped rules; one that has them records with its own.
func TestActivityRulesComeFromTheRegistryOrTheShippedSet(t *testing.T) {
	never := &BundleRegistry{}
	if got := len(never.ActivityRules()); got != len(defaultNotificationRules()) {
		t.Errorf("a registry without the field gave %d rules, want the shipped %d", got, len(defaultNotificationRules()))
	}
	own := &BundleRegistry{Notifications: []NotificationRule{{ID: "new-comment", On: "pub.polis.comment.published", Relevance: "target_domain", Icon: "comment"}}}
	rules := own.ActivityRules()
	if len(rules) != 1 || rules[0].ID != "new-comment" || !rules[0].Enabled || rules[0].Template.Icon != iconLookup["comment"] {
		t.Errorf("rules = %+v", rules)
	}
}
