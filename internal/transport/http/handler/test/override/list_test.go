package overridetest

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	domaindetection "go-api/internal/domain/detection"
	"go-api/internal/transport/http/testutil"
)

func decodeSlice(t *testing.T, resp *http.Response) []map[string]any {
	t.Helper()
	var out []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out == nil {
		t.Fatal("expected a JSON array, got null")
	}
	return out
}

func listURL(mediaID string) string {
	return "/api/media/" + mediaID + "/overrides"
}

func TestOverrideHandler_List_Success(t *testing.T) {
	list := &mockList{out: []domaindetection.Override{{
		ID:            testutil.TestOverrideID,
		MediaFileID:   testutil.TestMediaID,
		Action:        domaindetection.ActionKeep,
		SourceStartMs: 1000,
		SourceEndMs:   2500,
		CreatedAt:     time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC),
	}}}
	app := mountWithList(nil, nil, list, true)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, listURL(testutil.TestMediaID.String()), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if list.calls != 1 || list.last != testutil.TestMediaID {
		t.Fatalf("calls=%d last=%s", list.calls, list.last)
	}
	body := decodeSlice(t, resp)
	if len(body) != 1 || body[0]["id"] != testutil.TestOverrideID.String() || body[0]["action"] != "keep" {
		t.Fatalf("body=%v", body)
	}
}

func TestOverrideHandler_List_EmptyIsArray(t *testing.T) {
	app := mountWithList(nil, nil, &mockList{}, true)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, listURL(testutil.TestMediaID.String()), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if body := decodeSlice(t, resp); len(body) != 0 {
		t.Fatalf("body=%v", body)
	}
}

func TestOverrideHandler_List_Unauthorized(t *testing.T) {
	app := mountWithList(nil, nil, nil, false)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, listURL(testutil.TestMediaID.String()), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestOverrideHandler_List_InvalidMediaID(t *testing.T) {
	app := mountWithList(nil, nil, nil, true)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, listURL("bad"), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestOverrideHandler_List_Error(t *testing.T) {
	app := mountWithList(nil, nil, &mockList{err: errors.New("db down")}, true)
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, listURL(testutil.TestMediaID.String()), nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}
