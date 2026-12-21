package service

// handBackOwnership is not needed on Windows: an elevated process keeps
// the same user profile.
func (s *Service) handBackOwnership() {}
