package main

import (
	"fmt"
	"os"
)

// TODO(M1): implement AST based SELECT */UPDATE-without-WHERE checks using
// wasilibs/go-pgquery and the recursive EXPLAIN walker.
func main() {
	fmt.Fprintln(os.Stderr, "sqllint: scaffold only; AST checks are not implemented yet")
	os.Exit(0)
}
