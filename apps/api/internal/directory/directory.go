// Package directory resolves user ids into the name and avatar needed to
// render an author line.
//
// Clerk is the source of truth for both — nothing local stores them (see
// models.LocalUserProfile, which holds preferences only). That leaves two
// options, and this package is the second: denormalise onto every comment
// and message at write time, or resolve at read time. Writing would need
// this same cache anyway (otherwise a Clerk round trip per message sent)
// and goes stale the moment someone renames, so reading wins.
package directory

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

// Profile is the display half of a user. Never used for authorisation —
// ownership checks always compare the stored user id.
type Profile struct {
	ID        string
	Name      string
	AvatarURL string
}

// cacheTTL is short enough that a rename shows up within a session and
// long enough that a busy room is not a Clerk traffic generator.
const cacheTTL = 10 * time.Minute

// batchLimit is Clerk's page size for a user_id filter. Requests beyond it
// are split.
const batchLimit = 100

// clerkUserLister is the slice of *user.Client this package calls,
// narrowed so tests can fake it — same convention as
// modules/users/services.clerkUserClient.
type clerkUserLister interface {
	List(ctx context.Context, params *user.ListParams) (*clerk.UserList, error)
}

type entry struct {
	profile  Profile
	cachedAt time.Time
}

// Resolver batches lookups and caches them in memory.
type Resolver struct {
	client clerkUserLister

	mu    sync.RWMutex
	cache map[string]entry
}

func New() *Resolver {
	return NewWithClient(&user.Client{Backend: clerk.GetBackend()})
}

// NewWithClient is the test seam.
func NewWithClient(c clerkUserLister) *Resolver {
	return &Resolver{client: c, cache: make(map[string]entry)}
}

// Resolve returns a profile per known id. Ids it cannot resolve are simply
// absent from the map: a missing author renders as a fallback name, which
// is a much better outcome than failing the whole page because Clerk is
// slow or a user was deleted.
func (r *Resolver) Resolve(ctx context.Context, ids []string) map[string]Profile {
	out := make(map[string]Profile, len(ids))
	missing := r.fromCache(ids, out)
	if len(missing) == 0 {
		return out
	}

	now := time.Now()
	for start := 0; start < len(missing); start += batchLimit {
		end := min(start+batchLimit, len(missing))
		chunk := missing[start:end]

		limit := int64(len(chunk))
		list, err := r.client.List(ctx, &user.ListParams{
			UserIDs:    chunk,
			ListParams: clerk.ListParams{Limit: &limit},
		})
		if err != nil {
			slog.WarnContext(ctx, "author lookup failed, rendering fallback names",
				"count", len(chunk), "error", err)
			continue
		}

		r.mu.Lock()
		for _, u := range list.Users {
			if u == nil {
				continue
			}
			p := toProfile(u)
			out[u.ID] = p
			r.cache[u.ID] = entry{profile: p, cachedAt: now}
		}
		r.mu.Unlock()
	}
	return out
}

// fromCache fills out from live cache entries and returns the ids still
// needing a lookup, deduplicated.
func (r *Resolver) fromCache(ids []string, out map[string]Profile) []string {
	seen := make(map[string]struct{}, len(ids))
	missing := make([]string, 0, len(ids))
	now := time.Now()

	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if e, ok := r.cache[id]; ok && now.Sub(e.cachedAt) < cacheTTL {
			out[id] = e.profile
			continue
		}
		missing = append(missing, id)
	}
	return missing
}

func toProfile(u *clerk.User) Profile {
	parts := make([]string, 0, 2)
	if u.FirstName != nil && *u.FirstName != "" {
		parts = append(parts, *u.FirstName)
	}
	if u.LastName != nil && *u.LastName != "" {
		parts = append(parts, *u.LastName)
	}
	name := strings.Join(parts, " ")
	if name == "" && u.Username != nil {
		name = *u.Username
	}
	avatar := ""
	if u.ImageURL != nil {
		avatar = *u.ImageURL
	}
	return Profile{ID: u.ID, Name: name, AvatarURL: avatar}
}
