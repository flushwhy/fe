package cmd

import "testing"

func TestKnownToolVersionRejectsUnlistedExecutable(t *testing.T) {
	if _, err := knownToolVersion("sh -c 'touch /tmp/pwned'"); err == nil {
		t.Fatal("expected unlisted executable to be rejected")
	}
}
