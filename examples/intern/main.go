package main

import (
	"bufio"
	"context"
	"fmt"
	"os"

	"github.com/h0rv/agonts"

	"github.com/h0rv/agonts/examples/intern/tools"
)

type Deps struct{}

func main() {

	agent := agonts.New(
		"anthropic:claude-sonnet-4-5",
		agonts.WithTools[Deps, string](
			&tools.GrepFileTool[Deps]{},
			&tools.PatchFileTool[Deps]{},
			&tools.ListDirectoryTool[Deps]{},
		),
		agonts.WithoutMaxIterations[Deps, string](),
	)

	deps := Deps{}

	for {

		fmt.Print(" > ")
		prompt, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			panic(err)
		}
		fmt.Println()

		res, err := agent.Run(context.Background(), agonts.RunRequest[Deps]{
			Prompt: prompt,
			Deps:   deps,
		})
		if err != nil {
			panic(err)
		}

		fmt.Println(*res)
	}
}
