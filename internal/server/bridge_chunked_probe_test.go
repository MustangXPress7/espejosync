package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"espejosync/internal/db"
)

func TestBridgeChunkedRouteConnectedRealHandleUploadStatus(t *testing.T) {
	d := newTestDB(t)
	defer d.Close()
	user, err := d.CreateUser("collab", "pass", "user", 0)
	if err != nil {
		t.Fatal(err)
	}

	h := &SyncHandler{Database: d}
	auth := AuthMiddlewareWithLimiter(d, NewAuthLimiter(time.Now))
	mux := http.NewServeMux()
	mux.Handle("/api/sync/upload/status", auth(http.HandlerFunc(h.handleUploadStatus)))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := &SyncClient{Database: d}
	rp := &db.RemoteProject{ServerURL: srv.URL, Username: user.Username, Password: "pass"}
	if !client.bridgeChunkedRouteConnected(rp) {
		t.Fatal("real handleUploadStatus unknown-session response must prove chunked route")
	}
}
