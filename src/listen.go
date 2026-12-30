package main

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// listeningProto 返回 OpenVPN 进程实际监听的协议，如 UDP + TCP，读取不到时为空。
// 配置修改后要重启才生效，因此不从 server.conf 读取。
// procDir 是该进程的 /proc 目录，manageAddr 是需要排除的管理接口地址。
func listeningProto(procDir, manageAddr string) string {
	fds, err := os.ReadDir(filepath.Join(procDir, "fd"))
	if err != nil {
		return ""
	}

	inodes := make(map[string]bool)
	for _, fd := range fds {
		link, _ := os.Readlink(filepath.Join(procDir, "fd", fd.Name()))
		if inode, ok := strings.CutPrefix(link, "socket:["); ok {
			inodes[strings.TrimSuffix(inode, "]")] = true
		}
	}

	_, managePort, _ := net.SplitHostPort(manageAddr)

	var protos []string
	for _, proto := range []string{"udp", "tcp"} {
		if hasListener(procDir, proto, managePort, inodes) || hasListener(procDir, proto+"6", managePort, inodes) {
			protos = append(protos, strings.ToUpper(proto))
		}
	}

	return strings.Join(protos, " + ")
}

// hasListener 在 /proc/<pid>/net/<table> 中查找属于该进程的监听端口。
func hasListener(procDir, table, managePort string, inodes map[string]bool) bool {
	const tcpListen = "0A"

	data, err := os.ReadFile(filepath.Join(procDir, "net", table))
	if err != nil {
		return false
	}

	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 || !inodes[fields[9]] {
			continue
		}

		if strings.HasPrefix(table, "tcp") {
			port, err := strconv.ParseUint(fields[1][strings.LastIndexByte(fields[1], ':')+1:], 16, 16)
			if err != nil || fields[3] != tcpListen || strconv.FormatUint(port, 10) == managePort {
				continue
			}
		}

		return true
	}

	return false
}
