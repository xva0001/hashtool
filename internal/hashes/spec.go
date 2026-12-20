package hashes

import (
	"fmt"
	"io"
	"strings"
)

// Category groups hash algorithms for presentation.
type Category string

const (
	CategorySHA2     Category = "sha2"
	CategorySHA3     Category = "sha3"
	CategorySHAKE    Category = "shake"
	CategoryBLAKE2   Category = "blake2"
	CategoryBLAKE3   Category = "blake3"
	CategoryLegacy   Category = "legacy"
	CategoryChecksum Category = "checksum"
)

// Security describes the intended use of an algorithm.
type Security string

const (
	SecuritySecure   Security = "secure"
	SecurityLegacy   Security = "legacy"
	SecurityChecksum Security = "checksum"
)

// Hasher is the streaming interface used by every algorithm in this package.
// Sum must not mutate the hasher state, so it can be called safely.
type Hasher interface {
	io.Writer
	Sum() []byte
	Size() int
}

// hashAdapter adapts a standard library hash.Hash to Hasher.
type hashAdapter struct {
	h interface {
		io.Writer
		Sum([]byte) []byte
		Size() int
	}
}

func (a *hashAdapter) Write(p []byte) (int, error) { return a.h.Write(p) }
func (a *hashAdapter) Sum() []byte                 { return a.h.Sum(nil) }
func (a *hashAdapter) Size() int                   { return a.h.Size() }

// Spec describes one supported hash algorithm.
type Spec struct {
	ID          string
	DisplayName string
	Category    Category
	Security    Security
	Size        int
	Aliases     []string

	new func() (Hasher, error)
}

// All returns every supported algorithm in presentation order.
func All() []Spec {
	out := make([]Spec, len(specs))
	copy(out, specs)
	return out
}

// Lookup returns the spec for a case-insensitive hash name.
func Lookup(name string) (Spec, bool) {
	spec, ok := byName[normalizeName(name)]
	return spec, ok
}

// Select resolves a user-provided list of hash names. An empty list selects
// every supported hash. The special name "all" also selects every hash.
// Duplicate algorithms are removed while preserving first-seen order.
func Select(names []string) ([]Spec, error) {
	if len(names) == 0 {
		return All(), nil
	}

	out := make([]Spec, 0, len(specs))
	seen := make(map[string]bool, len(specs))
	unknown := make([]string, 0)

	add := func(spec Spec) {
		if seen[spec.ID] {
			return
		}
		seen[spec.ID] = true
		out = append(out, spec)
	}

	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			unknown = append(unknown, raw)
			continue
		}
		if strings.EqualFold(name, "all") {
			for _, spec := range specs {
				add(spec)
			}
			continue
		}
		spec, ok := Lookup(name)
		if !ok {
			unknown = append(unknown, name)
			continue
		}
		add(spec)
	}

	if len(unknown) > 0 {
		return nil, &UnknownHashError{Names: unknown}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no hash selected")
	}
	return out, nil
}

// UnknownHashError reports one or more unrecognised hash names.
type UnknownHashError struct {
	Names []string
}

func (e *UnknownHashError) Error() string {
	return fmt.Sprintf("unknown hash name(s): %s", strings.Join(e.Names, ", "))
}

// normalizeName makes hash names case-insensitive and tolerant of common
// separator styles such as SHA-256, SHA_256 and SHA 256.
func normalizeName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch r {
		case '-', '_', ' ', '/':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Title returns the English category label used by the GUI.
func (c Category) Title() string {
	switch c {
	case CategorySHA2:
		return "SHA-2"
	case CategorySHA3:
		return "SHA-3"
	case CategorySHAKE:
		return "SHAKE"
	case CategoryBLAKE2:
		return "BLAKE2"
	case CategoryBLAKE3:
		return "BLAKE3"
	case CategoryLegacy:
		return "Legacy"
	case CategoryChecksum:
		return "Non-cryptographic"
	default:
		return string(c)
	}
}

// Title returns the English security label used by the GUI.
func (s Security) Title() string {
	switch s {
	case SecuritySecure:
		return "Cryptographic"
	case SecurityLegacy:
		return "Legacy"
	case SecurityChecksum:
		return "Checksum"
	default:
		return string(s)
	}
}
