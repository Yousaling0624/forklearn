package ui

import (
	"bytes"
	"context"
	"io"

	"github.com/a-h/templ"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var mdRenderer = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
)

// RenderMarkdownHTML converts Markdown text to an HTML string using goldmark.
func RenderMarkdownHTML(src string) string {
	var buf bytes.Buffer
	if err := mdRenderer.Convert([]byte(src), &buf); err != nil {
		return "<p>Markdown 渲染失败。</p>"
	}
	return buf.String()
}

// RenderMarkdown converts Markdown text to an HTML templ.Component using goldmark.
func RenderMarkdown(src string) templ.Component {
	html := RenderMarkdownHTML(src)
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, html)
		return err
	})
}
