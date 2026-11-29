// Package id generates resource identifiers.
package id

import "github.com/google/uuid"

// New returns a UUIDv7: random but ordered by creation time, which keeps
// keyset pagination by id equal to creation order.
func New() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
