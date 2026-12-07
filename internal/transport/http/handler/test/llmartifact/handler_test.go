package llmartifacttest

import (
	"errors"
	"net/http"
	"testing"

	"go-api/internal/transport/http/testutil"
)

func TestLLMArtifactHandler_ListByMedia_Success(t *testing.T) {
	app := mount(nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/"+testutil.TestMediaID.String()+"/llm-artifacts", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestLLMArtifactHandler_ListByMedia_Unauthorized(t *testing.T) {
	app := mount(nil, false)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/"+testutil.TestMediaID.String()+"/llm-artifacts", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestLLMArtifactHandler_ListByMedia_InvalidMediaID(t *testing.T) {
	app := mount(nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/bad/llm-artifacts", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestLLMArtifactHandler_ListByMedia_HandlerError(t *testing.T) {
	artifacts := &mockArtifacts{err: errors.New("boom")}
	app := mount(artifacts, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/"+testutil.TestMediaID.String()+"/llm-artifacts", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}
