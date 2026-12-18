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

和rustdesk文档一致，默认需要空出下列端口。

```txt
tcp 21114-21119
udp 21116
```

### 直接运行

1. 下载发布包，进入包含可执行文件和 `config.toml` 的目录。

2. 为可执行文件添加执行权限（Windows 用户可跳过此步骤）：
```bash
chmod +x go-rustdesk-server
```

3. 使用配置文件启动服务：
```bash
./go-rustdesk-server run -c ./config.toml
```

按 `Ctrl+C` 可停止服务。

请根据实际网络环境修改 `config.toml` 中的监听地址和端口。

### 作为 systemd 服务运行

需事先将二进制文件上传到`/usr/bin/go-rustdesk-server`。

先在系统中创建专用用户和目录：

```bash
useradd -rs /sbin/nologin rustdesk
mkdir -p /etc/go-rustdesk-server
chown -R rustdesk:rustdesk /etc/go-rustdesk-server/
```

然后写入服务文件：

```bash
sudo cat <<'EOF' > /usr/lib/systemd/system/go-rustdesk-server.service
[Unit]
Description=Go RustDesk Server
Documentation=https://github.com/moaeiou/go-rustdesk-server
After=network.target

[Service]
Type=simple
User=rustdesk
WorkingDirectory=/var/lib/rustdesk
ExecStart=/usr/bin/go-rustdesk-server run -c /etc/go-rustdesk-server/config.toml
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF
chmod +x /usr/lib/systemd/system/go-rustdesk-server.service
```

重新加载 systemd，启用并立即启动服务：

```bash
systemctl daemon-reload
systemctl enable go-rustdesk-server
```

查看服务状态和日志：

```bash
systemctl status go-rustdesk-server
journalctl -u go-rustdesk-server -f
```

如果你需要自动运行，请将上面的start换成enable，执行一次即可。

## ⚖️ 许可证

本项目采用 [AGPL-v3-or-later](LICENSE) 许可证。

源代码仓库基于 MIT 许可证：<https://github.com/danbai225/go-rustdesk-server>。

本项目还包含 RustDesk Server；它采用和本项目相同的 GNU AGPL 第 3 版许可证。
