# Go RustDesk Server

使用 Go 重写的 RustDesk 服务端。

## ⬇️ 下载

从 [GitHub Releases](https://github.com/moaeiou/go-rustdesk-server/releases) 下载适合当前系统的预编译程序。

## ✨ 功能

- 🩺 **专为消除原版 RustDesk Server 编译时带来的高血压而设计**
- 🚫 已完全移除 Docker 支持、`api_server` 和 WebUI
- ⚡ 纯粹、轻量，下载后即可运行
- 🥷 附带假的http服务器，监听在21114端口以防止客户端不断请求21114造成中间件产生错误日志

## 🚀 快速开始

### 直接运行

1. 下载并解压发布包，进入包含可执行文件和 `config.toml` 的目录。
2. 为可执行文件添加执行权限（Windows 用户可跳过此步骤）：

   ```bash
   chmod +x go-rustdesk-server
   ```

3. 使用配置文件启动服务：

   ```bash
   ./go-rustdesk-server run -c ./config.toml
   ```

按 `Ctrl+C` 可停止服务。请根据实际网络环境修改 `config.toml` 中的监听地址和端口。

### 作为 systemd 服务运行

以下步骤适用于使用 systemd 的 Linux 系统。先在系统中创建专用用户：

```bash
sudo useradd --system --home-dir /var/lib/rustdesk --create-home \
  --shell /usr/sbin/nologin rustdesk
```

在源码仓库根目录执行以下命令，安装程序、配置文件和 systemd 单元：

```bash
sudo install -m 0755 go-rustdesk-server /usr/local/bin/go-rustdesk-server
sudo install -d -m 0755 /etc/go-rustdesk-server
sudo install -m 0644 config.toml /etc/go-rustdesk-server/config.toml
sudo install -m 0644 daemon/systemd/go-rustdesk-server.service \
  /etc/systemd/system/go-rustdesk-server.service
```

重新加载 systemd，启用并立即启动服务：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now go-rustdesk-server
```

查看服务状态和日志：

```bash
sudo systemctl status go-rustdesk-server
sudo journalctl -u go-rustdesk-server -f
```

systemd 单元会以 `rustdesk` 用户运行，工作目录为 `/var/lib/rustdesk`，并从 `/etc/go-rustdesk-server/config.toml` 读取配置。修改配置后，请运行 `sudo systemctl restart go-rustdesk-server` 使其生效。

## ⚖️ 许可证

本项目采用 [AGPL-v3-or-later](LICENSE) 许可证。

源代码仓库基于 MIT 许可证：<https://github.com/danbai225/go-rustdesk-server>。

本项目还包含 RustDesk Server；它采用和本项目相同的 GNU AGPL 第 3 版许可证。
