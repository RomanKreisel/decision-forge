//go:build ignore

package main

import (
	"io"
	"os"
)

func main() {
	src, err := os.Open("../../docs/adr/templates/adr-template.md")
	if err != nil {
		panic(err)
	}
	defer src.Close()

	out, err := os.Create("adr-template.md")
	if err != nil {
		panic(err)
	}
	defer out.Close()

	if _, err := io.Copy(out, src); err != nil {
		panic(err)
	}
}
