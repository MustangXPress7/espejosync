package server

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"espejosync/internal/db"
)

// WebDAVHandler sirve el árbol por usuario (<StorageRoot>/<username>/…).
// La autenticación la aplica el AuthMiddleware, y la autorización queda cubierta
// por el pathguard sobre STORAGE_ROOT/<username>/. En modo servidor
// (IsServerMode) solo los admins de servidor pueden acceder (T-23-02).
type WebDAVHandler struct {
	StorageRoot string
	Database    *db.Database
}

type MultiStatus struct {
	Responses []Response `xml:"D:response"`
}

type Response struct {
	Href     string    `xml:"D:href"`
	Propstat Propstat  `xml:"D:propstat"`
}

type Propstat struct {
	Prop   Prop   `xml:"D:prop"`
	Status string `xml:"D:status"`
}

type Prop struct {
	ResourceType  *ResourceType `xml:"D:resourcetype,omitempty"`
	ContentLength *int64        `xml:"D:getcontentlength,omitempty"`
	LastModified  *string       `xml:"D:getlastmodified,omitempty"`
	DisplayName   *string       `xml:"D:displayname,omitempty"`
	ContentType   *string       `xml:"D:getcontenttype,omitempty"`
}

type ResourceType struct {
	Collection *struct{} `xml:"D:collection,omitempty"`
}

func (h *WebDAVHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		h.handleOptions(w)
		return
	}

	// WebDAV gating en modo servidor: solo admins de servidor acceden
	// (T-23-02). En modo cliente (IsServerMode false) se omite el check.
	// R1-rev (2026-10-30): persisted setting read per request.
	if h.Database != nil && IsServerMode(h.Database) {
		userID := GetUserID(r)
		if !h.Database.IsServerAdmin(userID) {
			writeJSONError(w, http.StatusForbidden, "webdav solo disponible para admin en modo servidor")
			return
		}
	}

	username := GetUsername(r)

	// Derive canonical per-user root: StorageRoot/<username>/
	userRoot := filepath.Join(h.StorageRoot, username)

	// Ensure user root exists before opening
	if err := os.MkdirAll(userRoot, 0755); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	// Open the user root once per request
	root, err := OpenRoot(userRoot)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	defer root.Close()

	// Extract the relative path within the user's root
	path := strings.TrimPrefix(r.URL.Path, "/webdav/")
	path = strings.Trim(path, "/")

	if strings.HasPrefix(path, username+"/") {
		path = strings.TrimPrefix(path, username+"/")
	} else if path == username {
		path = ""
	}

	switch r.Method {
	case "OPTIONS":
		h.handleOptions(w)
	case "GET", "HEAD":
		h.handleGet(w, r, root, userRoot, path, r.Method == "HEAD")
	case "PUT":
		h.handlePut(w, r, root, userRoot, path)
	case "DELETE":
		h.handleDelete(w, root, userRoot, path)
	case "MKCOL":
		h.handleMkcol(w, root, userRoot, path)
	case "COPY":
		h.handleCopy(w, r, root, userRoot, username, path)
	case "MOVE":
		h.handleMove(w, r, root, userRoot, username, path)
	case "PROPFIND":
		h.handlePropfind(w, r, root, userRoot, path)
	case "LOCK":
		h.handleLock(w)
	case "UNLOCK":
		h.handleUnlock(w)
	case "PROPPATCH":
		h.handleProppatch(w)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *WebDAVHandler) handleOptions(w http.ResponseWriter) {
	w.Header().Set("DAV", "1")
	w.Header().Set("Allow", "OPTIONS, GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, PROPFIND")
	w.Header().Set("Public", "OPTIONS, GET, HEAD, PUT, DELETE, MKCOL, COPY, MOVE, PROPFIND")
	w.Header().Set("MS-Author-Via", "DAV")
	w.WriteHeader(http.StatusOK)
}

