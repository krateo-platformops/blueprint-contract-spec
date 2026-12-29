// Package schemas embeds the published contract schema versions so the
// validator binary is self-contained. The files under this directory are the
// single source of truth for the contract.
package schemas

import "embed"

//go:embed v1/values.schema.json v1alpha1/values.schema.json v2/values.schema.json
var FS embed.FS

const (
	// Current is the contract version new charts must target.
	Current = "v2"

	// Key is the top-level values key that carries the current (v2) contract.
	Key = "blueprintContract"
	// LegacyKey is the top-level values key that carries the legacy (v1,
	// v1alpha1) contract. Legacy versions are accepted read-only and
	// deprecated; the validator never changes their behaviour.
	LegacyKey = "serviceContract"
)

// Version describes one accepted contract version.
type Version struct {
	// Key is the top-level values key a chart declares this version under.
	Key string
	// Deprecated marks a version that still validates but must be migrated.
	Deprecated bool
}

// Supported maps each accepted contract version to its values key and
// deprecation status. The version -> key binding is what makes version
// selection explicit: a version is only valid under its own key.
var Supported = map[string]Version{
	"v2":       {Key: Key, Deprecated: false},
	"v1":       {Key: LegacyKey, Deprecated: true},
	"v1alpha1": {Key: LegacyKey, Deprecated: true},
}
