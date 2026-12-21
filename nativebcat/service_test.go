package nativebcat

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nx-bcat/bcatcontainer"
	"nx-bcat/newsformat"
)

type testSource struct {
	d       *Dataset
	data    []byte
	expired bool
}

func (s *testSource) CurrentDataset(_ context.Context, title string) (*Dataset, time.Time, error) {
	if s.expired || title != s.d.TitleID {
		return nil, time.Time{}, ErrNotFound
	}
	return s.d, time.Unix(1700000000, 0), nil
}

func (s *testSource) OpenObject(context.Context, string) (io.ReadSeekCloser, int64, time.Time, error) {
	return testObject{bytes.NewReader(s.data)}, int64(len(s.data)), time.Time{}, nil
}

type testObject struct{ *bytes.Reader }

func (testObject) Close() error { return nil }

func TestNativeAndEmulatorSharePayloadBytes(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("shared game schedule")
	hash := sha256.Sum256(data)
	title := "0100f8f0000a2000"
	source := &testSource{data: data, d: &Dataset{TitleID: title,
		Files: []DatasetFile{{Path: "vsdata/VSSetting_0.byaml", Key: "key", Size: int64(len(data)), SHA256: hex.EncodeToString(hash[:])}}}}
	s, err := NewService(source, key, "https://bcat-data-lp1.cdn.nintendo.net")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(context.Background(), []string{title}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.RegisterRoutes(mux)
	list := httptest.NewRecorder()
	mux.ServeHTTP(list, httptest.NewRequest("GET", "/api/nx/v1/list/nx_data_"+title, nil))
	decoded, err := bcatcontainer.Verify(list.Body.Bytes(), nil, &key.PublicKey)
	if err != nil || list.Code != 200 {
		t.Fatalf("list: %d %v", list.Code, err)
	}
	for _, alt := range []string{"01003bc0000a0000", "01003c700009c000"} {
		regional := httptest.NewRecorder()
		mux.ServeHTTP(regional, httptest.NewRequest("GET", "/api/nx/v1/list/nx_data_"+alt, nil))
		if regional.Code != 200 || !bytes.Equal(regional.Body.Bytes(), list.Body.Bytes()) {
			t.Fatalf("regional Splatoon 2 request (%s) did not return the same signed list", alt)
		}
	}
	digest := md5.Sum(data)
	path := "/bcat/" + title + "/" + hex.EncodeToString(hash[:8]) + "/vsdata/VSSetting_0.byaml"
	// The signed list must reference the shared file with native metadata.
	for _, value := range []string{"required_application_version", "directories", "vsdata", "sync", "VSSetting_0.byaml", "https://bcat-data-lp1.cdn.nintendo.net" + path, digestText(digest)} {
		if !bytes.Contains(decoded, []byte(value)) {
			t.Errorf("list lacks %q", value)
		}
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	payload, err := bcatcontainer.Verify(w.Body.Bytes(), nil, &key.PublicKey)
	if err != nil || !bytes.Equal(payload, data) {
		t.Fatalf("native payload differs from shared bytes: %v", err)
	}
	if w.Body.Len() != bcatcontainer.HeaderSize+len(data) {
		t.Fatal("wrong container size")
	}
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	conditional := httptest.NewRecorder()
	mux.ServeHTTP(conditional, r)
	if conditional.Code != 304 || conditional.Body.Len() != 0 {
		t.Fatalf("conditional GET: %d", conditional.Code)
	}
	r = httptest.NewRequest("GET", path, nil)
	r.Header.Set("Range", "bytes=0-3")
	partial := httptest.NewRecorder()
	mux.ServeHTTP(partial, r)
	if partial.Code != 206 || partial.Body.String() != "bcat" {
		t.Fatalf("Range response: %d %q", partial.Code, partial.Body.String())
	}
	// Expiry also gates signed files already compiled into the native cache.
	source.expired = true
	expired := httptest.NewRecorder()
	mux.ServeHTTP(expired, httptest.NewRequest("GET", path, nil))
	if expired.Code != 404 {
		t.Fatalf("expired file: %d", expired.Code)
	}
	empty := httptest.NewRecorder()
	mux.ServeHTTP(empty, httptest.NewRequest("GET", "/api/nx/v1/list/nx_data_"+title, nil))
	payload, err = bcatcontainer.Verify(empty.Body.Bytes(), nil, &key.PublicKey)
	expected, _ := newsformat.Encode(newsformat.Map{{Key: "topic_id", Value: "nx_data_" + title}, {Key: "service_status", Value: "in_service"}, {Key: "na_required", Value: false}, {Key: "test_distribution", Value: false}, {Key: "required_application_version", Value: uint64(0)}, {Key: "directories", Value: []any{}}})
	if empty.Code != 200 || err != nil || !bytes.Equal(payload, expected) {
		t.Fatalf("expired list: %d %v", empty.Code, err)
	}
}

func TestNativeDigestRoundTripMatchesFirmwareWordParser(t *testing.T) {
	digest := [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	if got := digestText(digest); got != "07060504030201000f0e0d0c0b0a0908" {
		t.Fatal(got)
	}
}

func TestTetris99NamedDirectoriesPresentWhenEmptyAndPartial(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	title := "010040600c5ce000"
	eventBytes := []byte("{Id:1\x00Rom:0\x00Mode:1\x00BeginDate:1700000000\x00EndDate:1700086400\x00EraseDate:1700172800\x00}")
	eventHash := sha256.Sum256(eventBytes)
	source := &testSource{
		expired: true,
		data:    eventBytes,
		d: &Dataset{
			TitleID: title,
			Files: []DatasetFile{{
				Path:   "event_info_02/event.dat",
				Key:    "event",
				Size:   int64(len(eventBytes)),
				SHA256: hex.EncodeToString(eventHash[:]),
			}},
		},
	}
	s, err := NewService(source, key, "https://bcat-data-lp1.cdn.nintendo.net")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.RegisterRoutes(mux)

	// Without a published dataset, all four directories Tetris 99 syncs by name
	// must be present as empty sync entries so firmware does not fail with 2122-0002.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/nx/v1/list/nx_data_"+title, nil))
	if rec.Code != 200 {
		t.Fatalf("empty list status: %d", rec.Code)
	}
	decoded, err := bcatcontainer.Verify(rec.Body.Bytes(), nil, &key.PublicKey)
	if err != nil {
		t.Fatalf("verify empty list: %v", err)
	}
	emptyEncoded, err := newsformat.Encode([]any{})
	if err != nil {
		t.Fatal(err)
	}
	emptyDigest := digestText(md5.Sum(emptyEncoded))
	for _, want := range []string{"announce_info", "event_info_02", "setting_data", "theme_data_03", emptyDigest} {
		if !bytes.Contains(decoded, []byte(want)) {
			t.Errorf("empty Tetris 99 list missing %q", want)
		}
	}

	// With a partial dataset (only event_info_02/event.dat), event_info_02 carries
	// the published file while the remaining three directories stay present as empty entries.
	source.expired = false
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest("GET", "/api/nx/v1/list/nx_data_"+title, nil))
	if rec2.Code != 200 {
		t.Fatalf("partial list status: %d", rec2.Code)
	}
	decoded2, err := bcatcontainer.Verify(rec2.Body.Bytes(), nil, &key.PublicKey)
	if err != nil {
		t.Fatalf("verify partial list: %v", err)
	}
	for _, want := range []string{"announce_info", "event_info_02", "event.dat", "setting_data", "theme_data_03", emptyDigest} {
		if !bytes.Contains(decoded2, []byte(want)) {
			t.Errorf("partial Tetris 99 list missing %q", want)
		}
	}
}
