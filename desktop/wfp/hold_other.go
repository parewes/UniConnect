//go:build !windows

package wfp

import (
	"errors"
	"net/netip"
)

// Hold — только для Windows.
type Hold struct{}

func Open([]string, []netip.Prefix) (*Hold, error) { return nil, errors.New("Windows only") }

func (*Hold) Close() {}
