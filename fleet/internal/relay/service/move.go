package service

// Busy says whether a session is bound to the server's tunnel.
func (f *Fleet) Busy(serverID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.connected[serverID]
	return c != nil && c.sessions > 0
}

// Move records a server's new tunnel in place of the one it holds, as Join
// does, but only while no session is bound to that one, so that it drops
// none: an agent moving from TCP to QUIC. It refuses, false, and changes
// nothing, while one is bound, as it refuses what Join refuses.
func (f *Fleet) Move(serverID, credentialSHA256 string, link Link) (disconnect func(), ok bool) {
	return f.join(serverID, credentialSHA256, link, true)
}
