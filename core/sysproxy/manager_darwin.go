package sysproxy

func newPlatform(run execFunc) (Manager, error) { return macManager{run: run}, nil }
