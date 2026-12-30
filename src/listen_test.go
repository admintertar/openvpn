package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListeningProto(t *testing.T) {
	const (
		header = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
		tail   = " 00000000:00000000 00:00000000 00000000     0        0 "
		manage = "   0: 0100007F:1D51 00000000:0000 0A" + tail + "100 1 0\n"
		udp    = "   1: 00000000:04AA 00000000:0000 07" + tail + "101 2 0\n"
		tcp    = "   1: 00000000:04AA 00000000:0000 0A" + tail + "102 1 0\n"
		client = "   2: 020012AC:04AA 050012AC:EDD6 01" + tail + "103 1 0\n"
		other  = "   3: 00000000:2281 00000000:0000 0A" + tail + "999 1 0\n"
		tcp6   = "   0: 00000000000000000000000000000000:04AA 00000000000000000000000000000000:0000 0A" + tail + "102 1 0\n"
		udp6   = "   0: 00000000000000000000000000000000:04AA 00000000000000000000000000000000:0000 07" + tail + "101 2 0\n"
	)

	for _, test := range []struct {
		name string
		net  map[string]string
		want string
	}{
		{"只有 UDP", map[string]string{"udp": udp, "tcp": manage + other}, "UDP"},
		{"只有 TCP", map[string]string{"udp": "", "tcp": manage + tcp + client}, "TCP"},
		{"双协议", map[string]string{"udp": udp, "tcp": manage + tcp + client + other}, "UDP + TCP"},
		{"IPv6 双协议", map[string]string{"udp": "", "tcp": manage, "udp6": udp6, "tcp6": tcp6}, "UDP + TCP"},
		{"没有监听", map[string]string{"udp": "", "tcp": manage + client + other}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, sub := range []string{"fd", "net"} {
				if err := os.Mkdir(filepath.Join(dir, sub), 0755); err != nil {
					t.Fatal(err)
				}
			}
			for fd, target := range map[string]string{"0": "pipe:[1]", "3": "socket:[100]", "7": "socket:[101]", "8": "socket:[102]", "10": "socket:[103]"} {
				if err := os.Symlink(target, filepath.Join(dir, "fd", fd)); err != nil {
					t.Fatal(err)
				}
			}
			for table, content := range test.net {
				if err := os.WriteFile(filepath.Join(dir, "net", table), []byte(header+content), 0644); err != nil {
					t.Fatal(err)
				}
			}

			if got := listeningProto(dir, "127.0.0.1:7505"); got != test.want {
				t.Errorf("listeningProto = %q, want %q", got, test.want)
			}
		})
	}

	if got := listeningProto(filepath.Join(t.TempDir(), "missing"), "127.0.0.1:7505"); got != "" {
		t.Errorf("missing process: got %q", got)
	}
}
