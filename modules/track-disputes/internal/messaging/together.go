package messaging

import "context"

// Together makes one handler out of routes, for messages that no carrier brings, such as
// those from an archive. A message that none of the routes is for is fine, and dropped.
func Together(routes ...Route) Handler {
	return func(ctx context.Context, m Message) error {
		for _, r := range routes {
			if r.subject == m.Subject {
				return r.handle(ctx, m)
			}
		}
		return nil
	}
}
