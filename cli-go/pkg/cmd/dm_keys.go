// SPDX-License-Identifier: AGPL-3.0-only

package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/polis-sites/polis/cli-go/pkg/dm"
	"github.com/polis-sites/polis/cli-go/pkg/ops"
	"github.com/polis-sites/polis/cli-go/pkg/storage"
)

// dmSite is this site as the sender of a message (the owner's own machine,
// so a recipient on it is allowed, as for polis dm send).
func dmSite() ops.DMSender {
	dataDir := getDataDir()
	store := storage.NewSite(dataDir)
	priv, err := store.Get(context.Background(), ".polis/keys/id_ed25519")
	if err != nil {
		exitErrorCode(codeNotReady, "Cannot read private key: %v", err)
	}
	pub, err := store.Get(context.Background(), ".polis/keys/id_ed25519.pub")
	if err != nil {
		exitErrorCode(codeNotReady, "Cannot read public key: %v", err)
	}
	if baseURL == "" {
		exitErrorCode(codeNotReady, "POLIS_BASE_URL must be set to compare messages keys")
	}
	return ops.DMSender{Site: storage.At(dataDir), PrivateKey: priv, PublicKey: pub, BaseURL: baseURL, AllowPrivateRecipients: true}
}

// handleDMKey shows a recipient's messages-key fingerprint beside the owner's
// own, and whether it is the key this site pinned for them.
func handleDMKey(recipientURL string) {
	keys, err := ops.DMKeyStatus(dmSite(), recipientURL)
	if err != nil {
		exitError("%v", err)
	}
	rk := keys.Recipient
	if jsonOutput {
		d := map[string]interface{}{
			"recipient": rk.Domain, "fingerprint": rk.Fingerprint, "recipient_epoch": rk.Epoch,
			"pin": string(rk.Pin), "own_fingerprint": keys.OwnFingerprint,
		}
		if rk.PinnedFingerprint != "" {
			d["pinned_fingerprint"] = rk.PinnedFingerprint
		}
		outputJSON(map[string]interface{}{"status": "success", "command": "dm key", "data": d})
		return
	}
	fmt.Printf("%s's messages key:  %s\n", rk.Domain, rk.Fingerprint)
	if keys.OwnFingerprint != "" {
		fmt.Printf("Your messages key:  %s\n", keys.OwnFingerprint)
	}
	switch rk.Pin {
	case dm.PinNew:
		fmt.Println("[i] You have not written to this key yet; it is stored when you first send.")
	case dm.PinSame:
		fmt.Println("[✓] This is the key you have been writing to.")
	case dm.PinChanged:
		fmt.Printf("[!] This is not the key you wrote to before (%s).\n", rk.PinnedFingerprint)
		fmt.Println("    Usually they set a messages password or started again with a new one; it could also")
		fmt.Println("    be a key someone else put in. If they read you the same digits, accept it:")
		fmt.Printf("    polis dm accept-key %s %q\n", recipientURL, rk.Fingerprint)
	}
	fmt.Println()
	fmt.Println("To compare: ask them, by phone, in person or an app you trust, to read the digits their")
	fmt.Println("site shows as their own key, and read them yours. Every digit should match.")
}

// handleDMAcceptKey accepts a recipient's new messages key by its fingerprint.
func handleDMAcceptKey(recipientURL, fingerprint string) {
	p, err := ops.AcceptDMKey(dmSite(), recipientURL, fingerprint)
	if errors.Is(err, dm.ErrFingerprintMismatch) {
		exitError("That is not the fingerprint of the key %s publishes now; run 'polis dm key %s' again", dm.ExtractDomainFromURL(recipientURL), recipientURL)
	}
	if err != nil {
		exitError("%v", err)
	}
	if jsonOutput {
		outputJSON(map[string]interface{}{"status": "success", "command": "dm accept-key", "data": map[string]interface{}{
			"fingerprint": p.Fingerprint, "recipient_epoch": p.Epoch, "pinned_at": p.PinnedAt,
		}})
		return
	}
	fmt.Printf("[✓] Messages to %s now go to the key %s\n", dm.ExtractDomainFromURL(recipientURL), p.Fingerprint)
}
