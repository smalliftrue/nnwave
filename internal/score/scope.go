package score

import "strings"

// PartScope selects which parts modification commands touch.
type PartScope int

const (
	ScopeAll PartScope = iota
	ScopePercOnly
	ScopeNonPercOnly
)

// ParsePartScopeFlag recognizes -p / -np.
func ParsePartScopeFlag(flag string) (PartScope, bool) {
	switch strings.TrimPrefix(strings.TrimSpace(flag), "-") {
	case "p":
		return ScopePercOnly, true
	case "np":
		return ScopeNonPercOnly, true
	default:
		return ScopeAll, false
	}
}

// InScope reports whether this part should be modified under scope.
// Glockenspiel is non-percussion.
func (p Part) InScope(scope PartScope) bool {
	switch scope {
	case ScopePercOnly:
		return p.IsPercussion
	case ScopeNonPercOnly:
		return !p.IsPercussion
	default:
		return true
	}
}

func (s PartScope) String() string {
	switch s {
	case ScopePercOnly:
		return "percussion-only"
	case ScopeNonPercOnly:
		return "non-percussion-only"
	default:
		return "all"
	}
}
