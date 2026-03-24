# GoBake

GoBake 是一个面向个人日常使用的 Go 多平台构建工具。它不依赖配置文件，也不要求记忆复杂命令，通过交互式问答完成输出目录、CGO、Go 命令和目标平台的选择，适合快速进行本地跨平台构建。

## 适合什么场景

- 想快速为 Go 项目构建 Windows、Linux、macOS 多个平台版本
- 不想每次手动设置 `GOOS`、`GOARCH`、`CGO_ENABLED`
- 机器上装了多个 Go 命令，希望运行时直接选择
- 更喜欢交互式流程，而不是脚本参数和长命令

## 功能特性

- **纯交互式构建**：直接运行工具，按提示完成选择
- **多平台构建**：支持 Windows、Linux、macOS 的 AMD64 和 ARM64
- **自动发现 Go 命令**：自动扫描 PATH 中可用的 `go`、`go123` 等命令并编号选择
- **CGO 检测与提示**：自动分析依赖是否需要 CGO，并在跨平台场景下给出提醒
- **启动检查与构建前检查**：提前发现 `go.mod`、Go 命令、输出目录和可构建入口的问题
- **构建结果总结**：统一展示成功/失败平台、产物路径、文件大小和耗时
- **自动环境管理**：构建后恢复 `GOOS`、`GOARCH`、`CGO_ENABLED`
- **友好的终端输出**：使用格式化输出展示当前环境和构建过程

## 安装

### 从源码构建

```bash
git clone https://github.com/iisyw/gobake.git
cd gobake

go build -o gobake
```

Windows 下可使用：

```bash
go build -o gobake.exe
```

## 使用方法

1. 进入要构建的 Go 项目目录
2. 运行 GoBake

```bash
path/to/gobake
```

3. 按照交互式提示完成选择：

- 输出目录
- 是否启用 CGO
- 使用哪个 Go 命令
- 要构建哪些目标平台

## 交互流程

GoBake 目前的流程如下：

1. 启动检查
2. 展示当前环境
3. 配置输出目录
4. 检测并确认 CGO
5. 自动发现可用 Go 命令并编号选择
6. 选择构建平台
7. 执行构建
8. 输出构建结果总结

## 构建详情

### 输出文件命名规则

构建产物命名格式为：`{packageName}_{os}_{arch}[.exe]`

例如：

- `myapp_windows_amd64.exe`
- `myapp_linux_amd64`
- `myapp_darwin_arm64`

### 构建优化

GoBake 默认使用：

```bash
-ldflags "-w -s"
```

用于减小可执行文件体积。

### 环境变量

GoBake 构建时会临时设置：

- `GOOS`
- `GOARCH`
- `CGO_ENABLED`

构建结束后会恢复原始环境值。

## 常见问题

### Q: 为什么我的 CGO 项目在跨平台构建时失败？

A: 启用 CGO 后，跨平台构建通常需要目标平台对应的 C 工具链。GoBake 会给出提醒，但不会自动安装这些工具链。

### Q: GoBake 支持哪些 Go 版本？

A: GoBake 本身使用 Go 1.21 构建，运行时会自动发现 PATH 中可用的 Go 命令。只要目标 Go 命令能正常执行构建，就可以在交互中选择使用。

### Q: 如何添加其他平台支持？

A: 可以修改 `internal/builder/builder.go` 中的 `SupportedPlatforms` 列表来增加新的 `GOOS/GOARCH` 组合。

### Q: 为什么要求当前目录是 `main` 包？

A: GoBake 当前面向“直接构建当前项目可执行文件”的场景，因此会检查当前目录是否是可直接构建的 `main` 包。

## 技术架构

- **CLI 模块**：处理交互流程、启动检查和构建前检查
- **Builder 模块**：执行构建逻辑、收集单个平台构建结果并汇总
- **Display 模块**：负责终端排版和格式化输出

## 许可证

本项目采用 MIT 许可证，详见 [LICENSE](LICENSE)。
