package samba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/samba/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParse(t *testing.T) {
	s, err := Parse([]byte(fixture(t, "active")))
	if err != nil {
		t.Fatal(err)
	}
	a := s.Sessions["1"]
	if len(s.Sessions) != 2 || len(a.Channels) != 2 ||
		a.Channels["1"].Remote != "ipv4:192.0.2.1:50001" ||
		a.Created.Nanosecond() != 123456000 || s.Timestamp.Year() != 2026 {
		t.Fatal("session or timestamp mismatch")
	}
	opens := s.Files["/example/demo.temp"].Opens
	if len(opens) != 2 || opens["42/1"].Mode != "read_only" || opens["42/2"].Mode != "read_write" ||
		!slices.Equal(opens["42/1"].Sessions, []string{"1"}) ||
		!slices.Equal(opens["42/1"].Shares, []string{"10", "11"}) ||
		!slices.Equal(opens["42/2"].Shares, []string{"12"}) {
		t.Fatal("incorrect access or correlation")
	}
}

func TestIdentity(t *testing.T) {
	raw := fixture(t, "active")
	for _, tc := range []struct {
		data string
		want []string
	}{
		{strings.ReplaceAll(raw, "1002", "1001"), []string{"1"}},
		{strings.ReplaceAll(raw, `"unique_id": "2"`, `"unique_id": "1"`), []string{"1"}},
		{strings.ReplaceAll(strings.ReplaceAll(raw, "1002", "1001"), `"unique_id": "2"`, `"unique_id": "1"`), []string{"1", "2"}},
	} {
		s, err := Parse([]byte(tc.data))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Files["/example/demo.temp"].Opens["42/1"].Sessions; !slices.Equal(got, tc.want) {
			t.Errorf("sessions %v want %v", got, tc.want)
		}
	}
}

func TestInvalid(t *testing.T) {
	empty := fixture(t, "empty")
	for _, raw := range []string{"{", "{}", empty + "{}", strings.Replace(empty, "{}", "null", 1), strings.Replace(empty, "2026", "bad", 1), strings.Replace(empty, "{}", `{"1":null}`, 1)} {
		if s, err := Parse([]byte(raw)); err == nil || s != nil {
			t.Error("accepted invalid snapshot")
		}
	}
}

func TestCollect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "smbstatus")
	for _, tc := range []struct {
		script string
		ok     bool
	}{
		{"exit 1", false},
		{"echo invalid", false},
		{"[ \"$#\" = 1 ] && [ \"$1\" = --json ] && cat ../../testdata/samba/empty.json", true},
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+tc.script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		s, err := Collect(context.Background(), path, time.Second)
		if (err == nil) != tc.ok || (s != nil) != tc.ok {
			t.Fatalf("unexpected result: %v", err)
		}
	}
	if _, err := Collect(context.Background(), path, time.Nanosecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestAccessMode(t *testing.T) {
	for _, tc := range []struct {
		read, write, appendData bool
		want                    string
	}{
		{false, false, false, "metadata_or_other"},
		{true, false, false, "read_only"},
		{false, true, false, "write_only"},
		{false, false, true, "write_only"},
		{true, true, false, "read_write"},
		{true, false, true, "read_write"},
	} {
		mask := map[string]any{"READ_DATA": tc.read, "WRITE_DATA": tc.write, "APPEND_DATA": tc.appendData}
		if got := accessMode(mask); got != tc.want {
			t.Errorf("%v: got %s want %s", mask, got, tc.want)
		}
	}
	if accessMode(nil) != "unknown" || accessMode(map[string]any{"READ_DATA": false}) != "unknown" {
		t.Error("incomplete mask classified as known")
	}
}

func TestOutputLimit(t *testing.T) {
	var out limitedOutput
	if _, err := out.Write(make([]byte, maxOutput+1)); err == nil || out.buf.Len() != 0 {
		t.Error("oversized output accepted")
	}
}
