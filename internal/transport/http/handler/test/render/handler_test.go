package rendertest

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"go-api/internal/application/apperr"
	renderquery "go-api/internal/application/query/render"
	"go-api/internal/domain/port"
	domainrender "go-api/internal/domain/render"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/testutil"

	"github.com/google/uuid"
)

func TestRenderHandler_Create_Success(t *testing.T) {
	create := &mockCreate{}
	app := mount(create, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId": testPresetID.String(),
		"kind":     "master",
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if create.calls != 1 || create.last.PresetID != testPresetID {
		t.Fatalf("cmd=%+v", create.last)
	}
}

func TestRenderHandler_Create_Unauthorized(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, false)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId": testPresetID.String(),
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_InvalidMediaID(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/bad/renders", map[string]any{"presetId": testPresetID.String()})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_InvalidInput(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_WithStyleID_Success(t *testing.T) {
	create := &mockCreate{}
	app := mount(create, nil, nil, nil, nil, true)
	styleID := testutil.TestOverrideID.String()
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId":        testPresetID.String(),
		"subtitleStyleId": styleID,
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if create.last.SubtitleStyleID == nil || create.last.SubtitleStyleID.String() != styleID {
		t.Fatalf("cmd=%+v", create.last)
	}
}

func TestRenderHandler_Create_WithClipID_Success(t *testing.T) {
	create := &mockCreate{}
	app := mount(create, nil, nil, nil, nil, true)
	clipID := testutil.TestOverrideID.String()
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId": testPresetID.String(),
		"kind":     "clip",
		"clipId":   clipID,
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if create.last.ClipID == nil || create.last.ClipID.String() != clipID || create.last.Kind != "clip" {
		t.Fatalf("cmd=%+v", create.last)
	}
}

func TestRenderHandler_Create_BadRequest_Kind(t *testing.T) {
	create := &mockCreate{err: apperr.Invalid("kind must be master, clip, audio or custom")}
	app := mount(create, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId": testPresetID.String(),
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_DraftTimeline_OK(t *testing.T) {
	create := &mockCreate{}
	app := mount(create, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId": testPresetID.String(),
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if create.calls != 1 {
		t.Fatalf("calls=%d", create.calls)
	}
}

func TestRenderHandler_Create_NotFound(t *testing.T) {
	create := &mockCreate{err: domaintimeline.ErrNotFound}
	app := mount(create, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId": testPresetID.String(),
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_HandlerError_Internal(t *testing.T) {
	create := &mockCreate{err: errors.New("boom")}
	app := mount(create, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId": testPresetID.String(),
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_Batch_Success(t *testing.T) {
	batch := &mockCreateBatch{}
	create := &mockCreate{}
	app := mount(create, nil, nil, nil, nil, true, batch)
	clipID := testutil.TestOverrideID.String()
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId":      testPresetID.String(),
		"includeMaster": true,
		"clipIds":       []string{clipID},
		"clipPresetId":  testPresetID.String(),
		"burnSubtitles": true,
		"force":         true,
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if create.calls != 0 {
		t.Fatalf("legacy create calls=%d", create.calls)
	}
	if batch.calls != 1 || !batch.last.IncludeMaster || len(batch.last.ClipIDs) != 1 {
		t.Fatalf("batch cmd=%+v", batch.last)
	}
	if batch.last.ClipPresetID == nil || *batch.last.ClipPresetID != testPresetID {
		t.Fatalf("clipPreset=%v", batch.last.ClipPresetID)
	}
}

func TestRenderHandler_Create_Batch_ClipsOnly_Success(t *testing.T) {
	batch := &mockCreateBatch{}
	app := mount(nil, nil, nil, nil, nil, true, batch)
	clipID := testutil.TestOverrideID.String()
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId":      testPresetID.String(),
		"includeMaster": false,
		"clipIds":       []string{clipID},
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if batch.calls != 1 || batch.last.IncludeMaster || len(batch.last.ClipIDs) != 1 {
		t.Fatalf("batch cmd=%+v", batch.last)
	}
}

func TestRenderHandler_Create_Batch_HandlerError(t *testing.T) {
	batch := &mockCreateBatch{err: apperr.Invalid("includeMaster and/or clipIds required")}
	app := mount(nil, nil, nil, nil, nil, true, batch)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId":      testPresetID.String(),
		"includeMaster": false,
		"clipIds":       []string{},
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	// Empty clipIds with includeMaster omitted → useBatch false (no batch fields).
	// Force batch path with includeMaster=false explicitly set above → useBatch true.
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_Batch_TooManyClipIDs(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true, &mockCreateBatch{})
	clipIDs := make([]string, 51)
	for i := range clipIDs {
		clipIDs[i] = uuid.New().String()
	}
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId":      testPresetID.String(),
		"includeMaster": false,
		"clipIds":       clipIDs,
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Create_Batch_FailedClipIdsInResponse(t *testing.T) {
	failID := testutil.TestOverrideID.String()
	batch := &mockCreateBatch{
		out: &domainrender.Batch{
			ID:            uuid.New(),
			MediaFileID:   testutil.TestMediaID,
			Status:        domainrender.StatusQueued,
			FailedClipIDs: []uuid.UUID{testutil.TestOverrideID},
			Outputs:       []domainrender.Render{{ID: uuid.New(), BatchID: uuid.New(), MediaFileID: testutil.TestMediaID}},
		},
	}
	app := mount(nil, nil, nil, nil, nil, true, batch)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId":      testPresetID.String(),
		"includeMaster": false,
		"clipIds":       []string{failID, uuid.New().String()},
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	var body map[string]any
	testutil.DecodeJSON(t, resp, &body)
	raw, ok := body["failedClipIds"].([]any)
	if !ok || len(raw) != 1 || raw[0] != failID {
		t.Fatalf("failedClipIds=%v", body["failedClipIds"])
	}
}

func TestRenderHandler_Create_Batch_NotReady(t *testing.T) {
	batch := &mockCreateBatch{err: apperr.Conflict("media is not ready")}
	app := mount(nil, nil, nil, nil, nil, true, batch)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/media/"+testutil.TestMediaID.String()+"/renders", map[string]any{
		"presetId":      testPresetID.String(),
		"includeMaster": true,
	})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_ListByMedia_Success(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/"+testutil.TestMediaID.String()+"/renders", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_ListByMedia_Unauthorized(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, false)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/"+testutil.TestMediaID.String()+"/renders", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_ListByMedia_InvalidMediaID(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/bad/renders", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_ListByMedia_HandlerError(t *testing.T) {
	list := &mockList{err: errors.New("boom")}
	app := mount(nil, nil, nil, list, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/media/"+testutil.TestMediaID.String()+"/renders", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_GetByID_Success(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_GetByID_Unauthorized(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, false)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_GetByID_InvalidID(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/bad", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_GetByID_NotFound(t *testing.T) {
	get := &mockGet{err: domainrender.ErrNotFound}
	app := mount(nil, nil, get, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_GetByID_WrongOwner_NotFound(t *testing.T) {
	get := &mockGet{out: sampleRender()}
	app := testutil.NewTestApp()
	h := handler.NewRenderHandler(&mockCreate{}, &mockCreateBatch{}, &mockCancel{}, get, &mockList{}, &mockDownload{})
	app.Get("/api/renders/:id", testutil.WithUserWithoutProject(testutil.TestOtherUserID), h.GetByID)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_GetByID_HandlerError(t *testing.T) {
	get := &mockGet{err: errors.New("boom")}
	app := mount(nil, nil, get, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String(), nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Cancel_Success(t *testing.T) {
	cancel := &mockCancel{}
	app := mount(nil, cancel, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/renders/"+testRenderID.String()+"/cancel", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || cancel.calls != 1 {
		t.Fatalf("status=%d calls=%d", resp.StatusCode, cancel.calls)
	}
}

func TestRenderHandler_Cancel_Unauthorized(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, false)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/renders/"+testRenderID.String()+"/cancel", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Cancel_InvalidID(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/renders/bad/cancel", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Cancel_NotFound(t *testing.T) {
	cancel := &mockCancel{err: domainrender.ErrNotFound}
	app := mount(nil, cancel, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/renders/"+testRenderID.String()+"/cancel", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Cancel_HandlerError(t *testing.T) {
	cancel := &mockCancel{err: errors.New("boom")}
	app := mount(nil, cancel, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodPost, "/api/renders/"+testRenderID.String()+"/cancel", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Download_Success(t *testing.T) {
	app := mount(nil, nil, nil, nil, &mockDownload{}, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("content-type=%q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("content-disposition=%q", cd)
	}
}

func TestRenderHandler_Download_Unauthorized(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, false)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Download_InvalidID(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/bad/download", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Download_NotFound(t *testing.T) {
	download := &mockDownload{err: domainrender.ErrNotFound}
	app := mount(nil, nil, nil, nil, download, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Download_NotReady(t *testing.T) {
	download := &mockDownload{err: apperr.Conflict("render is not ready")}
	app := mount(nil, nil, nil, nil, download, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Download_OutputMissing(t *testing.T) {
	download := &mockDownload{err: apperr.Conflict("render output missing")}
	app := mount(nil, nil, nil, nil, download, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Download_HandlerError(t *testing.T) {
	download := &mockDownload{err: errors.New("boom")}
	app := mount(nil, nil, nil, nil, download, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestRenderHandler_Download_PartSuccess(t *testing.T) {
	download := &mockDownload{}
	app := mount(nil, nil, nil, nil, download, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download?part=2", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if download.last.Part != 2 {
		t.Fatalf("part=%d", download.last.Part)
	}
}

func TestRenderHandler_Download_InvalidPart(t *testing.T) {
	app := mount(nil, nil, nil, nil, nil, true)
	for _, raw := range []string{"0", "-1", "abc"} {
		req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download?part="+raw, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("part=%s status=%d", raw, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}
}

func TestRenderHandler_Download_RangeAndDefaultStatus(t *testing.T) {
	download := &mockDownload{out: &renderquery.DownloadResult{
		Filename: "part-1.mp4",
		Stream: &port.ObjectStream{
			Body:          io.NopCloser(strings.NewReader("ab")),
			ContentType:   "video/mp4",
			ContentLength: 2,
			ContentRange:  "bytes 0-1/8",
			StatusCode:    0,
		},
	}}
	app := mount(nil, nil, nil, nil, download, true)
	req, _ := testutil.JSONRequest(http.MethodGet, "/api/renders/"+testRenderID.String()+"/download", nil)
	req.Header.Set("Range", "bytes=0-1")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Range") != "bytes 0-1/8" {
		t.Fatalf("content-range=%q", resp.Header.Get("Content-Range"))
	}
	if download.last.RangeHeader != "bytes=0-1" {
		t.Fatalf("range=%q", download.last.RangeHeader)
	}
}
