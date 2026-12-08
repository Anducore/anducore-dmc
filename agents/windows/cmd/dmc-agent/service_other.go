//go:build !windows

package main

func runMaybeWindowsService() (bool, int) {
	return false, 0
}
