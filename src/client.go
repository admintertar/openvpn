package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
)

var (
	// 名称会用作证书 CN 和文件名，CN 最长 64 个字符。
	clientNameRegexp = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	// 域名、IPv4 或 IPv6，地址会写入 .ovpn，不允许空白等字符。
	serverAddrRegexp = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:_-]*$|^::[A-Fa-f0-9:.]*$`)

	// easy-rsa 的证书索引不支持并发写入。
	clientProfileMutex sync.Mutex
)

// clientProfile 是与账号同名的客户端配置文件及其证书。
type clientProfile struct {
	Name       string
	ServerAddr string
	ServerPort string
}

func (p clientProfile) FileName() string {
	return p.Name + ".ovpn"
}

func (p clientProfile) Validate() error {
	if !clientNameRegexp.MatchString(p.Name) {
		return errors.New("用户名只能包含字母、数字、点、下划线和短横线，且以字母或数字开头，才能新建同名配置文件；也可以改选已有的配置文件")
	}

	if !serverAddrRegexp.MatchString(p.ServerAddr) {
		return errors.New("VPN服务器地址格式错误")
	}

	if p.ServerPort != "" {
		if port, err := strconv.Atoi(p.ServerPort); err != nil || port < 1 || port > 65535 {
			return errors.New("VPN服务器端口格式错误")
		}
	}

	return nil
}

func (p clientProfile) configPath() string {
	return filepath.Join(ovData, "clients", p.FileName())
}

func (p clientProfile) certPath() string {
	return filepath.Join(ovData, "pki", "issued", p.Name+".crt")
}

func (p clientProfile) keyPath() string {
	return filepath.Join(ovData, "pki", "private", p.Name+".key")
}

// checkAvailable 确认没有同名的配置文件、证书或私钥。
// genclient 遇到已有私钥会直接复用，检查私钥可以避免误用 ca 或服务端的密钥。
func (p clientProfile) checkAvailable() error {
	for _, file := range []string{p.configPath(), p.certPath(), p.keyPath()} {
		if _, err := os.Lstat(file); err == nil {
			return fmt.Errorf("同名配置文件或证书 %s 已存在，请更换用户名或选择已有的配置文件", p.Name)
		} else if !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}

// Create 生成证书和配置文件，失败时清理本次生成的内容。
func (p clientProfile) Create() error {
	clientProfileMutex.Lock()
	defer clientProfileMutex.Unlock()

	if err := p.Validate(); err != nil {
		return err
	}

	if err := p.checkAvailable(); err != nil {
		return err
	}

	cmd := exec.Command("docker-entrypoint.sh", "genclient", p.Name, p.ServerAddr, p.ServerPort)
	if out, err := cmd.CombinedOutput(); err != nil {
		logger.Error(context.Background(), fmt.Sprintf("genclient %s: %v: %s", p.Name, err, out))
		p.cleanup()
		return errors.New("生成客户端配置文件失败")
	}

	return nil
}

func (p clientProfile) cleanup() {
	if _, err := os.Lstat(p.certPath()); err == nil {
		for _, args := range [][]string{{"--batch", "revoke", p.Name}, {"gen-crl"}} {
			if out, err := exec.Command("easyrsa", args...).CombinedOutput(); err != nil {
				logger.Error(context.Background(), fmt.Sprintf("easyrsa %v: %v: %s", args, err, out))
			}
		}
	}

	os.Remove(p.configPath())
	os.Remove(p.keyPath())
	os.Remove(filepath.Join(ovData, "pki", "reqs", p.Name+".req"))
}
