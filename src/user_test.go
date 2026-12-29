package main

import (
	"os"
	"path"
	"testing"
)

func TestQueueClientIPIsScopedToUsername(t *testing.T) {
	dataDir := t.TempDir()

	if err := queueClientIP(dataDir, "tw-claude", "10.8.0.210"); err != nil {
		t.Fatalf("queue tw-claude IP: %v", err)
	}
	if err := queueClientIP(dataDir, "yuenan", "10.8.0.220"); err != nil {
		t.Fatalf("queue yuenan IP: %v", err)
	}

	for _, test := range []struct {
		username string
		want     string
	}{
		{username: "tw-claude", want: "10.8.0.210"},
		{username: "yuenan", want: "10.8.0.220"},
	} {
		data, err := os.ReadFile(queuedClientFilePath(dataDir, queuedClientIPPrefix, test.username))
		if err != nil {
			t.Fatalf("read %s queued IP: %v", test.username, err)
		}
		if got := string(data); got != test.want {
			t.Errorf("%s queued IP = %q, want %q", test.username, got, test.want)
		}
	}

	if _, err := os.Stat(path.Join(dataDir, ".ovip")); !os.IsNotExist(err) {
		t.Fatalf("legacy global queue should not be created, stat error = %v", err)
	}
}

func TestQueueClientIPClearsAddressForUser(t *testing.T) {
	dataDir := t.TempDir()
	username := "tw-claude"

	if err := queueClientIP(dataDir, username, "10.8.0.210"); err != nil {
		t.Fatalf("queue fixed IP: %v", err)
	}
	if err := queueClientIP(dataDir, username, ""); err != nil {
		t.Fatalf("clear fixed IP: %v", err)
	}
	if _, err := os.Stat(queuedClientFilePath(dataDir, queuedClientIPPrefix, username)); !os.IsNotExist(err) {
		t.Fatalf("user queued IP should be removed, stat error = %v", err)
	}
}

func TestQueueClientConfigIsScopedToUsername(t *testing.T) {
	dataDir := t.TempDir()
	config := "push \"route 10.99.0.0 255.255.0.0\"\npush \"dhcp-option DNS 10.99.0.1\""

	if err := queueClientConfig(dataDir, "userA", config); err != nil {
		t.Fatalf("queue userA config: %v", err)
	}
	// userB 没有分组配置，不能影响或读到 userA 的配置。
	if err := queueClientConfig(dataDir, "userB", ""); err != nil {
		t.Fatalf("queue empty userB config: %v", err)
	}

	data, err := os.ReadFile(queuedClientFilePath(dataDir, queuedClientConfigPrefix, "userA"))
	if err != nil {
		t.Fatalf("read userA queued config: %v", err)
	}
	if got := string(data); got != config {
		t.Errorf("userA queued config = %q, want %q", got, config)
	}
	if _, err := os.Stat(queuedClientFilePath(dataDir, queuedClientConfigPrefix, "userB")); !os.IsNotExist(err) {
		t.Errorf("userB should have no queued config, stat error = %v", err)
	}
	if _, err := os.Stat(path.Join(dataDir, ".ovc")); !os.IsNotExist(err) {
		t.Errorf("legacy global config should not be created, stat error = %v", err)
	}

	if err := queueClientConfig(dataDir, "userA", ""); err != nil {
		t.Fatalf("clear userA config: %v", err)
	}
	if _, err := os.Stat(queuedClientFilePath(dataDir, queuedClientConfigPrefix, "userA")); !os.IsNotExist(err) {
		t.Errorf("userA queued config should be removed, stat error = %v", err)
	}
}
