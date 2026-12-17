package domain

// User owns at most one wallet.
type User struct {
	ID    int64
	Name  string
	Email string
}
