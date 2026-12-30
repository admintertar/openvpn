package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/viper"
)

// 协议设置的可选值，带 + 的表示同时监听两个协议。
var ovpnProtoRegexp = regexp.MustCompile(`^(?:(?:udp|tcp)[46]?|udp\+tcp|udp6\+tcp6)$`)

// 双协议时推送给客户端。不能写在客户端配置里：2.5 及更早的客户端
// 只要配置中有 TCP 地址，就会因为这个选项报错退出。
const pushExitNotify = `"explicit-exit-notify 1"`

type VPNConfig struct {
	ConfigPath string
	Lines      []string
	mu         sync.Mutex
}

func initOvpnConfig() (*VPNConfig, error) {
	configPath := path.Join(ovData, "server.conf")

	f, err := os.Open(configPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return &VPNConfig{ConfigPath: configPath, Lines: lines}, scanner.Err()
}

func (cfg *VPNConfig) Get(key string) (val string) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()

	keyPrefix := key + " "
	for _, line := range cfg.Lines {
		if strings.HasPrefix(line, keyPrefix) {
			return strings.TrimSpace(line[len(keyPrefix):])
		}
	}
	return ""
}

func (cfg *VPNConfig) Set(key, value string) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()

	found := false
	keyPrefix := key + " "
	newLine := fmt.Sprintf("%s %s", key, value)

	for i, line := range cfg.Lines {
		trim := strings.TrimSpace(line)

		isComment := false
		if strings.HasPrefix(trim, "#") {
			isComment = true
			trim = strings.TrimSpace(trim[1:])
		}

		if key == "push" {
			if keyPrefix+value == trim {
				if isComment {
					cfg.Lines[i] = newLine
				}

				found = true
				break
			}
		} else {
			if strings.HasPrefix(trim, keyPrefix) {
				cfg.Lines[i] = newLine
				found = true
				break
			}
		}

	}

	if !found {
		cfg.Lines = append(cfg.Lines, fmt.Sprintf("%s %s", key, value))
	}
}

func (cfg *VPNConfig) SetLine(index int, content string) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()

	if index >= 0 && index < len(cfg.Lines) {
		cfg.Lines[index] = content
	} else {
		cfg.Lines = append(cfg.Lines, content)
	}
}

func (cfg *VPNConfig) Delete(key string) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()

	keyPrefix := key + " "

	var newLines []string
	for _, line := range cfg.Lines {
		trim := strings.TrimSpace(line)

		if strings.HasPrefix(trim, "push") {
			if key == trim {
				continue
			}
		} else {
			if strings.HasPrefix(trim, keyPrefix) {
				continue
			}
		}

		newLines = append(newLines, line)
	}

	cfg.Lines = newLines
}

func (cfg *VPNConfig) DeleteLines(indexes []int) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()

	var newLines []string
	for i, line := range cfg.Lines {
		if !slices.Contains(indexes, i) {
			newLines = append(newLines, line)
		}
	}

	cfg.Lines = newLines
}

// listenProtos 把协议设置拆成要监听的协议，启用 ipv6 时统一使用 udp6/tcp6。
func listenProtos(proto string, ipv6 bool) []string {
	protos := strings.Split(proto, "+")
	if ipv6 {
		for i, p := range protos {
			if !strings.HasSuffix(p, "6") {
				protos[i] = strings.TrimSuffix(p, "4") + "6"
			}
		}
	}

	return protos
}

// SetListen 更新监听的端口和协议。
// 双协议使用 OpenVPN 2.7 的多监听，即每个协议一行 local <地址> <端口> <协议>。
func (cfg *VPNConfig) SetListen(port int, proto string, ipv6 bool) {
	protos := listenProtos(proto, ipv6)

	cfg.Set("port", strconv.Itoa(port))
	cfg.Set("proto", protos[0])

	hosts, dual := cfg.localHosts()

	if len(protos) > 1 {
		if len(hosts) == 0 {
			hosts = []string{"*"}
		}

		var lines []string
		for _, host := range hosts {
			for _, p := range protos {
				lines = append(lines, fmt.Sprintf("local %s %d %s", host, port, p))
			}
		}
		cfg.replaceLocal(lines)

		if cfg.Get("explicit-exit-notify") == "" {
			cfg.Set("explicit-exit-notify", "1")
		}
		cfg.Set("push", pushExitNotify)
		return
	}

	// 只还原双协议写入的 local，手动配置的保持不变。
	if dual {
		var lines []string
		for _, host := range hosts {
			if host != "*" {
				lines = append(lines, "local "+host)
			}
		}
		cfg.replaceLocal(lines)
		cfg.Delete("push " + pushExitNotify)
	}
}

