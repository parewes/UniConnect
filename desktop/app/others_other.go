//go:build !windows

package app

func otherZapret(string) []string  { return nil }
func stopOtherZapret(string) error { return nil }
