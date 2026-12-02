package builder

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gobake/internal/display"
)

// IsCGORequired checks if the project in the given path requires CGO.
// It does this by checking for `import "C"` in any non-standard dependency.
func IsCGORequired(path string) (bool, error) {
	// This command lists all dependencies, and for each non-standard package,
	// it checks if "C" is in its imports. If so, it prints "T".
	cmd := exec.Command("go", "list", "-f", `{{if not .Standard}}{{range .Imports}}{{if eq . "C"}}T{{end}}{{end}}{{end}}`, "-deps", "./...")
	cmd.Dir = path
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return false, fmt.Errorf("failed to check for CGO requirement: %v", err)
	}
	// If there is any output, it means `import "C"` was found in a non-standard package.
	return strings.TrimSpace(out.String()) != "", nil
}

// Platform 定义目标平台
type Platform struct {
	OS   string
	Arch string
}

// BuildConfig 构建配置
type BuildConfig struct {
	OutputDir         string
	CGOEnabled        bool
	Platforms         []Platform
	PackageName       string
	BuildAllPlatforms bool
	GoCommand         string // 存储用户选择的go命令，如go、go120、go123等
	Version           string // 自动生成或指定的版本号
	VersionSymbol     string // 自动探测或指定的 -X 变量路径
}

// BuildResult 表示单个平台的构建结果
type BuildResult struct {
	Platform   Platform
	OutputPath string
	Size       int64
	Duration   time.Duration
	Error      error
}

// BuildSummary 汇总整个构建过程
type BuildSummary struct {
	Results       []BuildResult
	StartedAt     time.Time
	TotalDuration time.Duration
}

// SuccessCount 返回成功的平台数量
func (s BuildSummary) SuccessCount() int {
	count := 0
	for _, result := range s.Results {
		if result.Error == nil {
			count++
		}
	}
	return count
}

// FailureCount 返回失败的平台数量
func (s BuildSummary) FailureCount() int {
	return len(s.Results) - s.SuccessCount()
}

// HasFailures 判断是否存在失败项
func (s BuildSummary) HasFailures() bool {
	return s.FailureCount() > 0
}

// 支持的平台列表
var SupportedPlatforms = []Platform{
	{OS: "windows", Arch: "amd64"},
	{OS: "windows", Arch: "arm64"},
	{OS: "linux", Arch: "amd64"},
	{OS: "linux", Arch: "arm64"},
	{OS: "darwin", Arch: "amd64"},
	{OS: "darwin", Arch: "arm64"},
}

// 获取Go环境变量
func getGoEnv(name string) string {
	cmd := exec.Command("go", "env", name)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		// 如果命令执行失败，返回默认值
		return ""
	}
	return strings.TrimSpace(out.String())
}

// Builder 构建器
type Builder struct {
	config      BuildConfig
	originalEnv map[string]string
}

// NewBuilder 创建新的构建器实例
func NewBuilder(config BuildConfig) *Builder {
	if config.VersionSymbol == "" && config.Version == "" {
		if targets, err := DetectVersionTargets("."); err == nil && len(targets) > 0 {
			config.VersionSymbol = targets[0].Symbol()
			config.Version = GenerateBuildVersion(".")
		}
	}

	return &Builder{
		config: config,
		originalEnv: map[string]string{
			"GOOS":        getGoEnv("GOOS"),
			"GOARCH":      getGoEnv("GOARCH"),
			"CGO_ENABLED": getGoEnv("CGO_ENABLED"),
		},
	}
}

func (b *Builder) buildLDFlags() string {
	if b.config.VersionSymbol != "" && b.config.Version != "" {
		return fmt.Sprintf("-w -s -X '%s=%s'", b.config.VersionSymbol, b.config.Version)
	}
	return "-w -s"
}

// Build 执行构建过程
func (b *Builder) Build() (BuildSummary, error) {
	summary := BuildSummary{
		StartedAt: time.Now(),
	}

	// 创建输出目录
	display.PrintInfo("创建输出目录: %s", b.config.OutputDir)
	if err := os.MkdirAll(b.config.OutputDir, 0755); err != nil {
		return summary, fmt.Errorf("创建输出目录失败: %v", err)
	}

	if b.config.VersionSymbol != "" && b.config.Version != "" {
		display.PrintSuccess(fmt.Sprintf("自动注入版本号: %s (%s)", b.config.Version, b.config.VersionSymbol))
	}

	// 如果选择构建所有平台
	if b.config.BuildAllPlatforms {
		b.config.Platforms = SupportedPlatforms
		display.PrintInfo("使用所有支持的平台进行构建")
	}

	// 对每个目标平台执行构建
	display.PrintHeader(fmt.Sprintf("准备构建 %d 个目标平台", len(b.config.Platforms)))
	for _, platform := range b.config.Platforms {
		summary.Results = append(summary.Results, b.buildForPlatform(platform))
	}

	// 恢复原始环境
	if err := b.restoreEnv(); err != nil {
		summary.TotalDuration = time.Since(summary.StartedAt)
		return summary, err
	}

	summary.TotalDuration = time.Since(summary.StartedAt)

	if summary.HasFailures() {
		return summary, fmt.Errorf("构建完成，共 %d 个成功，%d 个失败", summary.SuccessCount(), summary.FailureCount())
	}

	return summary, nil
}

