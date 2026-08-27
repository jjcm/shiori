package handlers

import (
	"embed"
	"html/template"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/go-shiori/shiori/internal/http/response"
	"github.com/go-shiori/shiori/internal/model"
	views "github.com/go-shiori/shiori/internal/view"
	webapp "github.com/go-shiori/shiori/webapp"
)

var (
	loginStylesOnce sync.Once
	loginStyles     template.CSS
)

// loginPageStyles returns the login-only stylesheet with asset URLs rebased
// to the document root, for inlining into the login page so first paint
// needs no stylesheet or font round trips.
func loginPageStyles() template.CSS {
	loginStylesOnce.Do(func() {
		raw, err := views.Assets.ReadFile("assets/css/login.css")
		if err != nil {
			return
		}
		css := strings.ReplaceAll(string(raw), "url(libs/fonts/", "url(assets/css/libs/fonts/")
		loginStyles = template.CSS(css)
	})
	return loginStyles
}

type assetsFS struct {
	http.FileSystem
	serveWebUIV2 bool
}

func (fs assetsFS) Open(name string) (http.File, error) {
	pathJoin := "assets"
	if fs.serveWebUIV2 {
		pathJoin = "dist/assets"
	}

	return fs.FileSystem.Open(path.Join(pathJoin, name))
}

func newAssetsFS(fs embed.FS, serveWebUIV2 bool) http.FileSystem {
	return assetsFS{
		FileSystem:   http.FS(fs),
		serveWebUIV2: serveWebUIV2,
	}
}

// HandleFrontend serves the main frontend page
func HandleFrontend(deps model.Dependencies, c model.WebContext) {
	data := map[string]any{
		"RootPath":   deps.Config().Http.RootPath,
		"Version":    model.BuildVersion,
		"UserLogged": c.UserIsLogged(),
	}

	if !c.UserIsLogged() && !deps.Config().Http.ServeWebUIV2 {
		data["InlineStyles"] = loginPageStyles()
	}

	// The document is identical for every visitor, so a short freshness
	// window lets repeat visits skip the round trip while still picking up
	// new releases quickly.
	c.ResponseWriter().Header().Set("Cache-Control", "private, max-age=300")

	if err := response.SendTemplate(c, "index.html", data); err != nil {
		deps.Logger().WithError(err).Error("failed to render template")
	}
}

// HandleAssets serves static assets
func HandleAssets(deps model.Dependencies, c model.WebContext) {
	fs := views.Assets
	if deps.Config().Http.ServeWebUIV2 {
		fs = webapp.Assets
	}

	// Assets are embedded in the binary and only change with a release. URLs
	// carrying a version key can be cached forever; the rest get a modest
	// freshness window so repeat visits skip the transfer.
	if c.Request().URL.Query().Get("v") != "" {
		c.ResponseWriter().Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.ResponseWriter().Header().Set("Cache-Control", "public, max-age=86400")
	}

	http.StripPrefix("/assets/", http.FileServer(newAssetsFS(fs, deps.Config().Http.ServeWebUIV2))).ServeHTTP(c.ResponseWriter(), c.Request())
}
