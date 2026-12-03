package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"cherry/internal/config"
	"cherry/internal/store"
)

// TestChatPhotoUploadAndDownload: the chat upload (lineplay/m/) stores a picture as a diary-kind row for the credential's
// own account, a form naming another account is refused, and the download takes the client's query (oid and userid, no ctime).
func TestChatPhotoUploadAndDownload(t *testing.T) {
	twoAccounts(t)
	uploadConfig(t, config.Config{AuthMode: config.AuthDevFake})
	dir := filepath.Join(t.TempDir(), "diary-media")
	data := diaryTestImage(t, "png", 3, 2, 11)

	if rec := uploadKindAs(t, dir, mediaDiary, "", "1001", "1760000300", data); rec.Code != http.StatusForbidden {
		t.Fatalf("unsigned chat upload = %d, want 403", rec.Code)
	}
	if rec := uploadKindAs(t, dir, mediaDiary, "tok1", "1002", "1760000301", data); rec.Code != http.StatusBadRequest {
		t.Fatalf("chat upload naming another account = %d, want 400", rec.Code)
	}
	if rec := uploadKindAs(t, dir, mediaDiary, "tok1", "1001", "1760000302", data); rec.Code != http.StatusOK {
		t.Fatalf("chat upload = %d %s", rec.Code, rec.Body.String())
	}
	row, found, err := store.MediaRowByFile(store.MediaFileName("1001", "1760000302", "1001_1760000302"))
	if err != nil || !found || row.Owner != "1001" || row.Kind != store.MediaDiary {
		t.Fatalf("row of the chat upload = %+v found=%t err=%v", row, found, err)
	}
	if !store.ChatPhotoExists("1001", `{"name":"1001_1760000302","oid":"1001_1760000302","ctime":1760000302}`) || store.ChatPhotoExists("1002", `{"oid":"1001_1760000302","ctime":1760000302}`) {
		t.Fatal("ChatPhotoExists does not tell the owner's picture from a foreign one")
	}

	get := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handleChatImageDownloadAt(rec, httptest.NewRequest(http.MethodGet, "/lineplay/m/download.nhn?"+query, nil), dir)
		return rec
	}
	rec := get("ver=1.0&oid=1001_1760000302&userid=1001&roomid=1960000000&msgsn=1")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Body.Len() != len(data) {
		t.Fatalf("download = %d %s %d bytes, want 200 image/png %d bytes", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len(), len(data))
	}
	if rec := get("ver=1.0&oid=1001_1760000302&userid=1002"); rec.Code != http.StatusBadRequest {
		t.Fatalf("download with another userid = %d, want 400", rec.Code)
	}
	if rec := get("ver=1.0&oid=1001_1760000999&userid=1001"); rec.Code != http.StatusNotFound {
		t.Fatalf("download of a missing picture = %d, want 404", rec.Code)
	}
}
