package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print agent version")
	once := flag.Bool("once", false, "print one local Samba and TCP snapshot as JSON")
	flag.Parse()
	if flag.NArg() != 0 || *once == *showVersion {
		flag.Usage()
		os.Exit(2)
	}
	if *showVersion {
		fmt.Println("samba-monitor", version)
		return
	}
	if err := runOnce(os.Stdout, "/usr/bin/smbstatus", traffic.Collect); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type observation struct {
	*samba.Snapshot
	Traffic *traffic.Report `json:"traffic"`
}

func runOnce(out io.Writer, command string, collect func(uint16) (traffic.Sample, error)) error {
	const smbPort = 445
	before, trafficErr := collect(smbPort)
	snapshot, err := samba.Collect(context.Background(), command, 4*time.Second)
	if err != nil {
		return err
	}
	result := observation{Snapshot: snapshot}
	if trafficErr == nil {
		// Give a fast smbstatus invocation a useful minimum measurement window.
		time.Sleep(time.Second - time.Since(before.At))
		after, err := collect(smbPort)
		trafficErr = err
		if err == nil {
			report := traffic.Compare(before, after, snapshot.Sessions)
			result.Traffic = &report
		}
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return err
	}
	return trafficErr
}
