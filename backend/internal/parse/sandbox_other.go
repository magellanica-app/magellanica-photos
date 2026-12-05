//go:build !linux

package parse

import "errors"

func checkReadOnly(string) error { return errors.New("the media service runs on Linux") }

// Sandbox prepares a replica of the media service, which only Linux can hold.
func Sandbox(string) (clean func(Kept), err error) {
	return nil, errors.New("the media service runs on Linux")
}
