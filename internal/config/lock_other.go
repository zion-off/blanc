//go:build !unix

package config

func lockDirectory(string) (func(), error) { return func() {}, nil }
