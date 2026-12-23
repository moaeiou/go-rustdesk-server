# Go RustDesk Server

使用 Go 重写的 RustDesk 服务端。

## ⬇️ 下载

从 [GitHub Releases](https://github.com/moaeiou/go-rustdesk-server/releases) 下载适合当前系统的预编译程序。

## ✨ 功能

本项目已停止维护，因为我找到了更好的替代方案：<https://github.com/pepedd864/open-remote>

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

只需下载可执行文件，放在可写目录中。Linux 和 macOS 用户首次运行前请添加执行权限。

```bash
chmod +x go-rustdesk-server
./go-rustdesk-server
```

程序内置了 [config.toml](config.toml) 的默认设置。没有外部配置时，密钥、设备数据和日志保存在可执行文件所在目录，不会自动写出配置文件。客户端填写 ID 服务器和启动时显示的公钥，中继服务器留空。按 `Ctrl+C` 停止服务。

### 自定义配置

程序依次查找 `run -c` 指定的文件、环境变量 `RUSTDESK_CONFIG` 指定的文件和当前工作目录下的 `config.toml`，只读取其中优先级最高的一个。显式指定的文件必须存在。配置中的相对路径以配置文件所在目录为准。

只需填写要修改的选项。例如，在 `config.toml` 中开启详细日志，其余选项沿用内置默认值。

```toml
[log]
log_level = "debug"
```

也可以指定其他路径。

```bash
./go-rustdesk-server run -c /path/to/config.toml
```

### 作为 systemd 服务运行

需事先将二进制文件上传到`/usr/bin/go-rustdesk-server`。

先在系统中创建专用用户和目录：

```bash
useradd -rs /sbin/nologin rustdesk
mkdir -p /etc/go-rustdesk-server /var/lib/rustdesk
chown rustdesk:rustdesk /var/lib/rustdesk
if [ ! -e /etc/go-rustdesk-server/config.toml ]; then
  cat > /etc/go-rustdesk-server/config.toml <<'EOF'
[base]
data_dir = "/var/lib/rustdesk"
[log]
log_path = "/var/lib/rustdesk/rdks.log"
EOF
fi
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
