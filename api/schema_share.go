package api

import (
	"blockexchange/types"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

// the share page: link previews (opengraph / twitter cards) for crawlers like discord,
// browsers are sent on to the hash-routed schematic page
var shareTemplate = template.Must(template.New("share").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} – Block exchange</title>
<meta name="description" content="{{.Description}}">
<link rel="canonical" href="{{.URL}}">
<link rel="icon" href="/pics/bx_big.png" type="image/png">
<meta name="theme-color" content="#f5d000">
<meta property="og:type" content="website">
<meta property="og:site_name" content="Block exchange">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:url" content="{{.URL}}">
{{- if .Image}}
<meta property="og:image" content="{{.Image}}">
<meta property="og:image:type" content="image/png">
<meta property="og:image:alt" content="Preview of {{.Title}}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:image" content="{{.Image}}">
{{- else}}
<meta name="twitter:card" content="summary">
{{- end}}
<meta name="twitter:title" content="{{.Title}}">
<meta name="twitter:description" content="{{.Description}}">
<meta http-equiv="refresh" content="0; url={{.Target}}">
<script>location.replace({{.Target}});</script>
</head>
<body>
<p><a href="{{.Target}}">{{.Title}}</a></p>
</body>
</html>
`))

type sharePage struct {
	Title       string
	Description string
	URL         string
	Image       string
	Target      string
}

// absolute base url of the server: the configured one or derived from the request
func (api *Api) baseURL(r *http.Request) string {
	if api.cfg != nil && api.cfg.BaseURL != "" {
		return strings.TrimSuffix(api.cfg.BaseURL, "/")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p == "http" || p == "https" {
		scheme = p
	}
	return scheme + "://" + r.Host
}

func shareDescription(schema *types.Schema, username string) string {
	desc := strings.TrimSpace(schema.ShortDescription)
	if desc == "" {
		desc = strings.Join(strings.Fields(schema.Description), " ")
		if runes := []rune(desc); len(runes) > 200 {
			desc = strings.TrimSpace(string(runes[:200])) + "…"
		}
	}
	if desc == "" {
		desc = fmt.Sprintf("%d×%d×%d Luanti schematic by %s on Block exchange", schema.SizeX, schema.SizeY, schema.SizeZ, username)
	}
	return desc
}

// SchemaShare serves the shareable schematic url "/schema/{username}/{name}"
func (api *Api) SchemaShare(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	username := vars["username"]
	name := vars["name"]

	schema, err := api.SchemaRepo.GetSchemaByUsernameAndName(username, name)
	if err != nil {
		logrus.WithError(err).Warn("loading the shared schema failed")
	}
	if schema == nil {
		// unknown schematic: plain redirect like the other legacy urls
		legacyRedirect(w, r)
		return
	}

	base := api.baseURL(r)
	path := "/schema/" + url.PathEscape(username) + "/" + url.PathEscape(name)
	target := "/#" + path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	page := sharePage{
		Title:       fmt.Sprintf("%s by %s", schema.Name, username),
		Description: shareDescription(schema, username),
		URL:         base + path,
		Target:      target,
	}

	screenshots, err := api.SchemaScreenshotRepo.GetAllBySchemaUID(schema.UID)
	if err != nil {
		logrus.WithError(err).Warn("loading the screenshots of the shared schema failed")
	}
	var screenshot *types.SchemaScreenshot
	for _, s := range screenshots {
		if s.Kind == types.DefaultSchemaScreenshotKind {
			screenshot = s
			break
		}
	}
	if screenshot == nil && len(screenshots) > 0 {
		screenshot = screenshots[0]
	}
	if screenshot != nil {
		// immutable url, a re-render gets a new uid (refreshes the preview caches of the chat apps)
		page.Image = base + "/api/schema/" + url.PathEscape(schema.UID) + "/screenshots/" + url.PathEscape(screenshot.UID)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	err = shareTemplate.Execute(w, page)
	if err != nil {
		logrus.WithError(err).Warn("rendering the share page failed")
	}
}
