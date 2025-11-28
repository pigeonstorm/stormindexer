package main

import (
	"github.com/pigeonstorm/stormindexer/cmd"
)

func main() {
	defer cmd.Cleanup()
	cmd.Execute()
}

