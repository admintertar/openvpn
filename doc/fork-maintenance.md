# Fork 维护说明

本仓库是 [GavinTan/ovgo](https://github.com/GavinTan/ovgo) 的 fork。本文记录它与上游的差异、发布注意事项，以及向上游提 PR 和同步上游的步骤。

最后更新：2026-12-30，对应上游 `a80617c`。

## 分支约定

| 分支 | 用途 |
| --- | --- |
| `origin/main` | fork 的主分支，从这里发布 |
| `fix/*` | fork 内的修改，合并到 `origin/main` |
| `upstream-pr/*` | 提给上游的修改，**必须从 `upstream/main` 拉出** |

PR 只包含所在分支的提交。只要 `upstream-pr/*` 从 `upstream/main` 拉出，fork 独有的修改就不会进入上游 PR。

## 与上游的差异

| 内容 | 提交 | 是否提给上游 |
| --- | --- | --- |
| 静态 IP 按用户名隔离 | `c4e675d` | 已提交 [#136](https://github.com/GavinTan/ovgo/pull/136) |
| 分组 VPN 配置按用户名隔离 | `40677bd` | 已提交 [#136](https://github.com/GavinTan/ovgo/pull/136) |
| 账号页默认选中根分组，刷新时保留选中的分组 | `817f31a`、`98e5886` 的一部分 | 已提交 [#137](https://github.com/GavinTan/ovgo/pull/137) |
| 响应式界面 | `817f31a`、`81f2479`、`34bface`、`b83f842` | 改动较大，先开 issue 询问 |
| 响应式界面的问题修复 | `98e5886` | 依赖响应式界面，不能单独提 |
| 添加账号时新建同名配置文件 | `src/client.go` 及添加账号表单 | 可以，独立功能，先开 issue 询问 |
| 单进程同时监听 UDP 和 TCP，在线列表显示协议 | `SetListen`（`src/ovpnconfig.go`）、`docker-entrypoint.sh` | 可以，需要 OpenVPN 2.7，先开 issue 询问 |
| 镜像从源码编译，compose、CI 和 README 同步调整 | `f4270ee` | 否，只留在 fork |
| OpenVPN 升级到 2.7.10 | `81f2479` 的一部分 | 否，与响应式界面在同一个提交里，要提需先拆分 |

### 镜像为什么从源码编译

上游的 CI 先发布 release，再构建镜像去下载刚发布的程序，对上游是成立的。fork 沿用这种方式会下载到上游的程序，镜像里就没有 fork 的修改。

## 客户端固定 IP 和分组配置的传递

1. 用户认证成功后，ovgo 把内容写入数据目录：
   - 固定 IP：`.ovip-<用户名的 sha256>`
   - 分组配置：`.ovc-<用户名的 sha256>`
2. OpenVPN 触发 `client-connect` 时，`docker-entrypoint.sh` 读取当前用户的文件，写入客户端配置后删除。
3. 用户没有固定 IP 或分组配置时，ovgo 会删除该用户遗留的旧文件。

原先使用的 `.ovip` 和 `.ovc` 是全局文件。重协商会重新认证并写入文件，但不触发 `client-connect`，文件就会被下一个连接的用户读到。

升级后，数据目录里遗留的 `.ovip` 和 `.ovc` 不再使用，可以删除。

## 发布注意事项

- **ovgo 和 `docker-entrypoint.sh` 必须来自同一版本。** 两者靠上面的文件名约定配合，版本不一致时固定 IP 和分组配置会失效，而且没有报错。
- **裸机安装脚本尚未调整。** `scripts/openvpn-install.sh` 仍从上游下载 ovgo，却使用本仓库的 `docker-entrypoint.sh`，会出现上述版本不一致。修正前请用镜像部署，或自行编译并替换 `/usr/local/bin/ovgo`。
- **打 tag 会触发发布。** CI 会发布 release 并推送镜像，需要先在仓库里配置 `ACTION_TOKEN`、`DOCKERHUB_USERNAME` 和 `DOCKERHUB_TOKEN`。
- **构建镜像需要 BuildKit（buildx）**，旧版构建器不支持 `Dockerfile` 里的 `$BUILDPLATFORM`。
- **`openvpn=2.7.10-r0` 锁定到了修订号。** Alpine 更新该包后构建可能失败，届时修改 `build/Dockerfile` 里的版本。

### 在受限网络下构建

- **基础镜像：** 给 Docker 配置代理或镜像加速。使用加速地址时，建议核对 digest 与 Docker Hub 一致。
- **构建过程中的下载**（Go 依赖、apk、easy-rsa）：通过构建参数传入代理，参数不会保留在镜像里。

```bash
P=http://<容器能访问的代理地址>:<端口>
docker buildx build --load -f build/Dockerfile -t yyxx/ovgo:local --build-arg VERSION=local \
  --build-arg HTTP_PROXY=$P --build-arg HTTPS_PROXY=$P \
  --build-arg http_proxy=$P --build-arg https_proxy=$P .
```

colima 里访问本机代理的地址是 `192.168.5.2`。`Dockerfile` 用 `curl` 下载 easy-rsa，是因为 Alpine 自带的 BusyBox `wget` 不支持通过代理访问 HTTPS。

### compose 变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `OVGO_VERSION` | `local` | 镜像标签和程序版本号 |
| `OVGO_DATA_DIR` | `./data` | 宿主机数据目录 |
| `OVGO_CONTAINER_DATA_DIR` | `/data` | 容器内数据目录，**首次初始化后不要修改** |

`server.conf` 在首次初始化时写入了容器内的绝对路径（证书、ccd、状态日志等），之后再改 `OVGO_CONTAINER_DATA_DIR` 会使这些路径失效。

## 运行测试

程序启动时会在 `OVPN_DATA` 下创建配置文件，不设置该变量测试会直接 panic。

```bash
cd src
OVPN_DATA=$(mktemp -d) go test -count=1 ./...
```

## 向上游提 PR

每个 PR 只解决一个问题。已提交的 PR 都基于上游 `a80617c`：

| PR | 分支 |
| --- | --- |
| [#136](https://github.com/GavinTan/ovgo/pull/136) | `upstream-pr/isolate-client-files` |
| [#137](https://github.com/GavinTan/ovgo/pull/137) | `upstream-pr/account-group-selection` |

不要把 fork 的 `main` 合并到这些分支，否则无关修改会进入 PR（[#133](https://github.com/GavinTan/ovgo/pull/133) 因此关闭重拆）。

上游有更新、需要同步时：

```bash
git fetch upstream
git switch upstream-pr/isolate-client-files
git rebase upstream/main
(cd src && OVPN_DATA=$(mktemp -d) go test -count=1 ./...)
git push --force-with-lease origin upstream-pr/isolate-client-files
```

提其他修改时，用同样的方式新建分支：

```bash
git fetch upstream
git switch --no-track -c upstream-pr/<名称> upstream/main
git cherry-pick <提交>
git push -u origin upstream-pr/<名称>
```

然后在 GitHub 上创建 PR，目标选 `GavinTan/ovgo` 的 `main`。

## 同步上游

```bash
git fetch upstream
git switch main
git pull --ff-only
git switch -c sync/upstream-<日期>
git merge upstream/main
```

- 上游合并了 `upstream-pr/*` 后，同步时这些文件可能冲突，确认内容一致后保留一份即可。
- `build/Dockerfile` 冲突时，保留从源码编译的方式。

## 验收记录

2026-12-29 在本机 colima（linux/arm64）用 main 构建的镜像，配合真实的 OpenVPN 2.7.10 客户端验证：

- [x] 从源码构建镜像，OpenVPN 2.7.10 可以加载现有的 `server.conf`
- [x] 固定 IP 和分组路由正确，没有分组配置的用户收不到其他分组的路由
- [x] 用户 A 重协商后，用户 B、C 再连接，不会拿到 A 的固定 IP 和路由；重协商期间不断线
- [x] 清除分组配置后重连，旧配置不再生效
- [x] 三个用户同时连接 6 轮，没有串号
- [x] 密码错误和已禁用的用户会被拒绝
- [x] 管理页面：状态轮询、按钮、分组选中状态和防火墙表头

2026-12-30 在同一环境验证 UDP + TCP 双协议：

- [x] UDP 和 TCP 同时连接，UDP 不通时改用 TCP，单协议和双协议来回切换
- [x] 客户端 OpenVPN 2.4.12、2.5.6、2.7.10，以及 iOS 版 OpenVPN Connect 3.7.4
- [x] IPv6 连接、TCP 下的固定 IP、跨协议的登录数限制

尚未验证：

- [ ] amd64、armv6、armv7 镜像的完整构建（ovgo 本身已确认能交叉编译）
- [ ] Android 和桌面版 OpenVPN Connect 客户端
- [ ] 已有数据从旧版本升级
- [ ] LDAP 认证

测试重协商时，`reneg-sec` 要大于 60 秒的握手窗口（例如 80），否则客户端会以 `refusing premature incoming renegotiation request` 拒绝。
