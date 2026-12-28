// rulecheck: gerbang rilis aturan fakultas. Exit 1 jika ada kasus gagal.
package main

import (
	"fmt"
	"os"

	"krs/internal/rules"
)

func main() {
	c, err := rules.Load("config/rules")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	total, gagal := rules.Verify(c, "config/cases")
	for _, g := range gagal {
		fmt.Println("GAGAL", g)
	}
	fmt.Printf("%d fakultas, %d kasus, %d gagal\n", len(c), total, len(gagal))
	if len(gagal) > 0 {
		os.Exit(1)
	}
}
