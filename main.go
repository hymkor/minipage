package main

import (
	"bytes"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"os"
	"regexp"
	"runtime"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark-meta"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	ghtml "github.com/yuin/goldmark/renderer/html"

	"go.abhg.dev/goldmark/anchor"

	"github.com/hymkor/exregexp-go"
	"github.com/hymkor/goldmark-mb-headingids"
	"github.com/hymkor/struct2flag"

	"github.com/hymkor/minipage/internal/outline"
)

//go:embed github.css
var gitHubCss string

//go:embed our.css
var ourCss string

// Markdown is an object that converts Markdown documents to HTML.
// It supports optional anchor links next to headings and URL rewriting for links pointing to README.
type Markdown struct {
	goldmark.Markdown
	linkRewriters []func([]byte) []byte

	TimeStampOf   string `flag:"timestamp-of,Set dcterms.modified from the specified file's modification time."`
	Sidebar       string `flag:"sidebar,Include a Markdown file as the sidebar"`
	CSS           string `flag:"css,Specify a custom CSS URL (default: GitHub-like CSS)."`
	Title         string `flag:"title,Specify the page title"`
	AnchorText    string `flag:"anchor-text,Specify the anchor text"`
	TitleFile     string `flag:"title-from-file,Read the HTML title from the specified file"`
	ReadmeToIndex bool   `flag:"readme-to-index,Replace file names starting with 'README' with 'index' in relative anchor URLs"`
	Outline       bool   `flag:"outline-in-sidebar,Output the outline in the sidebar"`
	OutputFile    string `flag:"o,Write output to the specified file and set its modification time."`
	RSS           string `flag:"rss,Specify a RSS URL"`
}

type customTexter []byte

func (c customTexter) AnchorText(h *anchor.HeaderInfo) []byte {
	if h.Level == 1 {
		return nil
	}
	return []byte(c)
}

// New creates a new Markdown instance.
// The anchorText argument specifies the text to be used for anchor links next to headings (e.g., "#").
// If an empty string is given, anchor links will not be generated.
func (M *Markdown) SetupGoldmark() {
	ext := []goldmark.Extender{
		extension.Table,
		extension.NewLinkify(
			extension.WithLinkifyAllowedProtocols([][]byte{
				[]byte("http:"),
				[]byte("https:"),
			})),
		extension.TaskList,
		extension.Footnote,
		extension.Strikethrough,
		meta.New(meta.WithTable()),
	}
	if M.AnchorText != "" {
		ext = append(ext, &anchor.Extender{
			Texter:     customTexter(M.AnchorText),
			Attributer: anchor.Attributes{"class": "permalink"}})
	}
	options := []goldmark.Option{
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID()),
		goldmark.WithExtensions(ext...),
		goldmark.WithRendererOptions(
			ghtml.WithXHTML(),
			ghtml.WithUnsafe(),
		),
	}
	M.Markdown = goldmark.New(options...)
}

var (
	rxAnchor1 = regexp.MustCompile(`(\[.*?\]\()(.*?)\.md\)`)
	rxAnchor2 = regexp.MustCompile(`(?m)^(\[.*?\]:\s+)(.*?)\.md\s*$`)
)

func readFileOrStdin(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	if len(path) > 0 && path[0] == '<' {
		var b bytes.Buffer
		b.WriteString(path)
		b.WriteByte('\n')
		return b.Bytes(), nil
	}
	return os.ReadFile(path)
}

func slicesConcat[T any](s ...[]T) (result []T) {
	for _, s1 := range s {
		result = append(result, s1...)
	}
	return
}

func (M *Markdown) rewriteLinks(source []byte) []byte {
	source = exregexp.ReplaceAllSubmatchFunc(rxAnchor1, source, func(s [][]byte) []byte {
		url := s[2]
		if bytes.HasPrefix(url, []byte("http")) {
			return s[0]
		}
		for _, f := range M.linkRewriters {
			url = f(url)
		}
		return slicesConcat(s[1], url, []byte(".html)"))
	})
	source = exregexp.ReplaceAllSubmatchFunc(rxAnchor2, source, func(s [][]byte) []byte {
		url := s[2]
		if bytes.HasPrefix(url, []byte("http")) {
			return s[0]
		}
		for _, f := range M.linkRewriters {
			url = f(url)
		}
		return slicesConcat(s[1], url, []byte(".html"))
	})
	return source
}

func (M *Markdown) fromBytes(source []byte, w io.Writer) ([]byte, error) {
	source = M.rewriteLinks(source)
	ctx := parser.NewContext(parser.WithIDs(headingids.New()))
	return source, M.Convert(source, w, parser.WithContext(ctx))
}

