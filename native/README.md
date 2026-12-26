# Smarticky Notes 原生客户端

本目录是独立 Go module，使用 NSGo 和 SQLite。服务端仍使用根目录的 Go module，不需要安装 NSGo。桌面采用双栏，手机采用列表和编辑器分屏切换。均可完全离线新建、编辑和搜索笔记，正文按 Markdown 原文保存。

## 同步边界

- 首次启动不联网。点击「同步」，填写 **HTTPS** 服务地址和 Smarticky 账号，确认后绑定此本地库。仅 `127.0.0.1` 和 `[::1]` 允许 HTTP。登录使用现有 JWT，不保存密码；系统密钥库不可用时，重启后需重新登录。
- 首次连接会上传本机笔记，并下载该账号的普通笔记。**本机 SQLite 未加密**，请启用设备锁和磁盘加密。暂停不会清空本地库或解除账号绑定。不要在公共设备登录。
- 应用运行时每 30 秒检查一次，也可立即同步。每次先比对账号和版本清单，再以每批最多 64 篇下载变更，逐篇上传本地编辑。不是系统后台常驻服务。
- 只同步普通笔记的标题和正文，不同步删除、附件文件、标签、目录或加密/密码保护的笔记。服务器删除或加锁不会远程擦除已有本地副本。本地待发送内容和版本一起落盘，丢失回执会重发。版本冲突保留服务端版本和「保留本地副本」，需要手动合并。首次上传没有回执时，不要同时在服务器永久删除该笔记。
- 服务端需要 v0.12.0 或更新版本。iOS 暂不提供原生包，可直接使用现有移动 Web。

## 构建与测试

从仓库根目录运行，使用 `native/go.mod` 指定的 Go 版本（目前为 1.27.5）、Bash、Python 3 和 GoReleaser v2。`TestLiveSync` 只启动临时服务和两个临时库，不使用已有账号。

```bash
(cd native && go install "github.com/nsgo-dev/nsgo/cmd/nsgo@$(go list -m -f '{{.Version}}' github.com/nsgo-dev/nsgo)")
export PATH="$(go env GOPATH)/bin:$PATH"
mkdir -p dist
go build -o dist/test-server ./cmd/server
(cd native && SMARTICKY_TEST_BINARY="$PWD/../dist/test-server" go test -count=1 -v ./... && go vet ./...)

scripts/client-package.sh linux_x64        # .deb，依赖 GTK 4
scripts/client-package.sh windows_x64      # 安装版 Setup.exe，非改名的便携程序
scripts/client-package.sh macos_universal  # 需在 macOS 使用 hdiutil，含 Intel 和 Apple Silicon
scripts/client-package.sh android_arm64    # 无签名配置时只生成 preview
mise exec -- goreleaser check
mise exec -- goreleaser release --clean --snapshot  # 仅演练服务端六种归档，不发布
```

正式产物置于 `release-assets/`。桌面默认 Windows 未签名、macOS 为本地签名未公证，系统可能提示未知开发者。Android 正式包需设置绝对路径 `ANDROID_KEYSTORE`（JKS 或 PKCS#12）和 `NSGO_KEYSTORE_PASSWORD`，可选 `ANDROID_KEY_ALIAS`、`NSGO_KEY_PASSWORD`。保管好签名密钥，后续更新需要同一密钥。无密钥时生成独立包名 `com.smarticky.notes.preview`，输出到 `native/dist/preview/`，不会作为正式应用更新。

## GitHub Actions

1. 修改 `native/nsgo.yaml` 的 `version` 和递增的 `build_number`，同步更新 Web 版本并提交 `npm run build` 生成的静态资源。
2. 在 Release 工作流选择非 main 开发分支手动运行，测试前后端、真实双库同步、ARMv7 搜索和四个客户端目标，仅生成 Actions artifacts。DEB 需要 GTK 4.14 或更新版本。DMG 在 macOS runner 制作并挂载验证签名和双架构。Android 预览件单独保留 7 天。
3. 发布 Android 前由维护者配置 Actions secrets：`ANDROID_KEYSTORE_BASE64`（keystore 文件的 Base64）、`ANDROID_KEYSTORE_PASSWORD`，按需配置 `ANDROID_KEY_ALIAS` 和 `ANDROID_KEY_PASSWORD`。不要提交密钥。手动运行 main 和推送版本标签都需要正式密钥，缺失时停止构建。流水线用 Android SDK 的 `apksigner` 验证签名和证书 SHA-256，用 `aapt` 检查包名。独立分发的 fork 需要改用自己的证书指纹和应用 ID。
4. 推送与 manifest 一致的 `vX.Y.Z` 标签。通过测试后 GoReleaser 将六种服务端归档、客户端安装包和两份 SHA-256 清单上传为 GitHub Release **草稿**。检查安装与升级后再公开。注意：原有 Docker 工作流也会在标签推送时发布镜像，不等待草稿公开。
