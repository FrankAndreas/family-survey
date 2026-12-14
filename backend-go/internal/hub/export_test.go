package hub

// Key is the cache key of a login, for the tests.
func Key(login Login) string { return key(login) }

// Kept is how many session answers and grace entries the client holds, for the tests.
func (c *Client) Kept() (cached, granted int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.cache), len(c.granted)
}
