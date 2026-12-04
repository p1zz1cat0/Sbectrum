package core

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	goldmarkhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

type markdownCodeRenderer struct{}

func (markdownCodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, renderMarkdownCode)
	reg.Register(ast.KindCodeBlock, renderMarkdownCode)
}

func renderMarkdownCode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	writer := goldmarkhtml.NewWriter()
	_, _ = w.WriteString(`<div class="code-block">`)
	if fenced, ok := node.(*ast.FencedCodeBlock); ok && fenced.Info != nil {
		_, _ = w.WriteString(`<div class="code-info">`)
		writer.Write(w, fenced.Info.Segment.Value(source))
		_, _ = w.WriteString(`</div>`)
	}
	_, _ = w.WriteString(`<pre><code`)
	if fenced, ok := node.(*ast.FencedCodeBlock); ok && len(fenced.Language(source)) > 0 {
		_, _ = w.WriteString(` class="language-`)
		writer.Write(w, fenced.Language(source))
		_, _ = w.WriteString(`"`)
	}
	_, _ = w.WriteString(`>`)
	for i := 0; i < node.Lines().Len(); i++ {
		segment := node.Lines().At(i)
		_, _ = fmt.Fprintf(w, `<span class="code-line"><span class="code-line-number" aria-hidden="true" data-line="%d"></span><span class="code-line-text">`, i+1)
		writer.RawWrite(w, segment.Value(source))
		_, _ = w.WriteString(`</span></span>`)
	}
	_, _ = w.WriteString("</code></pre></div>\n")
	return ast.WalkSkipChildren, nil
}

func renderMarkdownHTML(source string) (template.HTML, error) {
	var output bytes.Buffer
	parser := goldmark.New(goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(markdownCodeRenderer{}, 100))))
	if err := parser.Convert([]byte(source), &output); err != nil {
		return "", err
	}
	// The renderer omits raw HTML and unsafe links. Do not enable unsafe mode.
	return template.HTML(output.String()), nil
}

func writeMarkdownCSS(w http.ResponseWriter, _ *http.Request) {
	data, _ := webPages.ReadFile("web/markdown.css")
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(data)
}

// MarkdownHandler serves one in-memory document without a workspace.
func MarkdownHandler(source string) (http.Handler, error) {
	content, err := renderMarkdownHTML(source)
	if err != nil {
		return nil, err
	}
	page, err := webPages.ReadFile("web/markdown.html")
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New("markdown").Parse(string(page))
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /markdown.css", writeMarkdownCSS)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = tmpl.Execute(w, content)
	})
	return mux, nil
}

// ServeMarkdown serves a document until the process stops.
func ServeMarkdown(source string, port uint16, ready func(string)) error {
	handler, err := MarkdownHandler(source)
	if err != nil {
		return err
	}
	listener, err := listenWeb(port)
	if err != nil {
		return err
	}
	defer listener.Close()
	ready(localWebURL(listener) + "/")
	return http.Serve(listener, handler)
}
