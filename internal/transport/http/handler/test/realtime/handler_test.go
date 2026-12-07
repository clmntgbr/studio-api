package realtimetest

import (
	"context"
	"errors"
	"net/http"
	"testing"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	"go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/presenter"
	"go-api/internal/transport/http/testutil"

	"github.com/google/uuid"
)

type mockConnectionCreator struct {
	called  bool
	userID  uuid.UUID
	mediaID *uuid.UUID
	info    port.RealtimeConnection
	err     error
}

func (m *mockConnectionCreator) CreateConnectionInfo(_ context.Context, userID uuid.UUID, mediaID *uuid.UUID) (port.RealtimeConnection, error) {
	m.called = true
	m.userID = userID
	m.mediaID = mediaID
	return m.info, m.err
}

func TestRealtimeHandler_GetConnection_Success(t *testing.T) {
	creator := &mockConnectionCreator{
		info: port.RealtimeConnection{
			Token:   "signed-token",
			Channel: "users:" + testutil.TestUserID.String(),
			WSURL:   "wss://realtime.example.com/connection/websocket",
		},
	}
	h := handler.NewRealtimeHandler(creator)

	app := testutil.NewTestApp()
	app.Get("/realtime/connection", testutil.WithUserWithoutProject(testutil.TestUserID), h.GetConnection)

	req, err := testutil.JSONRequest(http.MethodGet, "/realtime/connection", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusOK)
	}
	if !creator.called {
		t.Fatal("expected connection creator to be called")
	}
	if creator.userID != testutil.TestUserID {
		t.Fatalf("user id: got %s", creator.userID)
	}

	var out presenter.RealtimeConnectionResponse
	testutil.DecodeJSON(t, resp, &out)
	if out.Token != "signed-token" {
		t.Fatalf("token: got %q", out.Token)
	}
	if out.Channel != "users:"+testutil.TestUserID.String() {
		t.Fatalf("channel: got %q", out.Channel)
	}
	if out.WSURL != "wss://realtime.example.com/connection/websocket" {
		t.Fatalf("wsUrl: got %q", out.WSURL)
	}
}

func TestRealtimeHandler_GetConnection_Unauthorized(t *testing.T) {
	creator := &mockConnectionCreator{}
	h := handler.NewRealtimeHandler(creator)

	app := testutil.NewTestApp()
	app.Get("/realtime/connection", h.GetConnection)

	req, err := testutil.JSONRequest(http.MethodGet, "/realtime/connection", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusUnauthorized)
	}
	if creator.called {
		t.Fatal("connection creator must not be called without auth")
	}
}

func TestRealtimeHandler_GetConnection_InvalidMediaId(t *testing.T) {
	creator := &mockConnectionCreator{}
	h := handler.NewRealtimeHandler(creator)

	app := testutil.NewTestApp()
	app.Get("/realtime/connection", testutil.WithUserWithoutProject(testutil.TestUserID), h.GetConnection)

	req, err := testutil.JSONRequest(http.MethodGet, "/realtime/connection?mediaId=not-a-uuid", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusBadRequest)
	}
	if creator.called {
		t.Fatal("connection creator must not be called for invalid mediaId")
	}
}

func TestRealtimeHandler_GetConnection_HandlerError_Internal(t *testing.T) {
	creator := &mockConnectionCreator{err: errors.New("failed to sign token")}
	h := handler.NewRealtimeHandler(creator)

	app := testutil.NewTestApp()
	app.Get("/realtime/connection", testutil.WithUserWithoutProject(testutil.TestUserID), h.GetConnection)

	req, err := testutil.JSONRequest(http.MethodGet, "/realtime/connection", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusInternalServerError)
	}
	if !creator.called {
		t.Fatal("expected connection creator to be called")
	}
}

func TestRealtimeHandler_GetConnection_MediaNotFound(t *testing.T) {
	mediaID := testutil.TestMediaID
	creator := &mockConnectionCreator{err: domainmedia.ErrNotFound}
	h := handler.NewRealtimeHandler(creator)

	app := testutil.NewTestApp()
	app.Get("/realtime/connection", testutil.WithUserWithoutProject(testutil.TestUserID), h.GetConnection)

	req, err := testutil.JSONRequest(
		http.MethodGet,
		"/realtime/connection?mediaId="+mediaID.String(),
		nil,
	)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status: got %d want %d", resp.StatusCode, http.StatusNotFound)
	}
	body := testutil.DecodeJSONMap(t, resp)
	if body["message"] != "Media not found" {
		t.Fatalf("message: got %v", body["message"])
	}
}
