//go:build !linux

package parse

import (
	"errors"
	"os"
)

func hide() error { return errors.New("the media service runs on Linux") }

func handOn(*os.File, int) error { return errors.New("the media service runs on Linux") }

func processLimits(int) string { return "" }
