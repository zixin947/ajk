package main

import (
	"os"

	"github.com/zixin947/ajk/internal/cli"
	_ "github.com/zixin947/ajk/plugins/all"
)

var version = "dev"

func main() { os.Exit(cli.Main(version)) }
