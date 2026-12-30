package main

import (
	"strings"
	"testing"
)

func TestSetListen(t *testing.T) {
	const (
		udp  = "port 1194\nproto udp\ndev tun\nexplicit-exit-notify 1"
		tcp  = "port 1194\nproto tcp\ndev tun"
		dual = "port 1194\nproto udp\nlocal * 1194 udp\nlocal * 1194 tcp\ndev tun\nexplicit-exit-notify 1\npush \"explicit-exit-notify 1\""
	)

	for _, test := range []struct {
		name, before string
		port         int
		proto        string
		ipv6         bool
		want         string
	}{
		{"单协议不变", udp, 1194, "udp", false, udp},
		{"单协议改端口", udp, 443, "udp", false, strings.Replace(udp, "1194", "443", 1)},
		{"UDP 改为双协议", udp, 1194, "udp+tcp", false, dual},
		{"TCP 改为双协议时补上退出通知", tcp, 1194, "udp+tcp", false, dual},
		{"重复写入不变", dual, 1194, "udp+tcp", false, dual},
		{"双协议改端口", dual, 443, "udp+tcp", false, strings.ReplaceAll(dual, "1194", "443")},
		{"双协议启用 ipv6", dual, 1194, "udp+tcp", true,
			"port 1194\nproto udp6\nlocal * 1194 udp6\nlocal * 1194 tcp6\ndev tun\nexplicit-exit-notify 1\npush \"explicit-exit-notify 1\""},
		{"双协议改回 UDP", dual, 1194, "udp", false, udp},
		{"单协议启用 ipv6", udp, 1194, "udp", true, strings.Replace(udp, "proto udp", "proto udp6", 1)},
		{"双协议保留监听地址", "port 1194\nproto udp\nlocal 192.0.2.1\nexplicit-exit-notify 1", 1194, "udp+tcp", false,
			"port 1194\nproto udp\nlocal 192.0.2.1 1194 udp\nlocal 192.0.2.1 1194 tcp\nexplicit-exit-notify 1\npush \"explicit-exit-notify 1\""},
		{"改回单协议时还原监听地址", "port 1194\nproto udp\nlocal 192.0.2.1 1194 udp\nlocal 192.0.2.1 1194 tcp\npush \"explicit-exit-notify 1\"", 1194, "tcp", false,
			"port 1194\nproto tcp\nlocal 192.0.2.1"},
		{"单协议不改手动配置的监听", "port 1194\nproto udp\nlocal * 1194 udp\nlocal * 443 tcp", 1194, "udp", false,
			"port 1194\nproto udp\nlocal * 1194 udp\nlocal * 443 tcp"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := &VPNConfig{Lines: strings.Split(test.before, "\n")}
			cfg.SetListen(test.port, test.proto, test.ipv6)

			if got := strings.Join(cfg.Lines, "\n"); got != test.want {
				t.Errorf("got:\n%s\n\nwant:\n%s", got, test.want)
			}
		})
	}
}

func TestOvpnProtoRegexp(t *testing.T) {
	for proto, valid := range map[string]bool{
		"udp": true, "tcp": true, "udp6": true, "tcp4": true, "udp+tcp": true, "udp6+tcp6": true,
		"": false, "tcp+udp": false, "udp+udp": false, "udp+tcp6": false, "udp\nup x": false, "udp\n": false,
	} {
		if got := ovpnProtoRegexp.MatchString(proto); got != valid {
			t.Errorf("MatchString(%q) = %v, want %v", proto, got, valid)
		}
	}
}

func TestParseRealAddress(t *testing.T) {
	for _, test := range []struct{ addr, ip, proto string }{
		{"udp4:203.0.113.10:5000", "203.0.113.10", "UDP"},
		{"tcp4-server:203.0.113.10:5000", "203.0.113.10", "TCP"},
		{"udp6:203.0.113.10:5000", "203.0.113.10", "UDP"},
		{"udp6:[2001:db8::1]:5000", "2001:db8::1", "UDP"},
		{"tcp6-server:[2001:db8::1]:5000", "2001:db8::1", "TCP"},
		{"203.0.113.10:5000", "203.0.113.10", ""},
		{"203.0.113.10", "203.0.113.10", ""},
		{"2001:db8::1", "2001:db8::1", ""},
	} {
		if ip, proto := parseRealAddress(test.addr); ip != test.ip || proto != test.proto {
			t.Errorf("parseRealAddress(%q) = %q, %q, want %q, %q", test.addr, ip, proto, test.ip, test.proto)
		}
	}
}
