// Package samba reads local smbstatus JSON without accessing file contents.
package samba

import (
	"encoding/json"
	"errors"
	"slices"
	"time"
)

type Timestamp struct{ time.Time }

func (t *Timestamp) UnmarshalJSON(b []byte) error {
	var value string
	if err := json.Unmarshal(b, &value); err != nil {
		return err
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			t.Time = parsed
			return nil
		}
	}
	return errors.New("invalid Samba timestamp")
}

type Snapshot struct {
	Timestamp Timestamp          `json:"timestamp"`
	Version   string             `json:"version"`
	Sessions  map[string]Session `json:"sessions"`
	Shares    map[string]Share   `json:"tcons"`
	Files     map[string]File    `json:"open_files"`
}

type ServerID struct {
	PID    string `json:"pid"`
	Task   string `json:"task_id"`
	VNN    string `json:"vnn"`
	Unique string `json:"unique_id"`
}

func (id ServerID) complete() bool {
	return id.PID != "" && id.Task != "" && id.VNN != "" && id.Unique != ""
}

type Crypto struct {
	Cipher string `json:"cipher"`
	Degree string `json:"degree"`
}

type Session struct {
	ID         string             `json:"session_id"`
	Server     ServerID           `json:"server_id"`
	UID        *uint32            `json:"uid"`
	GID        *uint32            `json:"gid"`
	Username   string             `json:"username"`
	Group      string             `json:"groupname"`
	Created    Timestamp          `json:"creation_time"`
	Remote     string             `json:"remote_machine"`
	GUID       string             `json:"client_guid"`
	Dialect    string             `json:"session_dialect"`
	Encryption *Crypto            `json:"encryption,omitempty"`
	Signing    *Crypto            `json:"signing,omitempty"`
	Channels   map[string]Channel `json:"channels"`
}

type Channel struct {
	Local  string `json:"local_address"`
	Remote string `json:"remote_address"`
}

type Share struct {
	ID         string    `json:"tcon_id"`
	Session    string    `json:"session_id"`
	Server     ServerID  `json:"server_id"`
	Name       string    `json:"service"`
	Machine    string    `json:"machine"`
	Connected  Timestamp `json:"connected_at"`
	Encryption *Crypto   `json:"encryption,omitempty"`
	Signing    *Crypto   `json:"signing,omitempty"`
}

type File struct {
	Path string `json:"service_path"`
	Name string `json:"filename"`
	ID   struct {
		Device int64 `json:"devid"`
		Inode  int64 `json:"inode"`
		Ext    int64 `json:"extid"`
	} `json:"fileid"`
	Pending uint32            `json:"num_pending_deletes"`
	Opens   map[string]Handle `json:"opens"`
}

type Handle struct {
	UID       *uint32        `json:"uid"`
	Server    ServerID       `json:"server_id"`
	ID        string         `json:"share_file_id"`
	Opened    Timestamp      `json:"opened_at"`
	Access    map[string]any `json:"access_mask"`
	ShareMode map[string]any `json:"sharemode"`
	Caching   map[string]any `json:"caching,omitempty"`
	Oplock    map[string]any `json:"oplock,omitempty"`
	Mode      string         `json:"mode"`
	Sessions  []string       `json:"candidate_sessions"`
	Shares    []string       `json:"candidate_tcons"`
}

func accessMode(mask map[string]any) string {
	read, r := mask["READ_DATA"].(bool)
	write, w := mask["WRITE_DATA"].(bool)
	appendData, a := mask["APPEND_DATA"].(bool)
	if !r || !w || !a {
		return "unknown"
	}
	switch {
	case read && (write || appendData):
		return "read_write"
	case read:
		return "read_only"
	case write || appendData:
		return "write_only"
	default:
		return "metadata_or_other"
	}
}

type identity struct {
	server ServerID
	uid    uint32
}

func Parse(data []byte) (*Snapshot, error) {
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, errors.New("invalid smbstatus JSON or field type")
	}
	if s.Timestamp.IsZero() || s.Version == "" || s.Sessions == nil || s.Shares == nil || s.Files == nil {
		return nil, errors.New("incomplete smbstatus snapshot")
	}

	sessions := make(map[identity][]string)
	for id, session := range s.Sessions {
		if id == "" || id != session.ID || !session.Server.complete() || session.UID == nil || session.Created.IsZero() {
			return nil, errors.New("invalid Samba session")
		}
		key := identity{session.Server, *session.UID}
		sessions[key] = append(sessions[key], id)
	}
	for _, ids := range sessions {
		slices.Sort(ids)
	}
	shares := make(map[string][]string)
	for id, share := range s.Shares {
		if id == "" || id != share.ID || share.Session == "" || !share.Server.complete() || share.Name == "" || share.Connected.IsZero() {
			return nil, errors.New("invalid Samba tree connection")
		}
		shares[share.Session] = append(shares[share.Session], id)
	}
	for _, file := range s.Files {
		if len(file.Opens) == 0 || file.Path == "" || file.Name == "" {
			return nil, errors.New("invalid Samba open file")
		}
		for id, h := range file.Opens {
			if h.UID == nil || !h.Server.complete() || h.ID == "" || h.Opened.IsZero() {
				return nil, errors.New("invalid Samba handle")
			}
			h.Mode = accessMode(h.Access)
			h.Sessions = sessions[identity{h.Server, *h.UID}]
			// Samba reports the service path on files but only the service name on tcons.
			h.Shares = nil
			for _, sid := range h.Sessions {
				h.Shares = append(h.Shares, shares[sid]...)
			}
			slices.Sort(h.Shares)
			file.Opens[id] = h
		}
	}
	return &s, nil
}
