package webui

import (
	"bytes"
	"errors"
	"html"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/httpserver"
	"github.com/bitmagnet-ng/bitmagnet-ng/webui"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type Params struct {
	fx.In
	HTTPServerConfig httpserver.Config
	Logger           *zap.SugaredLogger
}

type Result struct {
	fx.Out
	Option httpserver.Option `group:"http_server_options"`
}

func New(p Params) Result {
	return Result{
		Option: &builder{
			basePath: p.HTTPServerConfig.NormalizedBasePath(),
			logger:   p.Logger.Named("webui"),
		},
	}
}

type builder struct {
	basePath string
	logger   *zap.SugaredLogger
}

func (*builder) Key() string {
	return "webui"
}

func (b *builder) Apply(e *gin.Engine) error {
	webuiFS := webui.StaticFS()

	appRoot, appRootErr := fs.Sub(webuiFS, "dist")
	if appRootErr != nil {
		b.logger.Errorf(
			"the webui app root directory is missing; run `bun run build` within the `webui` folder: %v",
			appRootErr,
		)

		return nil
	}

	if _, statErr := fs.Stat(appRoot, "index.html"); statErr != nil {
		b.logger.Errorf(
			"the webui app root directory is missing; run `bun run build` within the `webui` folder: %v",
			statErr,
		)

		return nil
	}

	applyWithFS(e, appRoot, b.basePath)

	return nil
}

func applyWithFS(e *gin.Engine, appRoot fs.FS, basePath string) {
	indexHTML, indexModTime := loadRewrittenIndexHTML(appRoot, basePath)

	e.StaticFS("/webui", wrappedFs{
		FileSystem:   http.FS(appRoot),
		indexHTML:    indexHTML,
		indexModTime: indexModTime,
	})
	e.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, basePath+"/webui/")
	})
}

func loadRewrittenIndexHTML(appRoot fs.FS, basePath string) ([]byte, time.Time) {
	if basePath == "" {
		return nil, time.Time{}
	}

	raw, err := fs.ReadFile(appRoot, "index.html")
	if err != nil {
		return nil, time.Time{}
	}

	var modTime time.Time

	if info, statErr := fs.Stat(appRoot, "index.html"); statErr == nil {
		modTime = info.ModTime()
	}

	rewritten := rewriteBaseHref(string(raw), basePath)

	return []byte(rewritten), modTime
}

func rewriteBaseHref(indexHTML, basePath string) string {
	if basePath == "" {
		return indexHTML
	}

	target := `<base href="` + html.EscapeString(basePath) + `/webui/">`

	for _, candidate := range []string{
		`<base href="/webui/" />`,
		`<base href="/webui/">`,
		`<base href="/webui" />`,
		`<base href="/webui">`,
	} {
		if strings.Contains(indexHTML, candidate) {
			return strings.Replace(indexHTML, candidate, target, 1)
		}
	}

	return indexHTML
}

type wrappedFs struct {
	http.FileSystem
	indexHTML    []byte
	indexModTime time.Time
}

func (w wrappedFs) Open(name string) (http.File, error) {
	if len(w.indexHTML) > 0 && (name == "/index.html" || name == "index.html") {
		return newMemoryIndexFile(w.indexHTML, w.indexModTime), nil
	}

	f, err := w.FileSystem.Open(name)
	if err != nil && errors.Is(err, fs.ErrNotExist) {
		if len(w.indexHTML) > 0 {
			return newMemoryIndexFile(w.indexHTML, w.indexModTime), nil
		}

		return w.FileSystem.Open("/index.html")
	}

	return f, err
}

type memoryIndexFile struct {
	*bytes.Reader
	size    int64
	modTime time.Time
}

func newMemoryIndexFile(data []byte, modTime time.Time) *memoryIndexFile {
	return &memoryIndexFile{
		Reader:  bytes.NewReader(data),
		size:    int64(len(data)),
		modTime: modTime,
	}
}

func (*memoryIndexFile) Close() error {
	return nil
}

func (*memoryIndexFile) Readdir(int) ([]fs.FileInfo, error) {
	return nil, fs.ErrInvalid
}

func (f *memoryIndexFile) Stat() (fs.FileInfo, error) {
	return memoryIndexFileInfo{size: f.size, modTime: f.modTime}, nil
}

type memoryIndexFileInfo struct {
	size    int64
	modTime time.Time
}

func (memoryIndexFileInfo) Name() string         { return "index.html" }
func (i memoryIndexFileInfo) Size() int64        { return i.size }
func (memoryIndexFileInfo) Mode() fs.FileMode    { return 0o444 }
func (i memoryIndexFileInfo) ModTime() time.Time { return i.modTime }
func (memoryIndexFileInfo) IsDir() bool          { return false }
func (memoryIndexFileInfo) Sys() any             { return nil }
