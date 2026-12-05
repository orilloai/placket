// Package other is a fixture of tests/test_mutants.sh: a package outside the gated ones, whose one
// mutant no test reaches.
package other

// Half is x over two.
func Half(x int) int { return x / 2 }