func (M *Markdown) fromFile(path string, w io.Writer) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	source, err := readFileOrStdin(path)
	if err != nil {
		return nil, err
	}
	return M.fromBytes(source, w)
}

// Make generates an HTML page from the given Markdown file paths.
// The sidebar argument specifies the path to a sidebar Markdown file.
// The fnames argument is a list of paths to main content Markdown files.
// The title argument specifies the HTML <title> element content.
// The generated HTML is written to the writer w.
func (M *Markdown) Make(fnames []string, title string, w io.Writer) (time.Time, error) {
	var modTime time.Time
	fmt.Fprintln(w, `<!DOCTYPE html><html><head>`)
	if M.RSS != "" {
		fmt.Fprintf(w, "<link rel=\"alternate\" type=\"application/rss+xml\" title=\"RSS Feed\" href=\"%s\" />\n", M.RSS)
	}
	if title != "" {
		fmt.Fprintf(w, "<title>%s</title>\n", html.EscapeString(title))
	}
	if M.TimeStampOf != "" {
		stat, err := os.Stat(M.TimeStampOf)
		if err != nil {
			return modTime, err
		}
		modTime = stat.ModTime()
		fmt.Fprintf(w,
			"<meta name=\"dcterms.modified\" content=\"%s\" />\n",
			modTime.Format("2006-01-02T15:04:05-07:00"))
	}
	if M.CSS != "" {
		fmt.Fprintf(w, "<link rel=\"stylesheet\" href=\"%s\" />\n", M.CSS)
	} else {
		io.WriteString(w, "<style type=\"text/css\">\n")
		io.WriteString(w, gitHubCss)
		io.WriteString(w, ourCss)
		io.WriteString(w, "\n</style>\n")
	}
	fmt.Fprintln(w, "</head><body>")
	defer fmt.Fprintln(w, `</body></html>`)

	fmt.Fprintln(w, "<div class=\"main markdown-body\">")
	source := []byte{}
	for _, fname := range fnames {
		if src, err := M.fromFile(fname, w); err != nil {
			return modTime, err
		} else {
			source = append(source, src...)
		}
	}
	fmt.Fprintln(w, "</div><!-- \"main\" -->")

	if M.Sidebar != "" || M.Outline {
		fmt.Fprintln(w, "<div class=\"sidebar markdown-body\">")
		defer fmt.Fprintln(w, "</div><!-- \"sidebar\" -->")

		if M.Outline {
			headers, err := outline.FromReader(bytes.NewReader(source))
			if err != nil {
				return modTime, err
			}
			var b bytes.Buffer
			outline.List(headers, "", "\n", &b)
			outlineMarkdown := b.Bytes()
			if _, err = M.fromBytes(outlineMarkdown, w); err != nil {
				return modTime, err
			}
		}
		if M.Sidebar != "" {
			if _, err := M.fromFile(M.Sidebar, w); err != nil {
				return modTime, err
			}
		}
	}
	return modTime, nil
}

// EnableReadmeToIndex enables URL rewriting so that links ending with "README" are rewritten to "index".
func (M *Markdown) EnableReadmeToIndex() {
	M.linkRewriters = append(M.linkRewriters, func(s []byte) []byte {
		return bytes.ReplaceAll(s, []byte("README"), []byte("index"))
	})
}

func (m *Markdown) Run(args []string) error {
	if len(args) <= 0 {
		flag.Usage()
		return nil
	}
	m.SetupGoldmark()
	if m.ReadmeToIndex {
		m.EnableReadmeToIndex()
	}
	title := m.Title
	if title == "" && m.TitleFile != "" {
		if b, err := readFileOrStdin(m.TitleFile); err != nil {
			return err
		} else {
			title = string(b)
		}
	}
	if m.OutputFile != "" {
		fd, err := os.Create(m.OutputFile)
		if err != nil {
			return err
		}
		modTime, err := m.Make(args, title, fd)
		err1 := fd.Close()
		var err2 error
		if !modTime.IsZero() {
			err2 = os.Chtimes(m.OutputFile, modTime, modTime)
		}
		return errors.Join(err, err1, err2)
	}
	_, err := m.Make(args, title, os.Stdout)
	return err
}

func main() {
	flag.Usage = func() {
		fmt.Fprintf(
			flag.CommandLine.Output(),
			"minipage %s-%s-%s/%s\n\n",
			version, runtime.GOOS, runtime.GOARCH, runtime.Version())
		flag.PrintDefaults()
	}

	var m Markdown
	struct2flag.BindDefault(&m)

	flag.Parse()
	if err := m.Run(flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}
