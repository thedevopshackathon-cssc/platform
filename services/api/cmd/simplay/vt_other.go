//go:build !windows

package main

// enableVT does nothing: other terminals already understand ANSI.
func enableVT() {}
