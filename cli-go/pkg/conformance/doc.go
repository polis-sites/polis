// SPDX-License-Identifier: AGPL-3.0-only

// Package conformance holds the published test vectors for polis's signed
// artifacts: docs/signet/spec/test-vectors.json.
//
// The vectors are for a second, independent implementation of polis. For every
// signed type they give the input, the exact signing-base bytes, a public key
// and a signature that verifies, plus a key handover and the artifacts a
// verifier must resolve through it.
//
// ⭐ THE FILE IS GENERATED, NEVER WRITTEN BY HAND. vectors_test.go builds every
// vector by calling the same functions the CLI signs and verifies with, checks
// each one verifies through the real verifier, and fails when the published
// file differs from what it built. Regenerate with
//
//	POLIS_UPDATE_TEST_VECTORS=1 go test ./pkg/conformance/
//
// ⛔ A DIFF IN AN EXISTING VECTOR'S signing_base OR signature IS A BROKEN
// FORMAT, NOT A STALE FILE. Every key is derived from a fixed label and Ed25519
// signatures are deterministic, so the same code always produces the same
// bytes. If an existing vector moved, the signed bytes of that type changed and
// every published artifact of it stopped verifying: put the code back rather
// than regenerating.
//
// ⛔ Every key here is a throwaway derived from a public label, so anyone can
// rebuild its private half. It belongs to no site and must never be trusted.
//
// The package has no non-test code beyond this comment.
package conformance
