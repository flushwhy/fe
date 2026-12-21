package config

// HookGroup preserves the documented lifecycle execution order.
type HookGroup struct {
	Name     string
	Commands []string
}

func HookGroups(cfg *Config) []HookGroup {
	if cfg == nil {
		return nil
	}
	return []HookGroup{
		{Name: "hooks.pre_build", Commands: cfg.Hooks.PreBuild},
		{Name: "hooks.post_build", Commands: cfg.Hooks.PostBuild},
		{Name: "hooks.pre_release", Commands: cfg.Hooks.PreRelease},
		{Name: "hooks.post_release", Commands: cfg.Hooks.PostRelease},
	}
}
