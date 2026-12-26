// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/polis-sites/polis/cli-go/pkg/apidesc"
)

// bodyMatches checks a host operation's request body against its declared
// Input before the handler reads it (apidesc.CheckInput, the one check the
// action layer's dispatch also makes), and puts the body back for the handler.
// It answers false, having written the refusal (400 invalid_request, naming
// the field), when the body does not match: the handler does not run.
//
// A read (GET) carries no body and is not checked, nor is an operation another
// polis site calls by a signed request (none is a host route today).
func (h *handlers) bodyMatches(w http.ResponseWriter, r *http.Request, op apidesc.Operation) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || op.Auth == apidesc.AuthSiteSigned {
		return true
	}
	var raw []byte
	if r.Body != nil {
		var err error
		raw, err = io.ReadAll(r.Body)
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "too_large", "The request body is too large.")
				return false
			}
			writeError(w, http.StatusBadRequest, "invalid_request", "The request body could not be read.")
			return false
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
	}
	payload := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "The request body must be JSON.")
			return false
		}
		obj, ok := v.(map[string]any)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_request", "The request body must be a JSON object.")
			return false
		}
		payload = obj
	}
	var bad *apidesc.InputError
	if err := apidesc.CheckInput(op.Input, payload); errors.As(err, &bad) {
		writeError(w, http.StatusBadRequest, "invalid_request", bad.Message())
		return false
	}
	return true
}

// hostOperation is the declaration of a host action served on a content path
// (the blessing decisions, follow and unfollow).
func hostOperation(list []apidesc.Operation, contentType, action string) (apidesc.Operation, bool) {
	for _, op := range list {
		if (op.Type == contentType || op.Type == "pub.polis."+contentType) && op.Action == action {
			return op, true
		}
	}
	return apidesc.Operation{}, false
}
