package sysproxy

func newPlatform(run execFunc) (Manager, error) { return gnomeManager{run: run}, nil }
