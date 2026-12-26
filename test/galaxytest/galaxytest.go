// Package galaxytest helps the tests that download from Ansible Galaxy.
package galaxytest

import (
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

const api = "https://galaxy.ansible.com/api/"

// SkipIfDown skips the test, with a warning on GitHub's run page, when
// Galaxy itself answers with a server error. Any other failure to reach it
// is left for the test to report: the fault may be on this side.
func SkipIfDown(t testing.TB) {
	t.Helper()
	status := serverError(api)
	if status == "" {
		return
	}
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		fmt.Printf("\n::warning title=Ansible Galaxy is down::%s was skipped: %s answered %s\n", t.Name(), api, status)
	}
	t.Skipf("Ansible Galaxy is down: %s answered %s", api, status)
}

// serverError returns the status of a URL that answers 5xx three times in a
// row, else "".
func serverError(url string) string {
	client := &http.Client{Timeout: 20 * time.Second}
	status := ""
	for i := range 3 {
		if i > 0 {
			time.Sleep(pause)
		}
		resp, err := client.Get(url)
		if err != nil {
			return ""
		}
		resp.Body.Close()
		if resp.StatusCode < 500 {
			return ""
		}
		status = resp.Status
	}
	return status
}

var pause = 2 * time.Second
