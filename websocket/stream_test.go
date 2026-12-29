package websocket_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ws "github.com/gorilla/websocket"
	"github.com/sourcegraph/jsonrpc2/websocket"
)

func TestObjectStream_WriteObjectEncodeError(t *testing.T) {
	writeErr := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&ws.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		stream := websocket.NewObjectStream(conn)
		writeErr <- stream.WriteObject(func() {})
		if err := stream.WriteObject("next"); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	conn, _, err := ws.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Nothing of the failed object may reach the peer.
	var got string
	if err := websocket.NewObjectStream(conn).ReadObject(&got); err != nil || got != "next" {
		t.Errorf("got %q, %v, want the next object", got, err)
	}
	if err := <-writeErr; err == nil {
		t.Error("expected an error for an object that cannot be encoded")
	}
}
