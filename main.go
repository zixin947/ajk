package main

import (
	"os"

	"github.com/zixin947/ajk/internal/cli"
)

var version = "dev"

func main() { os.Exit(cli.Main(version)) }
