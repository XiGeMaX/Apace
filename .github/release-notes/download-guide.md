## 下载地址

### Windows

- x64：[桌面版](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_windows_amd64.exe)
- ARM64：[桌面版](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_windows_arm64.exe)
- x86：[桌面版](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_windows_386.exe)

### macOS

- [Intel DMG](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_darwin_amd64.dmg) | [Apple Silicon DMG](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_darwin_arm64.dmg)

macOS 应用使用 ad-hoc 临时签名，下载版首次打开可能需要在“系统设置 → 隐私与安全性”中手动放行。

### Linux

#### DEB 包（Debian / Ubuntu，使用 `sudo apt install ./路径` 安装）

- [x64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_amd64.deb) | [ARM64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_arm64.deb)

#### RPM 包（Fedora / RHEL / openSUSE，使用 `sudo dnf install ./路径` 或 `sudo zypper install ./路径` 安装）

- [x64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_amd64.rpm) | [ARM64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_arm64.rpm)

#### AppImage 与可执行文件

- [x64 AppImage](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_amd64.AppImage) | [x64 可执行文件](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_amd64)
- [ARM64 AppImage](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_arm64.AppImage) | [ARM64 可执行文件](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{VERSION}}_linux_arm64)

### 无头客户端（apace-web）

适合服务器、NAS 或没有桌面环境的主机；解压后运行，浏览器访问 `http://127.0.0.1:8080/`。

- Linux：[x64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace-web_{{VERSION}}_linux_amd64.tar.gz) | [ARM64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace-web_{{VERSION}}_linux_arm64.tar.gz)
- macOS：[Intel](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace-web_{{VERSION}}_darwin_amd64.tar.gz) | [Apple Silicon](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace-web_{{VERSION}}_darwin_arm64.tar.gz)
- Windows：[x64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace-web_{{VERSION}}_windows_amd64.tar.gz) | [ARM64](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace-web_{{VERSION}}_windows_arm64.tar.gz) | [x86](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace-web_{{VERSION}}_windows_386.tar.gz)

### 飞牛 fnOS

- [fnOS all FPK](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{FNOS_VERSION}}_fnos_all.fpk) | [SHA-256](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/apace_{{FNOS_VERSION}}_fnos_all.fpk.sha256)

FPK 同时支持 x86_64 与 ARM64，通过飞牛统一网关访问（入口 `/app/apace`），不额外开放 TCP Web 端口。

### Docker

```bash
docker pull {{GHCR_IMAGE}}:{{VERSION}}
docker pull {{DOCKERHUB_IMAGE}}:{{VERSION}}
```

### 校验

全部文件的 SHA-256 汇总在 [SHA256SUMS](https://github.com/{{REPOSITORY}}/releases/download/{{TAG}}/SHA256SUMS)。
