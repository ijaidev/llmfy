package main

import (
	"context"
	"os"

	"llmfy/cmd/llmfy/root"
)

func main() {
	ctx := context.Background()
	if err := root.Execute(ctx); err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}
