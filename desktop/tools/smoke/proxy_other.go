//go:build !windows

package main

import "errors"

func checkProxy(string) error {
	return errors.New("прокси в параметрах проверяется только в Windows")
}
