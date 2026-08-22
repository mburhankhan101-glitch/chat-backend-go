package auth

// Adds ListUsersExcluding to the *Repository defined in repository.go (same
// package, same struct — extending it here as a separate file so this diff
// is easy to review/merge). Uses the existing `db *pgxpool.Pool` field.

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type PublicUser struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName *string   `json:"displayName"`
}

// ListUsersExcluding returns every user except selfID, for the "start new
// chat" contact list. No pagination yet — fine for a portfolio-scale user
// table; add LIMIT/OFFSET or keyset pagination before this sees real traffic.
func (r *Repository) ListUsersExcluding(ctx context.Context, selfID uuid.UUID) ([]PublicUser, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, email, display_name
		FROM users
		WHERE id <> $1
		ORDER BY display_name NULLS LAST, email
	`, selfID)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	var out []PublicUser
	for rows.Next() {
		var u PublicUser
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
