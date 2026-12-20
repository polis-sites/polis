// SPDX-License-Identifier: AGPL-3.0-only

package hooks

import "github.com/polis-sites/polis/cli-go/pkg/jsonextra"

type hookConfigFields HookConfig

// UnmarshalJSON decodes the modelled fields and keeps the rest in Extra.
func (h *HookConfig) UnmarshalJSON(data []byte) error {
	f := hookConfigFields(*h)
	extra, err := jsonextra.Unmarshal(data, &f)
	if err != nil {
		return err
	}
	f.Extra = extra
	*h = HookConfig(f)
	return nil
}

// MarshalJSON writes the modelled fields, then every Extra member.
func (h HookConfig) MarshalJSON() ([]byte, error) {
	return jsonextra.Marshal(hookConfigFields(h), h.Extra)
}
