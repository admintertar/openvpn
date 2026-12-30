# ovgo

![image-20240529110841439](https://raw.githubusercontent.com/GavinTan/files/master/picgo/image-20240529110841439.png)

![20220930173030](https://raw.githubusercontent.com/GavinTan/files/master/picgo/20220930173030.png)

![20220930173103](https://raw.githubusercontent.com/GavinTan/files/master/picgo/20220930173103.png)

![image-20241015170847764](https://raw.githubusercontent.com/GavinTan/files/master/picgo/image-20241015170847764.png)

**openvpn 安全与加密相关配置参考于[openvpn-install](https://github.com/angristan/openvpn-install?tab=readme-ov-file#security-and-encryption)的Security and Encryption部分。**

> 提示：
>
> 1. 管理员登录账号密码默认`admin:admin`，登录后可在系统设置里修改。
> 2. 系统同时支持使用vpn账号登录，vpn账号登录后可设置mfa、修改密码、下载配置文件。
> 3. 第一步：web -> 管理 -> 客户端里生成下载客户端配置文件。
> 4. 第二部：web -> 管理 -> VPN 账号里管理添加账号（默认启用账号验证可在 VPN 账号里开启或关闭）。
> 5. 第三步：使用vpn账号登录 -> web -> 下载客户端 （设置mfa、修改密码）-> 下载配置文件 -> 导入客户端进行连接。
>
> 
>
> 注意：
>
> 1. 默认场景应用于组网禁用vpn网关，如果需要客户端所有流量都走 openvpn 需要在系统设置openvpn里启用vpn网关。
> 2. 系统设置里修改openvpn配置生效必须启用自动更新配置，如果要保留自己修改的server.conf配置则需要禁用自动更新配置。
> 3. 系统设置openvpn配置只是修改了server.conf，应用需要手动重启openvpn服务。
> 4. 设置mfa需要使用要设置的vpn账号登录用户页面后进行mfa设置，在用户页面下载配置文件会动态更新配置文件mfa参数，客户端页面的开启mfa选项是直接在配置文件添加mfa参数（直接在后台下载配置文件需要设置该选项，通过用户页面下载配置文件可忽略）。
> 5. 在创建客户端后关闭账号验证客户端的配置文件存在auth-user-pass参数客户端会依旧弹出登录，登录信息可以随便输入不会做验证，若有弹窗困扰的建议手动编辑客户端配置文件注释掉参数或重新生成客户端配置文件。
> 5. 默认生成的证书一年有效期，如果想要设置更长时间的有效期可以添加环境变量EASYRSA_CA_EXPIRE、EASYRSA_CERT_EXPIRE、EASYRSA_CRL_DAYS设置来覆盖默认设置，例：EASYRSA_CA_EXPIRE=3650。

## 支持功能

- 账号管理
- 证书管理
- ipv6支持
- ldap支持
- mfa支持
- 邮件通知
- 连接历史记录
- vpn账号固定ip
- vpn账号分组路由推送
- 在线编辑server.conf
- 在线重启openvpn服务
- 一键生成客户端 & CCD配置文件
- 添加账号时可同时生成同名的客户端配置文件

## Quick Start

> 裸机部署：目前提供一个支持部分发行版的安装脚本`scripts/openvpn-install.sh`。
>
> 与上游的差异、发布注意事项和同步方式见 [Fork 维护说明](doc/fork-maintenance.md)。

从仓库源码构建并运行包含 OpenVPN 2.7.10 的本地镜像

```shell
docker build -f build/Dockerfile -t yyxx/ovgo:local --build-arg VERSION=local .

docker run -d \
  --name ovgo \
  --cap-add=NET_ADMIN \
  --device /dev/net/tun:/dev/net/tun \
  -p 1194:1194/udp \
  -p 1194:1194/tcp \
  -p 8833:8833 \
  -v "$(pwd)/data":/data \
  yyxx/ovgo:local
```

### compose

- 安装 Docker Engine 和 Docker Compose。Debian 13 可使用以下命令

  ```bash
  apt-get update
  apt-get install -y docker.io docker-compose docker-buildx
  systemctl enable --now docker
  ```
  
- 在项目根目录使用仓库内的 `docker-compose.yml`

  ```yaml
  services:
    openvpn:
      image: yyxx/ovgo:local
      build:
        context: .
        dockerfile: build/Dockerfile
        args:
          VERSION: local
      restart: unless-stopped
      cap_add:
        - NET_ADMIN
      devices:
        - /dev/net/tun:/dev/net/tun
      environment:
        OVPN_DATA: ${OVGO_CONTAINER_DATA_DIR:-/data}
      ports:
        - "1194:1194/udp"
        - "1194:1194/tcp"
        - "8833:8833"
      volumes:
        - ${OVGO_DATA_DIR:-./data}:${OVGO_CONTAINER_DATA_DIR:-/data}
        - /etc/localtime:/etc/localtime:ro
  ```
  
- 运行 openvpn

  ```bash
  docker compose up -d --build
  ```



## 同时支持 UDP 和 TCP

一个 OpenVPN 进程可以在同一个端口上同时监听 UDP 和 TCP（需要 OpenVPN 2.7 及以上，镜像已包含），两种连接共用子网、账号、固定 IP 和防火墙规则。

1. 放行端口的 UDP 和 TCP，包括 docker 端口映射、服务器防火墙和云安全组
2. 在系统设置里启用 系统-基本-自动更新配置
3. 在系统设置 openvpn 里把协议改为 `UDP + TCP`，然后重启 openvpn 服务

之后生成的客户端配置会优先使用 UDP，5 秒内没有响应就改用 TCP。以前生成的配置仍按原来的协议连接，需要自动切换时，删除其中的 `proto`、`remote` 和 `explicit-exit-notify`，换成：

```
remote <服务器地址> 1194 udp
remote <服务器地址> 1194 tcp
server-poll-timeout 5
```

没有启用自动更新配置时，在 `server.conf` 的 `proto` 之后加上以下内容，效果相同：

```
local * 1194 udp
local * 1194 tcp
push "explicit-exit-notify 1"
```

连接中途 UDP 断掉时，客户端要等心跳超时才会改用 TCP。新安装默认为 `keepalive 5 20`，即 20 秒没有心跳就重连；以前安装的是 `keepalive 10 60`，需要更快切换时在 `server.conf` 里修改，然后重启 openvpn 服务。

## IPV6

>注意：
>
>1. 需要在页面系统设置openvpn里启用ipv6
>2. 启用ipv6后客户端跟服务器的proto需要都指定udp6/tcp6
>3. docker的网络需要启用ipv6支持
>4. 使用openvpn-connect客户端的需要使用3.4.1以后的版本

```bash
services:
  openvpn:
    image: yyxx/ovgo
    cap_add:
      - NET_ADMIN
    ports:
      - "1194:1194/udp"
      - "1194:1194/tcp"
      - "8833:8833"
    volumes:
      - ./data:/data
      - /etc/localtime:/etc/localtime:ro
    sysctls:
      - net.ipv6.conf.default.disable_ipv6=0
      - net.ipv6.conf.all.forwarding=1

networks:
  default:
    enable_ipv6: true
```

## LDAP

> 在系统设置里启用LDAP认证，启用LDAP认证后本地的VPN账号将不在工作。

部分参数说明：

- LDAP_URL：ldap连接TLS 例：ldaps://example.org:636
- LDAP_USER_ATTRIBUTE：根据当前使用的LDAP服务器设置，例：OpenLDAP：uid ； Windows AD: sAMAccountName
- LDAP_USER_ATTR_IPADDR_NAME：可在ldap服务器添加ipaddr自定义字段，也可以设置为ldap已经存在其他的未使用字段 例：mobile、homePhone
- LDAP_USER_ATTR_CONFIG_NAME：可在ldap服务器添加config自定义字段，也可以设置为ldap已经存在其他的未使用字段 例：mobile、homePhone
