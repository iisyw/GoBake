package builder

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// VersionTarget 表示探测到的可注入版本号的包级字符串变量
type VersionTarget struct {
	PackagePath string
	VarName     string
	DefaultVal  string
	FilePath    string
	Score       int
}

// Symbol 返回可用于 -ldflags -X 的完整符号路径
func (t VersionTarget) Symbol() string {
	return t.PackagePath + "." + t.VarName
}

var skipScanDirs = map[string]bool{
	".git":         true,
	"vendor":       true,
	"node_modules": true,
	"build":        true,
	"dist":         true,
	"public":       true,
	"web":          true,
}

// DetectVersionTargets 扫描项目目录，自动探测适合 -ldflags -X 注入的包级 Version 字符串变量
func DetectVersionTargets(projectDir string) ([]VersionTarget, error) {
	moduleName, err := readModuleName(filepath.Join(projectDir, "go.mod"))
	if err != nil {
		return nil, err
	}

	var targets []VersionTarget
	fset := token.NewFileSet()

	walkErr := filepath.WalkDir(projectDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != projectDir && (strings.HasPrefix(name, ".") || skipScanDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}

		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}

		file, parseErr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if parseErr != nil {
			return nil
		}

		relDir, relErr := filepath.Rel(projectDir, filepath.Dir(path))
		if relErr != nil {
			return nil
		}

		pkgPath := resolveImportPath(moduleName, file.Name.Name, relDir)
		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.VAR {
				continue
			}

			for _, spec := range genDecl.Specs {
				valSpec, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}

				for i, ident := range valSpec.Names {
					if ident.Name != "Version" {
						continue
					}

					defaultVal, isStr := extractStringVarInfo(valSpec, i)
					if !isStr {
						continue
					}

					commentText := collectCommentText(genDecl.Doc, valSpec.Doc, valSpec.Comment)
					score := scoreVersionTarget(defaultVal, commentText, relDir)

					targets = append(targets, VersionTarget{
						PackagePath: pkgPath,
						VarName:     ident.Name,
						DefaultVal:  defaultVal,
						FilePath:    path,
						Score:       score,
					})
				}
			}
		}

		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}

	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Score != targets[j].Score {
			return targets[i].Score > targets[j].Score
		}
		return targets[i].Symbol() < targets[j].Symbol()
	})

	return targets, nil
}

// GenerateBuildVersion 生成 vYYYYMMDDHHMM-<git_short_hash> 格式的编译版本号
func GenerateBuildVersion(projectDir string) string {
	timestamp := time.Now().Format("200601021504")
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	cmd.Dir = projectDir
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err == nil {
		if hash := strings.TrimSpace(out.String()); hash != "" {
			return fmt.Sprintf("v%s-%s", timestamp, hash)
		}
	}
	return "v" + timestamp
}

func readModuleName(goModPath string) (string, error) {
	f, err := os.Open(goModPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "module ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				return strings.Trim(fields[1], `"`), nil
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("module directive not found in %s", goModPath)
}

func resolveImportPath(moduleName, pkgName, relDir string) string {
	slashDir := filepath.ToSlash(relDir)
	if slashDir == "." || slashDir == "" {
		if pkgName == "main" {
			return "main"
		}
		return moduleName
	}
	return moduleName + "/" + slashDir
}

func extractStringVarInfo(spec *ast.ValueSpec, idx int) (string, bool) {
	isStringType := false
	if spec.Type != nil {
		if typeIdent, ok := spec.Type.(*ast.Ident); ok && typeIdent.Name == "string" {
			isStringType = true
		} else {
			return "", false
		}
	}

	if idx < len(spec.Values) {
		if lit, ok := spec.Values[idx].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			val, err := strconv.Unquote(lit.Value)
			if err != nil {
				return strings.Trim(lit.Value, `"`), true
			}
			return val, true
		}
		if !isStringType {
			return "", false
		}
	}

	return "", isStringType
}

func collectCommentText(groups ...*ast.CommentGroup) string {
	var parts []string
	for _, g := range groups {
		if g != nil {
			parts = append(parts, g.Text())
		}
	}
	return strings.ToLower(strings.Join(parts, " "))
}

func scoreVersionTarget(defaultVal, commentText, relDir string) int {
	score := 0
	if strings.Contains(commentText, "ldflags") {
		score += 10
	}
	switch strings.ToLower(strings.TrimSpace(defaultVal)) {
	case "v-dev", "dev", "v0.0.0", "unknown", "":
		score += 5
	}
	slashDir := filepath.ToSlash(relDir)
	if slashDir == "." || strings.HasPrefix(slashDir, "internal/") || strings.HasPrefix(slashDir, "cmd/") {
		score++
	}
	return score
}
