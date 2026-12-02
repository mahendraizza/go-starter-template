package main

import (
	"fmt"
	"os"
)

// TODO(M1): implement the allocs/op and B/op regression gate with
// golang.org/x/perf and waiver expiry.
func main() {
	fmt.Fprintln(os.Stderr, "benchgate: scaffold only; allocation gate is not implemented yet")
	os.Exit(0)
}
