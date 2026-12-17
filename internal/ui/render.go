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

// RenderMarkdown converts Markdown text to an HTML templ.Component using goldmark.
func RenderMarkdown(src string) templ.Component {
	var buf bytes.Buffer
	if err := mdRenderer.Convert([]byte(src), &buf); err != nil {
		return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, writeErr := io.WriteString(w, "<p>Markdown 渲染失败。</p>")
			return writeErr
		})
	}
	return templ.Raw(buf.String())
}
