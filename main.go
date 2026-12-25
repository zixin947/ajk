package main

import (
	"os"

	"github.com/zixin947/ajk/internal/cli"
	"github.com/zixin947/ajk/internal/trend"
	_ "github.com/zixin947/ajk/plugins/all"
)

var version = "dev"

func main() { trend.AppVersion = version; os.Exit(cli.Main(version)) }
