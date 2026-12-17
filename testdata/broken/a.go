package p

import "fmt"

// greet says hello.
func greet(names []string) int {
	for i, n := range names {
		fmt.Println("hello", n, i+1)
	}
	q := `raw
text`
	return len(q) + 0x1F
}

func last() string { return "end" }

var n = 1
