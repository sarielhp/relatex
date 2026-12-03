package browser

import (
	"encoding/base64"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/sarielhp/relatex/internal/ojson"
)

// Origin is where the browser finds the page under check: every request is paused by CDP's Fetch
// domain and answered from the export directory, the same way for a local and a remote browser.
// Any other address fails as it would offline.
const Origin = "https://relatex.local/"

// browserFavicon is the icon Chrome asks an http(s) origin for by itself, which the page never
// links: the one request at the origin that is not the page's own.
const browserFavicon = Origin + "favicon.ico"

// contentTypes are the media types of the files an export holds, by extension.
var contentTypes = map[string]string{".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8",
	".js": "text/javascript; charset=utf-8", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".pdf": "application/pdf",
	".woff2": "font/woff2", ".woff": "font/woff", ".otf": "font/otf", ".ttf": "font/ttf", ".xhtml": "application/xhtml+xml"}

// interceptPatterns pause every request of the page.
var interceptPatterns = ojson.Object{{"patterns", []any{ojson.Object{{"urlPattern", "*"}, {"requestStage", "Request"}}}}}

// pageURL is the address of a file of the served directory.
func pageURL(name string) string { return Origin + name }

// served is the file a request's address names inside root, or "" when it names none (another
// origin, or a path that leaves the directory).
func served(root, address string) string {
	name := pageName(address)
	if root == "" || name == "" {
		return ""
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

// contentType is the media type of a served file.
func contentType(file string) string {
	if kind, ok := contentTypes[strings.ToLower(filepath.Ext(file))]; ok {
		return kind
	}
	return "application/octet-stream"
}

// ServePage serves html as the file name of the served directory, in place of any file of that name: a
// check page of a split book (split.CheckPage), which is never written beside the export.
func (b *connection) servePage(name, html string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pages == nil {
		b.pages = map[string][]byte{}
	}
	b.pages[name] = []byte(html)
}

type pausedRequest struct{ id, address string }

func readPaused(params ojson.Object) pausedRequest {
	request, _ := params.Get("request").(ojson.Object)
	id, _ := params.Get("requestId").(string)
	address, _ := request.Get("url").(string)
	return pausedRequest{id, address}
}

// pageName strips the origin, query and fragment of an intercepted request.
func pageName(address string) string {
	if !strings.HasPrefix(address, Origin) {
		return ""
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(path.Clean("/"+parsed.Path), "/")
}

// fetchReply serves a check page, a file of the export, or the offline refusal.
func fetchReply(root string, request pausedRequest, page []byte) (string, ojson.Object) {
	if page != nil {
		return fileReply(request.id, contentTypes[".html"], page, 200)
	}
	file := served(root, request.address)
	if file == "" {
		return "Fetch.failRequest", ojson.Object{{"requestId", request.id}, {"errorReason", "InternetDisconnected"}}
	}
	body, err := os.ReadFile(file)
	if err != nil {
		return fileReply(request.id, "text/plain", nil, 404)
	}
	return fileReply(request.id, contentType(file), body, 200)
}

func fileReply(id, kind string, body []byte, status int64) (string, ojson.Object) {
	headers := []any{ojson.Object{{"name", "Content-Type"}, {"value", kind}}}
	if status == 200 {
		headers = append(headers, ojson.Object{{"name", "Cache-Control"}, {"value", "no-store"}})
	}
	return "Fetch.fulfillRequest", ojson.Object{{"requestId", id}, {"responseCode", status}, {"responseHeaders", headers}, {"body", base64.StdEncoding.EncodeToString(body)}}
}
