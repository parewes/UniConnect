//go:build !windows

package wfp

import "errors"

// Hold — только для Windows.
type Hold struct{}

func Open([]string) (*Hold, error) { return nil, errors.New("Windows only") }

func (*Hold) Close() {}
