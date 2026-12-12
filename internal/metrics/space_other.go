//go:build !linux

package metrics

import "errors"

func diskSpace(string) (used, total uint64, err error) {
	return 0, 0, errors.New("disk space is read on Linux only")
}