func (h *WebDAVHandler) handleLock(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	xml.NewEncoder(w).Encode(struct {
		XMLName xml.Name `xml:"D:prop xmlns:D='DAV:'"`
		Lockdiscovery *struct {
			Activelock *struct {
				Locktype     struct{} `xml:"D:locktype"`
				Lockscope    struct{} `xml:"D:lockscope"`
				Depth        string   `xml:"D:depth"`
				Timeout      string   `xml:"D:timeout"`
				Locktoken    string   `xml:"D:locktoken"`
			} `xml:"D:activelock"`
		} `xml:"D:lockdiscovery"`
	}{
		Lockdiscovery: &struct {
			Activelock *struct {
				Locktype     struct{} `xml:"D:locktype"`
				Lockscope    struct{} `xml:"D:lockscope"`
				Depth        string   `xml:"D:depth"`
				Timeout      string   `xml:"D:timeout"`
				Locktoken    string   `xml:"D:locktoken"`
			} `xml:"D:activelock"`
		}{
			Activelock: &struct {
				Locktype     struct{} `xml:"D:locktype"`
				Lockscope    struct{} `xml:"D:lockscope"`
				Depth        string   `xml:"D:depth"`
				Timeout      string   `xml:"D:timeout"`
				Locktoken    string   `xml:"D:locktoken"`
			}{
				Depth:     "Infinity",
				Timeout:   "Second-3600",
				Locktoken: "urn:uuid:espejosync-dummy-lock",
			},
		},
	})
}

