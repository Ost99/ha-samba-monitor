package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
)

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print agent version")
	once := flag.Bool("once", false, "print one local Samba snapshot as JSON")
	flag.Parse()
	if flag.NArg() != 0 || *once == *showVersion {
		flag.Usage()
		os.Exit(2)
	}
	if *showVersion {
		fmt.Println("samba-monitor", version)
		return
	}
	snapshot, err := samba.Collect(context.Background(), "/usr/bin/smbstatus", 4*time.Second)
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(snapshot)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
