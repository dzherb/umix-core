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

	// For now accepting only one config file is enough
	err := app.Run([]string{cfgFilePath})
	if err != nil {
		log.Fatal(err)
	}
}
