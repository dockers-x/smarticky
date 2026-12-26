# Smarticky Notes

Smarticky Notes 是一个自托管便签和轻量知识库，适合把零散想法、会议记录、代码片段、流程图、白板草图和待办整理在一个地方。它的界面参考锤子便签的纸张感，但功能更偏向长期使用：能写、能找、能备份，也能和外部笔记工具、AI 工具连接。

## 原生客户端与移动端

在 Web 设置中打开「客户端下载」，或到 [Releases](https://github.com/dockers-x/smarticky/releases/latest) 找 `smarticky-client-` 开头的安装包。Linux x64 提供 DEB、Windows x64 提供 Setup.exe、macOS 提供通用 DMG；Android ARM64 提供[签名 APK](https://github.com/dockers-x/smarticky/releases/latest/download/smarticky-client-android-arm64.apk)，iOS 继续使用移动 Web。服务端压缩包不是桌面客户端。

原生客户端无需注册即可在本机写作和搜索。连接自己的 HTTPS 服务器后，自动双向同步普通笔记的标题和正文，冲突保留本机副本。目前不会同步删除、受保护笔记和附件文件，本机数据库未加密。详见[同步范围、安装包构建及发布](native/README.md)。

## 它能解决什么问题

很多笔记软件要么太重，要么只适合纯文本。Smarticky Notes 更适合这些场景：

- 临时想法很多，需要快速写下来，并且之后还能按标题、内容、颜色、标签或文件夹找回。
- 会议纪要、方案草稿、学习笔记里经常混合 Markdown、代码块、数学公式和图表。
- 笔记越写越多，希望用索引、标签、文件夹、反向链接和关系图谱把相关内容串起来。
- 想把流程图、时序图、draw.io 图、白板草图和文字笔记放在一起，而不是分散在几个工具里。
- 不想把私人笔记托管到第三方服务，希望数据留在自己的服务器、NAS 或 LazyCat 环境里。
- 已经在用 Evernote、Notion、Joplin 或思源笔记，希望能逐步迁移或把关键笔记同步到 Smarticky。
- 想让 AI 客户端通过 MCP 读取、搜索或创建自己的笔记，但又需要按用户和权限隔离。

## 主要功能

### 写作和整理

- 顶栏的四个图标可切换工作模式。用 Tab 聚焦模式图标，再按左右方向键即可切换。四种模式共用当前笔记、搜索和筛选，浏览器会记住上次使用的模式。
  - **经典分栏**按日期浏览笔记，新建后直接进入专注写作。
  - **Google Keep 便签墙**可直接写速记，按 Ctrl+Enter 或 ⌘+Enter 存为便签。用调色板改纸色，点星标把便签移到收藏区。
  - **Notion 页面**按名称、笔记本或最近编辑时间排序，点开页面即可写作。富文本编辑器的「+」菜单可以将当前内容块转为标题、列表或引用。
  - **OneNote 笔记本**把顶层文件夹作为笔记本，子文件夹作为分区。选择分区后点「新建页面」，笔记会归入当前分区。
- 新建笔记后光标落在正文。在经典分栏的专注写作中，桌面使用居中纸面，手机使用整屏，按 Esc 或点返回会先保存草稿，再回到列表里的这篇笔记。
- 创建、编辑、收藏、删除和恢复便签，误删内容可以先进入废纸篓。
- 支持文件夹、标签、颜色和排序，适合把工作、学习、灵感、项目资料分开管理。
- 支持全文搜索。标题和正文摘要会标出输入的搜索词，结果列表支持方向键浏览。
- 顶栏「快速打开」支持按标题找笔记、查看当前浏览器最近打开的笔记，以及新建、切换模式和主题等操作。按 `Ctrl+K` 或 `⌘K` 打开，再用方向键和 Enter 选择。
- 日历可打开所选日期的日记，快速打开可直接进入今日日记。每天对应一篇日记，初次创建位于未归档笔记，也可以移动到任意笔记本。
- 自动保存编辑内容，减少忘记保存导致的丢失。
- 支持明亮和深色主题，中英文界面会根据浏览器语言自动选择，也可以手动切换。
- 保留暖纸与衬线正文的阅读体验，桌面支持高效分栏，手机在笔记列表与编辑器之间单页切换。
- 编辑状态明确区分待保存、保存中与失败，失败后可以重试，当前页面内保留尚未成功保存的草稿。
- 控件适配触控、安全区和软键盘，弹窗支持键盘焦点管理及 Escape 关闭，并尊重减少动态效果偏好。

### 索引和笔记关系

- 索引页会把全部便签、文件夹、标签、保护状态和笔记关系放进同一张图谱，方便从一个主题跳到相关内容。
- 在正文里使用 `[[笔记标题]]` 建立笔记内链，也可以用 `[[目标笔记|显示文字]]` 写更自然的引用文本。
- 自动维护出链、反向链接和未解析链接，适合把项目记录、资料来源、会议纪要和后续行动串起来。
- 索引图谱默认排除废纸篓内容，受保护笔记只展示必要元数据，不暴露正文。

### Markdown 编辑体验

- 使用 Markdown 编辑器记录结构化内容，支持标题、列表、表格、链接、图片、代码块和数学公式。
- 编辑器的「更多操作」里可打开「文档大纲」，选择标题后回到对应段落继续编辑。富文本和 Markdown 源码都支持。
- 代码块支持常见编程语言语法高亮，也支持 Mermaid、drawio 和 Excalidraw 白板引用。
- 支持代码组，适合在一条笔记里同时展示 npm、pnpm、yarn 等不同命令。
- 可以把单条便签导出为 Markdown 文件，方便归档或迁移。

### 笔记工具插件

在普通笔记的编辑器中打开「更多 → 笔记工具」。内置的「提取未完成待办」会跳过已完成项和围栏代码块，结果可以复制。运行前会先保存当前草稿。

管理员可以把可信的 JavaScript 文件放到数据目录的 `plugins/` 下，重启服务后即可使用。例如将下列内容保存为 `plugins/headings.js`，工具列表中会出现 `headings`。

```js
export function run({ content }) {
  return content.split(/\r?\n/).filter(line => /^#{1,6}\s/.test(line)).join("\n");
}
```

服务端通过 MoeJS 在独立运行时调用 `run({ title, content })`，工具返回纯文本。每次执行只会收到当前登录用户所选的普通笔记，密码保护和加密笔记无法运行工具。运行时没有文件或网络接口，限时 1 秒。移除插件文件并重启即可卸载。 [MoeJS](https://github.com/MoeForge/moejs)

### 图表和白板

- Mermaid 图表可以直接写在代码块里，包括 flowchart、sequenceDiagram、classDiagram、erDiagram、gantt、mindmap 等类型。
- draw.io XML 可以直接放进 `drawio` 代码块，预览、分享图和浏览器生成图片时会渲染为图形。
- 内置 Excalidraw 白板，适合画草图、架构图、流程草稿和临时视觉说明。
- 便签可以生成 PNG 长图，适合分享会议纪要、清单或图文笔记。

### 隐私保护

- 单条便签可以设置访问密码，也可以启用加密模式。
- 加密模式使用浏览器端 AES-GCM 加密，密钥由密码通过 PBKDF2 派生，服务端只保存密文。
- 被保护的笔记会在列表、搜索、MCP 和图片生成等入口做正文隐藏，避免无意泄露。

### 导入、同步和备份

- 支持 Evernote ENEX 导入，可以预览笔记本、笔记数量、标签和资源数量后再确认导入。
- 设置里的“笔记互联”可以集中管理思源笔记、Notion 和 Joplin 账户，从远端目标导入笔记，也可以把当前便签推送回连接的服务。
- 支持 WebDAV 和 S3 兼容存储备份，备份配置在界面里管理。
- 支持手动备份、恢复和自动备份计划，恢复前会自动保留当前数据库副本。

### 多用户和 AI 接入

- 支持用户账户、头像、分享签名和管理员管理，适合家庭、小团队或个人多设备使用。
- 每个用户可以创建自己的 MCP Token，AI 客户端通过 `/mcp` 访问时只看到当前用户有权限访问的笔记。
- MCP 支持查询、搜索、读取、创建笔记，也支持生成笔记长图。受保护笔记不会通过 MCP 返回正文。
- LazyCat LPK 内置 MCP provider 配置，便于在 LazyCat/LightOS 环境里委托访问。

## 图表代码块示例

Mermaid 支持标准 `mermaid` 围栏，也可以直接使用具体类型。选择具体类型时，可以只写主体内容，应用会补齐 Mermaid 类型声明。

````markdown
```flowchart
A->B
B->C
```

```sequenceDiagram
Alice->>Bob: Hello
Bob-->>Alice: Hi
```
````

draw.io 文件通常就是 XML，可以把内容粘到 `drawio` 代码块里。

````markdown
```drawio
<mxfile>
  <diagram name="Page-1">
    <mxGraphModel>
      <root>
        <mxCell id="0"/>
        <mxCell id="1" parent="0"/>
        <mxCell id="2" value="Hello" style="rounded=1;whiteSpace=wrap;html=1;" vertex="1" parent="1">
          <mxGeometry x="80" y="80" width="120" height="60" as="geometry"/>
        </mxCell>
      </root>
    </mxGraphModel>
  </diagram>
</mxfile>
```
````

## 技术栈

Smarticky Notes 后端使用 Go、Echo、Ent 和 SQLite，适合单机部署和容器化运行；前端使用 Svelte 构建应用界面，编辑器基于 Milkdown 和 CodeMirror，并集成 Mermaid、drawio 渲染、Excalidraw 白板、KaTeX 公式和浏览器端加密能力。项目提供 Docker 镜像构建、GitHub Release 二进制产物和 LazyCat MCP provider 配置。

## 快速开始

### Docker Compose

```bash
git clone <your-repo-url>
cd smarticky
docker-compose up -d
```

启动后访问：

```text
http://localhost:8080
```

### 二进制安装与升级

从 GitHub Releases 下载对应平台的压缩包。支持 Linux amd64、arm64、ARMv7，macOS Intel 和 Apple Silicon，以及 Windows amd64。停止旧进程后替换可执行文件，以原来的 `SMARTICKY_DATA_DIR` 启动即可。升级前请备份数据目录。 [下载正式版](https://github.com/dockers-x/smarticky/releases/latest)

### 本地运行

```bash
go mod download
go generate ./ent
go build -o smarticky ./cmd/server
./smarticky
```

## 常用配置

```bash
# 服务端口
PORT=8080

# 数据目录
SMARTICKY_DATA_DIR=./data

# 首次空库启动时创建管理员，已有用户后不会再次创建或覆盖
SMARTICKY_ADMIN_USERNAME=admin
SMARTICKY_ADMIN_PASSWORD=change-me-now
SMARTICKY_ADMIN_EMAIL=admin@example.com
SMARTICKY_ADMIN_NICKNAME=Owner

# LazyCat 环境下才开启，信任 X-HC-User-ID / X-HC-SOURCE 转发身份
SMARTICKY_TRUST_LAZYCAT_HEADERS=false

# 可选，后端生成分享图片时使用的字体
SMARTICKY_SHARE_FONT=/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc
```

WebDAV 和 S3 备份配置在应用设置里管理，不再通过环境变量配置。

## 常用快捷键

| 快捷键 | 作用 |
| --- | --- |
| `Ctrl+K` 或 `⌘K` | 快速打开笔记和操作 |
| `/` | 在输入框和编辑器以外的位置聚焦搜索 |
| `↓`、`↑` | 从搜索框进入结果，在结果间移动，从首条向上返回搜索框 |
| `Enter` | 在搜索框打开首条结果，在标题中进入正文 |
| `Ctrl/Cmd + S` | 立即保存当前笔记 |
| `Ctrl/Cmd + /` | 切换富文本与 Markdown 源码 |
| `Esc` | 关闭菜单或弹窗，清空当前搜索，或保存并离开专注写作 |

## 开发

```bash
# 后端测试
go test ./...

# 前端检查、测试和构建
cd web/app
npm run check
npm test
npm run build
```

## 贡献

欢迎提交 Issue 和 Pull Request。功能建议、导入兼容性问题、图表渲染问题和部署反馈都可以直接提。

## 许可

MIT License
