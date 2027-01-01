package node

import "time"

// SetNow lässt Tests Zeit vergehen.
func (s *Service) SetNow(now func() time.Time) { s.now = now }
