package parse

// WarmReady tells whether both experimental services have a connection waiting.
func (r *Remote) WarmReady() bool { return len(r.warm.idle) > 0 && len(r.jpeg.idle) > 0 }