// localHosts 返回 local 指定的监听地址，以及它们是否都同时监听了同一端口的 UDP 和 TCP。
func (cfg *VPNConfig) localHosts() (hosts []string, dual bool) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()

	listeners := make(map[string][]string)
	dual = true

	for _, line := range cfg.Lines {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "local" {
			continue
		}

		if !slices.Contains(hosts, fields[1]) {
			hosts = append(hosts, fields[1])
		}

		if len(fields) != 4 || len(fields[3]) < 3 {
			dual = false
			continue
		}
		key := fields[1] + " " + fields[2]
		listeners[key] = append(listeners[key], fields[3][:3])
	}

	for _, protos := range listeners {
		if len(protos) != 2 || !slices.Contains(protos, "udp") || !slices.Contains(protos, "tcp") {
			dual = false
		}
	}

	return hosts, dual && len(hosts) > 0
}

// replaceLocal 用 lines 替换全部 local 配置，原来没有时写在 proto 之后。
func (cfg *VPNConfig) replaceLocal(lines []string) {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()

	var newLines []string
	index, protoIndex := -1, -1
	for _, line := range cfg.Lines {
		fields := strings.Fields(line)
		if len(fields) > 1 && fields[0] == "local" {
			if index < 0 {
				index = len(newLines)
			}
			continue
		}

		newLines = append(newLines, line)
		if len(fields) > 1 && fields[0] == "proto" {
			protoIndex = len(newLines)
		}
	}

	if index < 0 {
		index = protoIndex
	}
	if index < 0 {
		index = len(newLines)
	}

	cfg.Lines = slices.Insert(newLines, index, lines...)
}

func (cfg *VPNConfig) Save() {
	cfg.mu.Lock()
	defer cfg.mu.Unlock()
	os.WriteFile(cfg.ConfigPath, []byte(strings.Join(cfg.Lines, "\n")+"\n"), 0644)
}

