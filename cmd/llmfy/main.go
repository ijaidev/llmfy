package main

import (
	"context"
	"fmt"
	"os"

	"llmfy/cmd/llmfy/root"
)

func main() {
	ctx := context.Background()
	if err := root.Execute(ctx); err != nil {
		if _, werr := fmt.Fprintln(os.Stderr, err.Error()); werr != nil {
			os.Exit(1)
		}
		os.Exit(1)
	}
}