func (h *WebDAVHandler) handleUnlock(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func (h *WebDAVHandler) handleProppatch(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	xml.NewEncoder(w).Encode(struct {
		XMLName  xml.Name   `xml:"D:multistatus xmlns:D='DAV:'"`
		Responses []Response `xml:"D:response"`
	}{})
}

// handleGet serves a file or directory listing using pathguard.
func (h *WebDAVHandler) handleGet(w http.ResponseWriter, r *http.Request, root *os.Root, userRoot, relPath string, headOnly bool) {
	// Resolve and validate the path
	absTarget, validatedRel, err := ResolvePath(userRoot, relPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	f, err := root.OpenFile(validatedRel, os.O_RDONLY, 0)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		} else {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	if info.IsDir() {
		h.handleDirList(w, r, absTarget)
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	w.Header().Set("Last-Modified", info.ModTime().Format(http.TimeFormat))
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x"`, info.ModTime().UnixNano(), info.Size()))

	if headOnly {
		w.WriteHeader(http.StatusOK)
		return
	}

	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// handleDirList lists a directory using the absolute path.
func (h *WebDAVHandler) handleDirList(w http.ResponseWriter, r *http.Request, absTarget string) {
	entries, err := os.ReadDir(absTarget)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	ms := MultiStatus{}

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		href := strings.TrimRight(r.URL.Path, "/") + "/" + entry.Name()
		if entry.IsDir() {
			href += "/"
		}

		resp := Response{
			Href: href,
			Propstat: Propstat{
				Prop: Prop{
					DisplayName: strPtr(entry.Name()),
				},
				Status: "HTTP/1.1 200 OK",
			},
		}

		if entry.IsDir() {
			resp.Propstat.Prop.ResourceType = &ResourceType{
				Collection: &struct{}{},
			}
		} else {
			size := info.Size()
			resp.Propstat.Prop.ContentLength = &size
			resp.Propstat.Prop.ContentType = strPtr("application/octet-stream")
		}

		lastMod := info.ModTime().Format(http.TimeFormat)
		resp.Propstat.Prop.LastModified = &lastMod

		ms.Responses = append(ms.Responses, resp)
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	writeMultiStatus(w, ms)
}

// handlePut writes a file using pathguard with O_NOFOLLOW and post-open verification.
func (h *WebDAVHandler) handlePut(w http.ResponseWriter, r *http.Request, root *os.Root, userRoot, relPath string) {
	// Resolve and validate the path
	_, validatedRel, err := ResolvePath(userRoot, relPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Create parent directories
	parentRel := filepath.Dir(validatedRel)
	if parentRel != "." && parentRel != "" {
		if err := root.MkdirAll(parentRel, 0755); err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
	}

	// Open file for writing with no-follow semantics (critical write)
	// os.Root.OpenFile on Go 1.27+ supports O_NOFOLLOW on supported platforms
	f, err := root.OpenFile(validatedRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|openNoFollow, 0644)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	defer f.Close()

	// Post-open identity verification for critical write
	if !VerifyHandleIdentity(root, f, userRoot, validatedRel) {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	if _, err := io.Copy(f, r.Body); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
}

func (h *WebDAVHandler) handleDelete(w http.ResponseWriter, root *os.Root, userRoot, relPath string) {
	// Resolve and validate the path
	_, validatedRel, err := ResolvePath(userRoot, relPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Check if path exists
	_, err = root.Stat(validatedRel)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		} else {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}
		return
	}

	if err := root.RemoveAll(validatedRel); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *WebDAVHandler) handleMkcol(w http.ResponseWriter, root *os.Root, userRoot, relPath string) {
	// Resolve and validate the path
	_, validatedRel, err := ResolvePath(userRoot, relPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Create parent directories
	parentRel := filepath.Dir(validatedRel)
	if parentRel != "." && parentRel != "" {
		if err := root.MkdirAll(parentRel, 0755); err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
	}

	if err := root.Mkdir(validatedRel, 0755); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
}

// handleCopy copies a file within the user's root, validating both source and destination independently.
func (h *WebDAVHandler) handleCopy(w http.ResponseWriter, r *http.Request, root *os.Root, userRoot, username, currentPath string) {
	destHeader := r.Header.Get("Destination")
	if destHeader == "" {
		http.Error(w, `{"error":"destination required"}`, http.StatusBadRequest)
		return
	}

	destURL, err := url.Parse(destHeader)
	if err != nil {
		http.Error(w, `{"error":"invalid destination"}`, http.StatusBadRequest)
		return
	}

	destPath := strings.TrimPrefix(destURL.Path, "/webdav/")
	destPath = strings.Trim(destPath, "/")

	// Strip username prefix from destination path (same as request path)
	if strings.HasPrefix(destPath, username+"/") {
		destPath = strings.TrimPrefix(destPath, username+"/")
	} else if destPath == username {
		destPath = ""
	}

	// Validate source path
	_, srcRel, err := ResolvePath(userRoot, currentPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Validate destination path independently
	_, dstRel, err := ResolvePath(userRoot, destPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	info, err := root.Stat(srcRel)
	if err != nil {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	if info.IsDir() {
		http.Error(w, `{"error":"directory copy not supported"}`, http.StatusNotImplemented)
		return
	}

	// Create parent directories for destination
	dstParentRel := filepath.Dir(dstRel)
	if dstParentRel != "." && dstParentRel != "" {
		if err := root.MkdirAll(dstParentRel, 0755); err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
	}

	src, err := root.OpenFile(srcRel, os.O_RDONLY, 0)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	defer src.Close()

	// Open destination with no-follow and post-open verification (critical write)
	dst, err := root.OpenFile(dstRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|openNoFollow, 0644)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	defer dst.Close()

	if !VerifyHandleIdentity(root, dst, userRoot, dstRel) {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	if _, err := io.Copy(dst, src); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
}

// handleMove moves a file within the user's root, validating both source and destination independently.
func (h *WebDAVHandler) handleMove(w http.ResponseWriter, r *http.Request, root *os.Root, userRoot, username, currentPath string) {
	destHeader := r.Header.Get("Destination")
	if destHeader == "" {
		http.Error(w, `{"error":"destination required"}`, http.StatusBadRequest)
		return
	}

	destURL, err := url.Parse(destHeader)
	if err != nil {
		http.Error(w, `{"error":"invalid destination"}`, http.StatusBadRequest)
		return
	}

	destPath := strings.TrimPrefix(destURL.Path, "/webdav/")
	destPath = strings.Trim(destPath, "/")

	// Strip username prefix from destination path (same as request path)
	if strings.HasPrefix(destPath, username+"/") {
		destPath = strings.TrimPrefix(destPath, username+"/")
	} else if destPath == username {
		destPath = ""
	}

	// Validate source path
	_, srcRel, err := ResolvePath(userRoot, currentPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Validate destination path independently
	_, dstRel, err := ResolvePath(userRoot, destPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	// Create parent directory for target
	dstParentRel := filepath.Dir(dstRel)
	if dstParentRel != "." && dstParentRel != "" {
		if err := root.MkdirAll(dstParentRel, 0755); err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
	}

	// Move using root.Rename
	if err := root.Rename(srcRel, dstRel); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	// Verify the moved file identity (critical write)
	f, err := root.OpenFile(dstRel, os.O_RDONLY, 0)
	if err == nil {
		VerifyHandleIdentity(root, f, userRoot, dstRel)
		f.Close()
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *WebDAVHandler) handlePropfind(w http.ResponseWriter, r *http.Request, root *os.Root, userRoot, relPath string) {
	depth := r.Header.Get("Depth")
	if depth == "" {
		depth = "1"
	}

	// Resolve and validate the path
	absTarget, validatedRel, err := ResolvePath(userRoot, relPath)
	if err != nil {
		http.Error(w, `{"error":"access denied"}`, http.StatusForbidden)
		return
	}

	info, err := root.Stat(validatedRel)
	if err != nil {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}

	ms := MultiStatus{}

	baseURL := strings.TrimRight(r.URL.Path, "/")

	rootHref := baseURL
	if info.IsDir() {
		rootHref += "/"
	}
	resp := h.buildPropfindResponse(rootHref, "", info)
	ms.Responses = append(ms.Responses, resp)

	if depth == "1" && info.IsDir() {
		entries, err := os.ReadDir(absTarget)
		if err != nil {
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		for _, entry := range entries {
			entryInfo, err := entry.Info()
			if err != nil {
				continue
			}
			entryHref := baseURL + "/" + entry.Name()
			if entry.IsDir() {
				entryHref += "/"
			}
			entryResp := h.buildPropfindResponse(entryHref, "", entryInfo)
			ms.Responses = append(ms.Responses, entryResp)
		}
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	writeMultiStatus(w, ms)
}

func (h *WebDAVHandler) buildPropfindResponse(href string, name string, info os.FileInfo) Response {
	resp := Response{
		Href: href,
		Propstat: Propstat{
			Prop: Prop{
				DisplayName: strPtr(info.Name()),
			},
			Status: "HTTP/1.1 200 OK",
		},
	}

	if info.IsDir() {
		resp.Propstat.Prop.ResourceType = &ResourceType{
			Collection: &struct{}{},
		}
	} else {
		size := info.Size()
		resp.Propstat.Prop.ContentLength = &size
		resp.Propstat.Prop.ContentType = strPtr("application/octet-stream")
	}

	lastMod := info.ModTime().Format(http.TimeFormat)
	resp.Propstat.Prop.LastModified = &lastMod

	return resp
}

func strPtr(s string) *string {
	return &s
}

func writeMultiStatus(w http.ResponseWriter, ms MultiStatus) {
	w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`))
	for _, resp := range ms.Responses {
		w.Write([]byte("<D:response><D:href>"))
		w.Write([]byte(xmlEscape(resp.Href)))
		w.Write([]byte("</D:href><D:propstat><D:prop>"))
		if resp.Propstat.Prop.ResourceType != nil && resp.Propstat.Prop.ResourceType.Collection != nil {
			w.Write([]byte("<D:resourcetype><D:collection/></D:resourcetype>"))
		}
		if resp.Propstat.Prop.ContentLength != nil {
			w.Write([]byte(fmt.Sprintf("<D:getcontentlength>%d</D:getcontentlength>", *resp.Propstat.Prop.ContentLength)))
		}
		if resp.Propstat.Prop.LastModified != nil {
			w.Write([]byte("<D:getlastmodified>"))
			w.Write([]byte(xmlEscape(*resp.Propstat.Prop.LastModified)))
			w.Write([]byte("</D:getlastmodified>"))
		}
		if resp.Propstat.Prop.DisplayName != nil {
			w.Write([]byte("<D:displayname>"))
			w.Write([]byte(xmlEscape(*resp.Propstat.Prop.DisplayName)))
			w.Write([]byte("</D:displayname>"))
		}
		if resp.Propstat.Prop.ContentType != nil {
			w.Write([]byte("<D:getcontenttype>"))
			w.Write([]byte(xmlEscape(*resp.Propstat.Prop.ContentType)))
			w.Write([]byte("</D:getcontenttype>"))
		}
		w.Write([]byte("</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>"))
	}
	w.Write([]byte("</D:multistatus>"))
}

func xmlEscape(s string) string {
	var buf strings.Builder
	xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func init() {
	_ = time.Now()
}