func (cfg *VPNConfig) Update(key string, val string) {
	switch key {
	case "openvpn.ovpn_port", "openvpn.ovpn_proto":
		cfg.SetListen(conf.Openvpn.OvpnPort, conf.Openvpn.OvpnProto, conf.Openvpn.OvpnIpv6)
	case "openvpn.ovpn_max_clients":
		cfg.Set("max-clients", val)
	case "openvpn.ovpn_subnet":
		oldSubnet := cfg.Get("server")
		ip, ipnet, err := net.ParseCIDR(val)
		if err != nil {
			logger.Error(context.Background(), err.Error())
			return
		}
		val = fmt.Sprintf("%s %s", ip.String(), net.IP(ipnet.Mask).String())
		cfg.Set("server", val)

		ipt := "iptables-nft"
		checkCmd := exec.Command("iptables-legacy", "-L", "-n", "-t", "nat")
		if err := checkCmd.Run(); err == nil {
			ipt = "iptables-legacy"
		}

		if oldSubnet != "" && oldSubnet != val {
			getOldCmd := exec.Command(ipt, "-t", "nat", "-C", "POSTROUTING", "-s", strings.ReplaceAll(oldSubnet, " ", "/"), "-j", "MASQUERADE")
			if err := getOldCmd.Run(); err == nil {
				delOldCmd := exec.Command(ipt, "-t", "nat", "-D", "POSTROUTING", "-s", strings.ReplaceAll(oldSubnet, " ", "/"), "-j", "MASQUERADE")
				if out, err := delOldCmd.CombinedOutput(); err != nil {
					if len(out) == 0 {
						out = []byte(err.Error())
					}
					logger.Error(context.Background(), string(out))
				}
			}
		}

		getCmd := exec.Command(ipt, "-t", "nat", "-C", "POSTROUTING", "-s", strings.ReplaceAll(val, " ", "/"), "-j", "MASQUERADE")
		if err := getCmd.Run(); err != nil {
			addCmd := exec.Command(ipt, "-t", "nat", "-A", "POSTROUTING", "-s", strings.ReplaceAll(val, " ", "/"), "-j", "MASQUERADE")
			if out, err := addCmd.CombinedOutput(); err != nil {
				if len(out) == 0 {
					out = []byte(err.Error())
				}
				logger.Error(context.Background(), string(out))
			}
		}
	case "openvpn.ovpn_gateway":
		if val == "true" {
			var dnsIndices []int
			for i, line := range cfg.Lines {
				if strings.Contains(line, "dhcp-option DNS") {
					dnsIndices = append(dnsIndices, i)
				}
			}

			if len(dnsIndices) > 0 {
				if len(dnsIndices) == 1 {
					cfg.SetLine(dnsIndices[0], fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns1")))
					cfg.SetLine(len(cfg.Lines), fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns2")))
				} else if len(dnsIndices) == 2 {
					cfg.SetLine(dnsIndices[0], fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns1")))
					cfg.SetLine(dnsIndices[1], fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns2")))
				} else {
					cfg.SetLine(dnsIndices[0], fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns1")))
					cfg.SetLine(dnsIndices[1], fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns2")))
					cfg.DeleteLines(dnsIndices[2:])
				}
			} else {
				cfg.SetLine(len(cfg.Lines), fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns1")))
				cfg.SetLine(len(cfg.Lines), fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns2")))
			}

			cfg.Set("push", `"redirect-gateway def1 ipv6 bypass-dhcp"`)
		} else {
			cfg.Delete(fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns1")))
			cfg.Delete(fmt.Sprintf(`push "dhcp-option DNS %s"`, viper.GetString("openvpn.ovpn_push_dns2")))
			cfg.Delete(`push "redirect-gateway def1 ipv6 bypass-dhcp"`)
		}
	case "openvpn.ovpn_management":
		cfg.Set("management", strings.ReplaceAll(val, ":", " "))
	case "openvpn.ovpn_ipv6":
		ipt := "ip6tables-nft"
		checkCmd := exec.Command("ip6tables-legacy", "-L", "-n", "-t", "nat")
		if err := checkCmd.Run(); err == nil {
			ipt = "ip6tables-legacy"
		}

		if val == "true" {
			cfg.SetListen(conf.Openvpn.OvpnPort, conf.Openvpn.OvpnProto, true)
			cfg.Set("server-ipv6", conf.Openvpn.OvpnSubnet6)

			getCmd := exec.Command(ipt, "-t", "nat", "-C", "POSTROUTING", "-s", conf.Openvpn.OvpnSubnet6, "-j", "MASQUERADE")
			if err := getCmd.Run(); err != nil {
				addCmd := exec.Command(ipt, "-t", "nat", "-A", "POSTROUTING", "-s", conf.Openvpn.OvpnSubnet6, "-j", "MASQUERADE")
				if out, err := addCmd.CombinedOutput(); err != nil {
					if len(out) == 0 {
						out = []byte(err.Error())
					}
					logger.Error(context.Background(), string(out))
				}
			}
		} else {
			cfg.SetListen(conf.Openvpn.OvpnPort, conf.Openvpn.OvpnProto, false)
			cfg.Delete("server-ipv6")

			getCmd := exec.Command(ipt, "-t", "nat", "-C", "POSTROUTING", "-s", conf.Openvpn.OvpnSubnet6, "-j", "MASQUERADE")
			if err := getCmd.Run(); err == nil {
				delCmd := exec.Command(ipt, "-t", "nat", "-D", "POSTROUTING", "-s", conf.Openvpn.OvpnSubnet6, "-j", "MASQUERADE")
				if out, err := delCmd.CombinedOutput(); err != nil {
					if len(out) == 0 {
						out = []byte(err.Error())
					}
					logger.Error(context.Background(), string(out))
				}
			}
		}
	case "openvpn.ovpn_subnet6":
		if viper.GetBool("openvpn.ovpn_ipv6") {
			oldSubnet6 := cfg.Get("server-ipv6")

			cfg.Set("server-ipv6", val)

			ipt := "ip6tables-nft"
			checkCmd := exec.Command("ip6tables-legacy", "-L", "-n", "-t", "nat")
			if err := checkCmd.Run(); err == nil {
				ipt = "ip6tables-legacy"
			}

			if oldSubnet6 != "" && oldSubnet6 != val {
				getOldCmd := exec.Command(ipt, "-t", "nat", "-C", "POSTROUTING", "-s", oldSubnet6, "-j", "MASQUERADE")
				if err := getOldCmd.Run(); err == nil {
					delOldCmd := exec.Command(ipt, "-t", "nat", "-D", "POSTROUTING", "-s", oldSubnet6, "-j", "MASQUERADE")
					if out, err := delOldCmd.CombinedOutput(); err != nil {
						if len(out) == 0 {
							out = []byte(err.Error())
						}
						logger.Error(context.Background(), string(out))
					}
				}
			}

			getCmd := exec.Command(ipt, "-t", "nat", "-C", "POSTROUTING", "-s", val, "-j", "MASQUERADE")
			if err := getCmd.Run(); err != nil {
				addCmd := exec.Command(ipt, "-t", "nat", "-A", "POSTROUTING", "-s", val, "-j", "MASQUERADE")
				if out, err := addCmd.CombinedOutput(); err != nil {
					if len(out) == 0 {
						out = []byte(err.Error())
					}
					logger.Error(context.Background(), string(out))
				}
			}
		}
	case "openvpn.ovpn_push_dns1":
		var dnsIndices []int
		for i, line := range cfg.Lines {
			if strings.Contains(line, "dhcp-option DNS") {
				dnsIndices = append(dnsIndices, i)
			}
		}

		if len(dnsIndices) > 0 {
			cfg.SetLine(dnsIndices[0], fmt.Sprintf(`push "dhcp-option DNS %s"`, val))
		} else {
			cfg.SetLine(len(cfg.Lines), fmt.Sprintf(`push "dhcp-option DNS %s"`, val))
		}
	case "openvpn.ovpn_push_dns2":
		var dnsIndices []int
		for i, line := range cfg.Lines {
			if strings.Contains(line, "dhcp-option DNS") {
				dnsIndices = append(dnsIndices, i)
			}
		}

		if len(dnsIndices) > 1 {
			cfg.SetLine(dnsIndices[1], fmt.Sprintf(`push "dhcp-option DNS %s"`, val))
		} else {
			cfg.SetLine(len(cfg.Lines), fmt.Sprintf(`push "dhcp-option DNS %s"`, val))
		}
	}

	cfg.Save()
}
