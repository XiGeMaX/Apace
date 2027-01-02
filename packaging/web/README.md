# Apace 无头客户端

`apace-web` 在服务器、NAS 或其他没有桌面环境的主机上提供完整的 Web 控制台、
REST API 和 MCP 接口。它不会打开原生窗口，也不依赖系统浏览器组件。

## 启动

Linux 与 macOS：

```bash
./apace-web
```

Windows：

```powershell
.\apace-web.exe
```

默认只监听 `127.0.0.1:8080`。启动后用浏览器打开
<http://127.0.0.1:8080/>。程序拒绝以 root（Windows 上为管理员）身份运行。

## 配置

| 环境变量 | 说明 |
| --- | --- |
| `APACE_WEB_LISTEN` | Web 控制台监听地址，默认 `127.0.0.1:8080` |
| `APACE_DATA_DIR` | 数据目录；未设置时使用当前用户的系统应用数据目录 |
| `APACE_API_TOKEN` | 固定 REST API Token，优先于数据目录中的 Token 文件 |
| `APACE_MCP_TOKEN` | 固定 MCP Token，优先于数据目录中的 Token 文件 |

停止监听或修改监听地址前，请确认仍可通过其他方式管理 Apace。Web 控制台没有登录；
默认回环监听之外的部署必须自行配置防火墙和认证反向代理。

## 数据

SQLite 数据库、日志、Token、Webhook 密钥、静态站点和 Cloudflare 核心均保存在数据
目录中。迁移或备份前先停止 Apace 进程，再复制整个数据目录。

## 版本与许可

运行 `./apace-web --version`（Windows 为 `.\apace-web.exe --version`）可查看版本、
提交号和构建时间；发布版本也记录在 `VERSION` 中。

本程序按 GNU General Public License v3.0 only 发布，完整条款见同目录的
`LICENSE`。源代码与问题反馈：<https://github.com/xigemax/apace>。
