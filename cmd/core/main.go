package main

import (
	"flag"
	"log"

	"umix/internal/app"
)

func main() {
	var cfgFilePath string

	flag.StringVar(
		&cfgFilePath,
		"config",
		"",
		"path to .json config file",
	)

	flag.Parse()

	err := app.Run(cfgFilePath)
	if err != nil {
		log.Fatal(err)
	}
}
