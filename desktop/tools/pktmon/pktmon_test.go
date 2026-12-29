package pktmon

import "testing"

func TestIsPacket(t *testing.T) {
	for l, want := range map[string]bool{
		"length 66: 10.1.0.119.51164 > 1.0.0.1.80: Flags [S]":        true,
		"length 54: 1.0.0.1.80 > 10.1.0.119.51164: Flags [R]":        true,
		"length 74: 10.1.0.119 > 1.0.0.1: ICMP echo request, id 1":   true,
		"length 66: 10.1.0.119.51164 > 11.0.0.1.80: Flags [S]":       false,
		"length 66: 10.1.0.0.1 > 21.0.0.1.80: Flags [S]":             false,
		"length 66: 10.1.0.119.51164 > 1.0.0.15.80: Flags [S]":       false,
		"Filter 1, Name address0, IP Address 1.0.0.1, Ports 0":       false,
		"length 66: 10.1.0.0.1024 > 8.8.8.8.53: 1.0.0.10 1.0.0.1000": false,
	} {
		if got := isPacket(l, "1.0.0.1"); got != want {
			t.Errorf("%s: %v", l, got)
		}
	}
}