// buildForPlatform 为特定平台执行构建
func (b *Builder) buildForPlatform(platform Platform) BuildResult {
	startedAt := time.Now()
	display.PrintSubSection(fmt.Sprintf("构建 %s %s 版本", platform.OS, platform.Arch))

	// 设置环境变量
	if err := os.Setenv("GOOS", platform.OS); err != nil {
		return BuildResult{
			Platform: platform,
			Duration: time.Since(startedAt),
			Error:    fmt.Errorf("设置 GOOS 失败: %v", err),
		}
	}
	if err := os.Setenv("GOARCH", platform.Arch); err != nil {
		return BuildResult{
			Platform: platform,
			Duration: time.Since(startedAt),
			Error:    fmt.Errorf("设置 GOARCH 失败: %v", err),
		}
	}
	cgoValue := "0"
	if b.config.CGOEnabled {
		cgoValue = "1"
	}
	if err := os.Setenv("CGO_ENABLED", cgoValue); err != nil {
		return BuildResult{
			Platform: platform,
			Duration: time.Since(startedAt),
			Error:    fmt.Errorf("设置 CGO_ENABLED 失败: %v", err),
		}
	}

	// 确认环境变量已正确设置
	currentGOOS := getGoEnv("GOOS")
	currentGOARCH := getGoEnv("GOARCH")
	currentCGO := getGoEnv("CGO_ENABLED")

	// 输出当前构建环境
	display.PrintHeader("构建环境配置:")
	display.PrintFieldValue("GOOS", currentGOOS)
	display.PrintFieldValue("GOARCH", currentGOARCH)
	display.PrintFieldValue("CGO_ENABLED", currentCGO)
	display.PrintFieldValue("GO命令", b.config.GoCommand)
	display.PrintSubDivider()

	// 构建输出文件名
	outputName := fmt.Sprintf("%s_%s_%s", b.config.PackageName, platform.OS, platform.Arch)
	if platform.OS == "windows" {
		outputName += ".exe"
	}
	outputPath := filepath.Join(b.config.OutputDir, outputName)

	// 执行构建命令
	ldflags := b.buildLDFlags()
	cmdStr := fmt.Sprintf("%s build -ldflags %q -o %q", b.config.GoCommand, ldflags, outputPath)
	display.PrintCommand(cmdStr)
	cmd := exec.Command(b.config.GoCommand, "build", "-ldflags", ldflags, "-o", outputPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		display.PrintError(fmt.Sprintf("构建失败: %v", err))
		return BuildResult{
			Platform:   platform,
			OutputPath: outputPath,
			Duration:   time.Since(startedAt),
			Error:      fmt.Errorf("构建失败: %v", err),
		}
	}

	var size int64
	if fileInfo, err := os.Stat(outputPath); err == nil {
		size = fileInfo.Size()
	}

	display.PrintSuccess(fmt.Sprintf("%s/%s 构建完成: %s", platform.OS, platform.Arch, outputPath))
	return BuildResult{
		Platform:   platform,
		OutputPath: outputPath,
		Size:       size,
		Duration:   time.Since(startedAt),
	}
}

// restoreEnv 恢复原始环境变量
func (b *Builder) restoreEnv() error {
	display.PrintSubSection("恢复环境变量")

	for key, value := range b.originalEnv {
		display.PrintInfo("恢复 %s = %s", key, value)
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("恢复环境变量 %s 失败: %v", key, err)
		}
	}

	// 验证环境已恢复
	currentGOOS := getGoEnv("GOOS")
	currentGOARCH := getGoEnv("GOARCH")
	currentCGO := getGoEnv("CGO_ENABLED")

	// 输出恢复后的环境
	display.PrintHeader("环境已恢复:")
	display.PrintFieldValue("GOOS", currentGOOS)
	display.PrintFieldValue("GOARCH", currentGOARCH)
	display.PrintFieldValue("CGO_ENABLED", currentCGO)

	return nil
}
