package store

import (
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Scope is what a caller may see. It becomes a condition in the WHERE clause
// of every read, so a row the caller may not see is never fetched, and it is
// the only thing a store query knows about permissions: which rules a caller
// holds is resolved before the query.
//
// All and Patterns are milestone 1's form, an identity's allow patterns
// matched against the whole address.
type Scope struct {
	All      bool
	Patterns model.AllowPatterns
}

// UserScope reads every secret.
var UserScope = Scope{All: true}

// IdentityScope reads the secrets whose address matches patterns.
func IdentityScope(patterns model.AllowPatterns) Scope { return Scope{Patterns: patterns} }

// predicate is the scope as a condition on the joined secret and folder. A
// pattern is matched against the whole address, folder path included, which
// is how it was written when a key carried its path.
func (sc Scope) predicate(args *[]any) string {
	if sc.All {
		return "TRUE"
	}
	return keyMatchesAny(addressExpr("f.path", "s.key"), sc.Patterns, args)
}
