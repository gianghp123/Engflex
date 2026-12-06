package services

import "context"

// Preflight runs the advisory paid-action gate without reserving: resolve the
// caller, evaluate the action, and return the same AppError the Reserve path
// would return. It exists so a paid action's entry point can reject before
// doing side-effect work (creating a conversation, calling an LLM). It is a
// UX preflight, never the authority: the consuming mutation must still
// Reserve/Commit. Admin bypasses denials; a nil policy skips the check (the
// mutation still fails closed at Reserve).
func Preflight(ctx context.Context, policy PolicyDecider, userID string, isAdmin bool, action Action) error {
	if policy == nil {
		return nil
	}
	p, err := policy.Principal(ctx, userID, isAdmin)
	if err != nil {
		return err
	}
	d, err := policy.Decide(ctx, userID, isAdmin, action)
	if err != nil {
		return err
	}
	if p.IsAdmin {
		return nil
	}
	if !d.Allow {
		return AppError(d)
	}
	return nil
}
