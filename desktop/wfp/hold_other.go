//go:build !windows

package wfp

import (
	"errors"
	"net/netip"
)

// Hold — только для Windows.
type Hold struct{}

var errWindows = errors.New("Windows only")

func Open([]string, []netip.Prefix) (*Hold, error) { return nil, errWindows }

func Seal([]string, []netip.Prefix, []netip.Prefix, []uint64) (*Hold, error) { return nil, errWindows }

func Cards() ([]uint64, []netip.Prefix, error) { return nil, nil, errWindows }

func (*Hold) Close() {}
