//go:build !windows

package main

// Non-Windows fallback: console batch mode.
func runUI(args []string) int { return run(args) }
