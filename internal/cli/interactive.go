package cli

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"gobake/internal/builder"
	"gobake/internal/display"
)

type goCommandOption struct {
	Name    string
	Version string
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

// 打印当前环境信息
func printCurrentEnv() {
	display.PrintSection("当前系统环境")

	// 使用go env命令获取实际环境设置，而不是从环境变量读取
	goos := getGoEnv("GOOS")
	if goos == "" {
		goos = runtime.GOOS
	}

	goarch := getGoEnv("GOARCH")
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	cgoEnabled := getGoEnv("CGO_ENABLED")
	if cgoEnabled == "" {
		// Go默认值
		if runtime.GOOS == "windows" {
			cgoEnabled = "0"
		} else {
			cgoEnabled = "1"
		}
	}

	display.PrintFieldValue("GOOS", goos)
	display.PrintFieldValue("GOARCH", goarch)
	display.PrintFieldValue("CGO_ENABLED", cgoEnabled)
}

func runGoCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return "", fmt.Errorf("%v: %s", err, errMsg)
		}
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func detectGoVersion(name string) string {
	output, err := runGoCommand(name, "version")
	if err != nil || output == "" {
		return "版本信息获取失败"
	}
	return output
}

func isGoCommandName(name string) bool {
	if name == "go" || name == "go.exe" {
		return true
	}

	base := strings.TrimSuffix(name, ".exe")
	if !strings.HasPrefix(base, "go") || len(base) <= 2 {
		return false
	}

	for _, r := range base[2:] {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}

	return true
}

func discoverGoCommands() []goCommandOption {
	seen := make(map[string]bool)
	var options []goCommandOption

	addCommand := func(name string) {
		if seen[name] {
			return
		}
		if _, err := exec.LookPath(name); err != nil {
			return
		}
		seen[name] = true
		options = append(options, goCommandOption{
			Name:    name,
			Version: detectGoVersion(name),
		})
	}

	addCommand("go")

	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if isGoCommandName(name) {
				addCommand(strings.TrimSuffix(name, ".exe"))
			}
		}
	}

	sort.Slice(options, func(i, j int) bool {
		if options[i].Name == "go" {
			return true
		}
		if options[j].Name == "go" {
			return false
		}
		return options[i].Name < options[j].Name
	})

	return options
}

func validateStartup(currentDir string) error {
	goModPath := filepath.Join(currentDir, "go.mod")
	if _, err := os.Stat(goModPath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("当前目录不是 Go Module 项目，未找到 go.mod")
		}
		return fmt.Errorf("检查 go.mod 失败: %v", err)
	}

	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("未找到默认 Go 命令 'go'，请先安装 Go 或检查 PATH")
	}

	return nil
}

func validateBuildConfig(config builder.BuildConfig) error {
	if _, err := exec.LookPath(config.GoCommand); err != nil {
		return fmt.Errorf("未找到 Go 命令 %q，请检查 PATH 或重新选择", config.GoCommand)
	}

	if err := os.MkdirAll(config.OutputDir, 0755); err != nil {
		return fmt.Errorf("输出目录不可用: %v", err)
	}

	packageName, err := runGoCommand(config.GoCommand, "list", "-f", "{{.Name}}", ".")
	if err != nil {
		return fmt.Errorf("当前目录不是可直接构建的 Go 包: %v", err)
	}
	if packageName != "main" {
		return fmt.Errorf("当前目录包名为 %q，不是可直接构建的 main 包", packageName)
	}

	return nil
}

func printStartupChecks(currentDir string) error {
	display.PrintSubSection("启动检查")
	if err := validateStartup(currentDir); err != nil {
		display.PrintError(err.Error())
		return err
	}

	display.PrintSuccess("已检测到 go.mod")
	display.PrintSuccess("默认 Go 命令可用: go")
	return nil
}

func printPreBuildChecks(config builder.BuildConfig) error {
	display.PrintSubSection("构建前检查")
	if err := validateBuildConfig(config); err != nil {
		display.PrintError(err.Error())
		return err
	}

	display.PrintSuccess(fmt.Sprintf("Go 命令可用: %s", config.GoCommand))
	display.PrintSuccess(fmt.Sprintf("输出目录可用: %s", config.OutputDir))

	if config.CGOEnabled {
		for _, platform := range config.Platforms {
			if platform.OS != runtime.GOOS || platform.Arch != runtime.GOARCH {
				display.PrintWarning("已启用 CGO，跨平台构建可能需要额外的交叉编译工具链")
				break
			}
		}
	}

	return nil
}

func formatFileSize(size int64) string {
	if size <= 0 {
		return "-"
	}

	units := []string{"B", "KB", "MB", "GB"}
	value := float64(size)
	unitIndex := 0
	for value >= 1024 && unitIndex < len(units)-1 {
		value /= 1024
		unitIndex++
	}

	if unitIndex == 0 {
		return fmt.Sprintf("%d %s", size, units[unitIndex])
	}
	return fmt.Sprintf("%.2f %s", value, units[unitIndex])
}

