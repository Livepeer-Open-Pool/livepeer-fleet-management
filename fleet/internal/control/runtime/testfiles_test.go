package runtime_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// upload sends a file as a browser's form does, as field "file".
func upload(t *testing.T, a api, name, contentType string, data []byte) (int, []byte) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	h.Set("Content-Type", contentType)
	part, _ := form.CreatePart(h)
	_, _ = part.Write(data)
	_ = form.Close()
	req, _ := http.NewRequest(http.MethodPost, a.url+"/v1/test-files", &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, raw
}

func get(t *testing.T, a api, bearer, path string) (int, string, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, a.url+path, nil)
	req.Header.Set("Authorization", "Bearer "+bearer)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header.Get("Content-Type"), raw
}

func TestTheOperatorUploadsATestFileAndRelaysFetchIt(t *testing.T) {
	a := controlAPI(t)
	var list contracts.TestFileList
	if status, body := a.call("GET", "/v1/test-files", "", &list); status != 200 || len(list.Files) != 2 || list.Files[0].ID != "sample:speech.wav" {
		t.Fatalf("the samples: %d %s %+v", status, body, list)
	}

	status, raw := upload(t, a, "clip.mp3", "audio/mpeg", []byte("ID3 a clip"))
	var clip contracts.TestFile
	if status != http.StatusCreated || json.Unmarshal(raw, &clip) != nil || !strings.HasPrefix(clip.ID, "sha256:") ||
		clip.Name != "clip.mp3" || clip.ContentType != "audio/mpeg" || clip.Size != 10 || clip.CreatedAt == "" {
		t.Fatalf("the upload: %d %s", status, raw)
	}
	if status, raw := upload(t, a, "empty.mp3", "audio/mpeg", nil); status != http.StatusBadRequest || !strings.Contains(string(raw), "the file is empty") {
		t.Fatalf("an empty upload: %d %s", status, raw)
	}

	// The operator and relays read what is in it; nobody else does.
	for _, bearer := range []string{token, relayToken} {
		path := "/v1/test-files/" + clip.ID
		if bearer == relayToken {
			path = "/v1/relay/test-files/" + clip.ID
		}
		if status, contentType, data := get(t, a, bearer, path); status != 200 || contentType != "audio/mpeg" || string(data) != "ID3 a clip" {
			t.Fatalf("%s: %d %s %q", path, status, contentType, data)
		}
		if named := disposition(t, a, bearer, path); named != `attachment; filename=clip.mp3` {
			t.Fatalf("%s names the file %q", path, named)
		}
	}
	if status, _, _ := get(t, a, "nobody", "/v1/relay/test-files/"+clip.ID); status != http.StatusUnauthorized {
		t.Fatalf("no token: %d", status)
	}
	if status, _, _ := get(t, a, relayToken, "/v1/relay/test-files/sample:speech.wav"); status != 200 {
		t.Fatalf("a sample, for a relay: %d", status)
	}
	if status, _, _ := get(t, a, relayToken, "/v1/relay/test-files/sha256:"+strings.Repeat("0", 64)); status != http.StatusNotFound {
		t.Fatalf("a file never uploaded: %d", status)
	}

	// A test uploads it.
	a.call("PUT", "/v1/deployments/whisper", deployment("whisper", "0.002"), nil)
	test := `{"method":"POST","path":"/v1/audio/translations","headers":[],"body_kind":"form","body":"",
	 "parts":[{"name":"file","value":"","file":"` + clip.ID + `"},{"name":"model","value":"whisper-1","file":""}],
	 "expect_status":200,"expect_content_type":"","expect_contains":[],"expect_json":[],"expect_min_bytes":0,
	 "expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":30000}`
	var put contracts.DeploymentTest
	if status, body := a.call("PUT", "/v1/deployments/whisper/test", test, &put); status != 200 || len(put.Parts) != 2 || put.Parts[0].File != clip.ID {
		t.Fatalf("the test: %d %s %+v", status, body, put)
	}
	missing := strings.Replace(test, clip.ID, "sha256:"+strings.Repeat("0", 64), 1)
	if status, body := a.call("PUT", "/v1/deployments/whisper/test", missing, nil); status != http.StatusBadRequest ||
		!strings.Contains(body, "names a file fleet control does not have") {
		t.Fatalf("a test naming a file fleet control does not have: %d %s", status, body)
	}
}

func disposition(t *testing.T, a api, bearer, path string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, a.url+path, nil)
	req.Header.Set("Authorization", "Bearer "+bearer)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.Header.Get("Content-Disposition")
}
