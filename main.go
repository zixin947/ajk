package main

import (
	"github.com/zixin947/ajk/internal/cli"
	"os"
)

var version = "dev"

func main() { os.Exit(cli.Main(version)) }
