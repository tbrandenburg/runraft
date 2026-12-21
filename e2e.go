//go:build e2e

package main

// Shell tests have no real Iroh transport; they build with -tags e2e.
func init() { skipTransportCheck = true }
