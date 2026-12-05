package parse

// NativeJPEGs tells how many JPEG files got their previews from a warm renderer.
func (r *Remote) NativeJPEGs() int64 { return r.native.Load() }
