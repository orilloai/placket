// Package receipts is a fixture of tests/test_mutants.sh: four mutants, three of them in this file,
// which its tests kill, and one in q.go, which no test reaches. It scores 75.00%.
package receipts

// Inc is x plus one.
func Inc(x int) int { return x + 1 }

// Pos says whether x is above zero.
func Pos(x int) bool { return x > 0 }
