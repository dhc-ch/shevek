package test

import (
	"testing"
	"time"
)

func TestUnknownUserIsAsSlowAsAWrongPassword(t *testing.T) {
	adminClient(t)
	fastest := func(user string) time.Duration {
		best := time.Hour
		for range 5 {
			start := time.Now()
			must(t, (&client{t: t, user: user, pass: "wrong"}).get("me/"), 401)
			best = min(best, time.Since(start))
		}
		return best
	}
	known, unknown := fastest("admin"), fastest("no-such-user")
	if unknown < known/3 {
		t.Errorf("an unknown user is refused in %v, a wrong password in %v", unknown, known)
	}
}