func printBuildSummary(summary builder.BuildSummary) {
	display.PrintSection("构建结果总结")
	display.PrintFieldValue("总平台数", fmt.Sprintf("%d", len(summary.Results)))
	display.PrintFieldValue("成功数量", fmt.Sprintf("%d", summary.SuccessCount()))
	display.PrintFieldValue("失败数量", fmt.Sprintf("%d", summary.FailureCount()))
	display.PrintFieldValue("总耗时", summary.TotalDuration.String())

	for _, result := range summary.Results {
		display.PrintSubDivider()
		display.PrintHeader(fmt.Sprintf("%s/%s", result.Platform.OS, result.Platform.Arch))
		if result.Error != nil {
			display.PrintError(result.Error.Error())
			continue
		}
		display.PrintSuccess("构建成功")
		display.PrintFieldValue("产物路径", result.OutputPath)
		display.PrintFieldValue("文件大小", formatFileSize(result.Size))
		display.PrintFieldValue("耗时", result.Duration.String())
	}
}

// StartInteractiveBuild 启动交互式构建过程
func StartInteractiveBuild() error {
	// 获取当前目录名作为包名
	currentDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("获取当前目录失败: %v", err)
	}

	// 在开始时立即显示当前环境
	display.PrintSection("GoBake 多平台构建工具")
	display.PrintHighlight("版本: 1.0.0")

	if err := printStartupChecks(currentDir); err != nil {
		return err
	}

	printCurrentEnv()

	config := builder.BuildConfig{
		OutputDir: "./build",
		GoCommand: "go", // 默认使用标准的go命令
	}
	config.PackageName = filepath.Base(currentDir)

	display.PrintEmptyLine()
	display.PrintHeader("项目信息")
	display.PrintInfo("当前项目目录: %s", currentDir)
	display.PrintInfo("提取的包名: %s", config.PackageName)

	reader := bufio.NewReader(os.Stdin)

	// 1. 询问是否使用默认输出目录
	display.PrintSubSection("配置输出目录")
	display.PrintPrompt(fmt.Sprintf("是否使用默认输出目录? (当前: %s, Y/n): ", config.OutputDir))
	if answer, _ := reader.ReadString('\n'); strings.TrimSpace(strings.ToLower(answer)) == "n" {
		display.PrintInputPrompt("请输入自定义输出目录路径: ")
		if customDir, err := reader.ReadString('\n'); err == nil {
			config.OutputDir = strings.TrimSpace(customDir)
		}
	}
	display.PrintSuccess(fmt.Sprintf("输出目录设置为: %s", config.OutputDir))

	// 2. 询问是否启用 CGO
	display.PrintSubSection("配置CGO选项")
	display.PrintInfo("正在分析项目依赖以检测CGO需求...")
	cgoRequired, err := builder.IsCGORequired(".")
	if err != nil {
		display.PrintWarning(fmt.Sprintf("CGO检测失败: %v", err))
		// 在检测失败时，退回旧的逻辑
		cgoRequired = getGoEnv("CGO_ENABLED") == "1"
	}

	config.CGOEnabled = cgoRequired // 设置默认值

	var promptFormat, promptMessage string
	if cgoRequired {
		promptFormat = "Y/n"
		promptMessage = "检测到项目依赖需要 CGO，是否启用?"
	} else {
		promptFormat = "y/N"
		promptMessage = "未检测到项目依赖需要 CGO，是否启用?"
	}

	display.PrintPrompt(fmt.Sprintf("%s (%s): ", promptMessage, promptFormat))

	if answer, _ := reader.ReadString('\n'); strings.TrimSpace(answer) != "" {
		if strings.TrimSpace(strings.ToLower(answer)) == "y" {
			config.CGOEnabled = true
			display.PrintSuccess("CGO 已启用")
		} else if strings.TrimSpace(strings.ToLower(answer)) == "n" {
			config.CGOEnabled = false
			display.PrintSuccess("CGO 已禁用")
		} else {
			// 保持默认选项
			if config.CGOEnabled {
				display.PrintSuccess("CGO 已启用 (默认)")
			} else {
				display.PrintSuccess("CGO 已禁用 (默认)")
			}
		}
	} else {
		// 保持默认选项
		if config.CGOEnabled {
			display.PrintSuccess("CGO 已启用 (默认)")
		} else {
			display.PrintSuccess("CGO 已禁用 (默认)")
		}
	}

	// 3. 选择使用哪个Go命令
	display.PrintSubSection("配置Go命令")
	goCommands := discoverGoCommands()
	if len(goCommands) == 0 {
		return fmt.Errorf("未发现可用的 Go 命令")
	}

	display.PrintHeader("已发现的 Go 命令:")
	for index, option := range goCommands {
		display.PrintInfo("%d. %s (%s)", index+1, option.Name, option.Version)
	}
	display.PrintEmptyLine()
	display.PrintInputPrompt(fmt.Sprintf("请选择 Go 命令编号（回车选默认 %s，输序号，或直接输入命令名/路径）: ", goCommands[0].Name))
	selection, _ := reader.ReadString('\n')
	selection = strings.TrimSpace(selection)
	if selection != "" {
		var selectedIndex int
		if _, err := fmt.Sscanf(selection, "%d", &selectedIndex); err == nil && selectedIndex >= 1 && selectedIndex <= len(goCommands) {
			config.GoCommand = goCommands[selectedIndex-1].Name
		} else if _, err := exec.LookPath(selection); err == nil {
			// 直接输入的命令名/路径，可执行则使用
			config.GoCommand = selection
			display.PrintInfo("使用自定义 Go 命令: %s", selection)
		} else {
			display.PrintWarning("未找到该 Go 命令，将使用默认 Go 命令")
		}
	}
	display.PrintSuccess(fmt.Sprintf("Go命令设置为: %s", config.GoCommand))

	// 4. 选择目标平台
	display.PrintSubSection("选择目标平台")
	display.PrintHeader("可用平台:")
	display.PrintInfo("1. Windows AMD64")
	display.PrintInfo("2. Windows ARM64")
	display.PrintInfo("3. Linux AMD64")
	display.PrintInfo("4. Linux ARM64")
	display.PrintInfo("5. macOS AMD64")
	display.PrintInfo("6. macOS ARM64")
	display.PrintInfo("7. Windows AMD64 + Linux AMD64 (常用)")
	display.PrintInfo("8. 全部平台")
	display.PrintEmptyLine()
	display.PrintInputPrompt(fmt.Sprintf("请输入平台编号 (默认: 当前系统 %s/%s): ", runtime.GOOS, runtime.GOARCH))

	numbers, _ := reader.ReadString('\n')
	selections := strings.Fields(numbers)
	selectedPlatforms := make(map[builder.Platform]bool)

	if len(selections) == 0 {
		// 默认情况：使用当前系统平台
		defaultPlatform := builder.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
		// 确保默认平台是受支持的
		isSupported := false
		for _, p := range builder.SupportedPlatforms {
			if p == defaultPlatform {
				isSupported = true
				break
			}
		}
		if isSupported {
			selectedPlatforms[defaultPlatform] = true
			display.PrintInfo(fmt.Sprintf("未输入，使用默认平台: %s/%s", defaultPlatform.OS, defaultPlatform.Arch))
		} else {
			display.PrintWarning(fmt.Sprintf("当前系统平台 %s/%s 不在支持列表中，请手动选择。", defaultPlatform.OS, defaultPlatform.Arch))
		}
	} else {
		for _, num := range selections {
			switch num {
			case "1":
				selectedPlatforms[builder.Platform{OS: "windows", Arch: "amd64"}] = true
			case "2":
				selectedPlatforms[builder.Platform{OS: "windows", Arch: "arm64"}] = true
			case "3":
				selectedPlatforms[builder.Platform{OS: "linux", Arch: "amd64"}] = true
			case "4":
				selectedPlatforms[builder.Platform{OS: "linux", Arch: "arm64"}] = true
			case "5":
				selectedPlatforms[builder.Platform{OS: "darwin", Arch: "amd64"}] = true
			case "6":
				selectedPlatforms[builder.Platform{OS: "darwin", Arch: "arm64"}] = true
			case "7":
				selectedPlatforms[builder.Platform{OS: "windows", Arch: "amd64"}] = true
				selectedPlatforms[builder.Platform{OS: "linux", Arch: "amd64"}] = true
			case "8":
				config.BuildAllPlatforms = true
			default:
				display.PrintWarning(fmt.Sprintf("无效的平台编号: %s", num))
			}
		}
	}

	if config.BuildAllPlatforms {
		display.PrintSuccess("将构建所有支持的平台和架构")
	} else if len(selectedPlatforms) > 0 {
		var platforms []builder.Platform
		display.PrintEmptyLine()
		display.PrintHeader("已选择的平台:")
		// 按照支持列表的顺序添加，保证输出一致性
		for _, p := range builder.SupportedPlatforms {
			if selectedPlatforms[p] {
				platforms = append(platforms, p)
				display.PrintInfo(fmt.Sprintf("- %s %s", p.OS, p.Arch))
			}
		}
		config.Platforms = platforms
	} else {
		// 如果没有有效选择且不是构建全部，则提示并退出或采取默认行为
		display.PrintWarning("未选择任何有效平台，将不执行任何构建。")
		return nil // 或者可以设置一个默认值
	}

	if config.BuildAllPlatforms {
		config.Platforms = builder.SupportedPlatforms
	}

	if err := printPreBuildChecks(config); err != nil {
		return err
	}

	// 创建并执行构建器
	b := builder.NewBuilder(config)

	display.PrintSection("开始构建过程")
	summary, buildErr := b.Build()
	printBuildSummary(summary)
	if buildErr != nil {
		display.PrintError(buildErr.Error())
		return buildErr
	}

	display.PrintSection("构建完成")
	display.PrintSuccess("所有版本构建成功")
	display.PrintHighlight(fmt.Sprintf("文件已生成在 %s 目录中", config.OutputDir))

	display.PrintEmptyLine()
	display.PrintInfo("环境变量已恢复到原始状态")
	display.PrintInfo("感谢使用 GoBake 多平台构建工具")
	display.PrintDivider()

	return nil
}
