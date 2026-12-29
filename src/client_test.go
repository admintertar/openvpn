package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientProfileValidate(t *testing.T) {
	for _, test := range []struct {
		name, addr, port string
		valid            bool
	}{
		{"zhangsan", "vpn.example.com", "", true},
		{"zhang.san_01-x", "203.0.113.10", "1194", true},
		{"zhangsan", "2001:db8::1", "65535", true},
		{"zhangsan", "::1", "1", true},
		{"", "vpn.example.com", "", false},
		{"张三", "vpn.example.com", "", false},
		{"a@b.com", "vpn.example.com", "", false},
		{"../ca", "vpn.example.com", "", false},
		{"-batch", "vpn.example.com", "", false},
		{"a b", "vpn.example.com", "", false},
		{"a\nb", "vpn.example.com", "", false},
		{strings.Repeat("a", 65), "vpn.example.com", "", false},
		{"zhangsan", "", "", false},
		{"zhangsan", "vpn.example.com\nup /tmp/x", "", false},
		{"zhangsan", "vpn.example.com 443", "", false},
		{"zhangsan", "vpn.example.com", "0", false},
		{"zhangsan", "vpn.example.com", "65536", false},
		{"zhangsan", "vpn.example.com", "1194\nup x", false},
	} {
		err := clientProfile{test.name, test.addr, test.port}.Validate()
		if (err == nil) != test.valid {
			t.Errorf("Validate(%q, %q, %q) = %v, want valid %v", test.name, test.addr, test.port, err, test.valid)
		}
	}
}

// setupProfileEnv 用假的 docker-entrypoint.sh 和 easyrsa 代替真实命令。
func setupProfileEnv(t *testing.T, entrypoint string) string {
	t.Helper()

	dataDir, binDir := t.TempDir(), t.TempDir()
	for _, dir := range []string{"clients", "pki/issued", "pki/private", "pki/reqs"} {
		if err := os.MkdirAll(filepath.Join(dataDir, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}

	easyrsa := `[ "$2" = revoke ] && rm -f "$DATA/pki/issued/$3.crt"; echo "$*" >>"$DATA/easyrsa.log"`
	for name, body := range map[string]string{"docker-entrypoint.sh": entrypoint, "easyrsa": easyrsa} {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}

	oldData := ovData
	ovData = dataDir
	t.Cleanup(func() { ovData = oldData })
	t.Setenv("DATA", dataDir)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	return dataDir
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestClientProfileCreate(t *testing.T) {
	dataDir := setupProfileEnv(t, `echo "$*" >"$DATA/clients/$2.ovpn"`)

	p := clientProfile{"zhangsan", "vpn.example.com", "1194"}
	if err := p.Create(); err != nil {
		t.Fatalf("create: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(dataDir, "clients", "zhangsan.ovpn"))
	if got, want := strings.TrimSpace(string(data)), "genclient zhangsan vpn.example.com 1194"; got != want {
		t.Errorf("command = %q, want %q", got, want)
	}

	if err := p.Create(); err == nil {
		t.Error("creating an existing profile should fail")
	}
}

func TestClientProfileCreateRefusesExistingKey(t *testing.T) {
	dataDir := setupProfileEnv(t, `echo called >"$DATA/called"`)
	caKey := filepath.Join(dataDir, "pki", "private", "ca.key")
	if err := os.WriteFile(caKey, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := (clientProfile{"ca", "vpn.example.com", ""}).Create(); err == nil {
		t.Error("profile named after the CA key should be refused")
	}
	if exists(filepath.Join(dataDir, "called")) {
		t.Error("genclient should not run when a key already exists")
	}
	if !exists(caKey) {
		t.Error("existing key must not be removed")
	}
}

func TestClientProfileCreateCleansUpOnFailure(t *testing.T) {
	dataDir := setupProfileEnv(t, `for f in clients/$2.ovpn pki/issued/$2.crt pki/private/$2.key pki/reqs/$2.req; do echo x >"$DATA/$f"; done; exit 1`)

	if err := (clientProfile{"zhangsan", "vpn.example.com", ""}).Create(); err == nil {
		t.Fatal("create should fail")
	}

	for _, file := range []string{"clients/zhangsan.ovpn", "pki/issued/zhangsan.crt", "pki/private/zhangsan.key", "pki/reqs/zhangsan.req"} {
		if exists(filepath.Join(dataDir, file)) {
			t.Errorf("%s should be removed after a failure", file)
		}
	}

	log, _ := os.ReadFile(filepath.Join(dataDir, "easyrsa.log"))
	if got, want := string(log), "--batch revoke zhangsan\ngen-crl\n"; got != want {
		t.Errorf("easyrsa calls = %q, want %q", got, want)
	}
}
