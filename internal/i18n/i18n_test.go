package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

func TestNormalizeAndFallback(t *testing.T) {
	t.Cleanup(func() { Set(string(LanguageZhCN)) })

	if got := Normalize("en-US"); got != LanguageEn {
		t.Fatalf("Normalize(en-US) = %q, want en", got)
	}
	if got := Normalize(""); got != LanguageZhCN {
		t.Fatalf("Normalize(empty) = %q, want zh-CN", got)
	}
	if got := Normalize("fr"); got != LanguageZhCN {
		t.Fatalf("Normalize(fr) = %q, want zh-CN fallback", got)
	}

	Set(string(LanguageZhCN))
	if got := T("未翻译文案"); got != "未翻译文案" {
		t.Fatalf("zh fallback = %q", got)
	}
	Set("en")
	if got := T("未翻译文案"); got != "未翻译文案" {
		t.Fatalf("en fallback = %q", got)
	}
}

func TestTranslationAndFormatting(t *testing.T) {
	t.Cleanup(func() { Set(string(LanguageZhCN)) })

	Set("en-US")
	if got := T("取消"); got != "Cancel" {
		t.Fatalf("T = %q, want Cancel", got)
	}
	if got := Tf("已导入 %d 份文件", 3); got != "3 files imported" {
		t.Fatalf("Tf = %q", got)
	}
	if !HasTranslation("取消") || HasTranslation("不存在") {
		t.Fatal("unexpected HasTranslation result")
	}
}

func TestEnglishCatalogQuality(t *testing.T) {
	verbPattern := regexp.MustCompile(`%(?:%|[-+# 0-9.*]*[a-zA-Z])`)
	for source, translated := range englishCatalog {
		if translated == "" {
			t.Errorf("empty translation for %q", source)
			continue
		}
		if containsHan(translated) {
			t.Errorf("translation still contains Chinese for %q: %q", source, translated)
		}
		if regexp.MustCompile(`ZXKEEP\d+XZ`).MatchString(translated) {
			t.Errorf("translation contains placeholder token for %q: %q", source, translated)
		}
		sourceVerbs := verbPattern.FindAllString(source, -1)
		translatedVerbs := verbPattern.FindAllString(translated, -1)
		if len(sourceVerbs) != len(translatedVerbs) {
			t.Errorf("format verb count mismatch for %q: %v != %v", source, sourceVerbs, translatedVerbs)
			continue
		}
		for i := range sourceVerbs {
			if sourceVerbs[i] != translatedVerbs[i] {
				t.Errorf("format verb order mismatch for %q: %v != %v", source, sourceVerbs, translatedVerbs)
				break
			}
		}
	}
}

func TestDynamicMessageKeysHaveTranslations(t *testing.T) {
	required := []string{
		"智能极速（默认）",
		"纯 Go 内置",
		"自定义命令",
		"检测到原始教材片段为二进制或乱码旧数据，已拦截精讲生成，请重新导入或使用 AI Agent/MinerU 重新解析原文件",
		"当前 MinerU 版本不支持 server 子命令",
		"未检测到本机 Node.js / npm 或 Bun 运行环境",
	}
	for _, source := range required {
		if !HasTranslation(source) {
			t.Errorf("missing dynamic translation for %q", source)
		}
	}
}

func TestAllLiteralCallSitesHaveTranslations(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "internal"))
	if err != nil {
		t.Fatalf("resolve internal root: %v", err)
	}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path == filepath.Join(root, "i18n") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || selector.X == nil {
				return true
			}
			ident, ok := selector.X.(*ast.Ident)
			if !ok || ident.Name != "i18n" || (selector.Sel.Name != "T" && selector.Sel.Name != "Tf") {
				return true
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			source, unquoteErr := strconv.Unquote(literal.Value)
			if unquoteErr != nil {
				t.Errorf("%s: invalid i18n literal %s: %v", fset.Position(call.Pos()), literal.Value, unquoteErr)
				return true
			}
			if !HasTranslation(source) {
				t.Errorf("%s: missing English translation for %q", fset.Position(call.Pos()), source)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("scan i18n call sites: %v", err)
	}
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
