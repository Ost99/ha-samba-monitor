package main

import (
	"flag"
	"fmt"
	"os"
)

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print agent version")
	flag.Parse()
	if flag.NArg() != 0 || !*showVersion {
		flag.Usage()
		os.Exit(2)
	}
	fmt.Println("samba-monitor", version)
}
