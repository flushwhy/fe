package config

import "testing"

func TestModularValidation(t *testing.T) {
	c := Config{Pack: PackConfig{Input: "input"}, Build: BuildConfig{Targets: []BuildTarget{{Platform: "linux"}}}}
	if errs := c.Validate("pack"); len(errs) != 0 {
		t.Fatalf("unrelated build settings blocked pack: %v", errs)
	}
	if errs := c.Validate("build"); len(errs) == 0 {
		t.Fatal("build must validate its own targets")
	}
}
