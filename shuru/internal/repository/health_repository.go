// Package repository holds the persistence ports (interfaces only) consumed
// by the application layer. Implementations live in internal/infrastructure.
package repository

import "context"

// HealthRepository checks the availability of the data store.
type HealthRepository interface {
	Ping(ctx context.Context) error
}
