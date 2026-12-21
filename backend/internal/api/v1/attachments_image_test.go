package v1

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllowedImageContentTypeUsesFileBytes(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
	if got, ok := allowedImageContentType(png); !ok || got != "image/png" {
		t.Fatalf("allowedImageContentType(PNG) = %q, %v", got, ok)
	}
	if got, ok := allowedImageContentType([]byte(`<svg onload="alert(1)"></svg>`)); ok || got != "" {
		t.Fatalf("SVG was accepted as %q", got)
	}
	if got, ok := allowedImageContentType([]byte("not an image")); ok || got != "" {
		t.Fatalf("text was accepted as %q", got)
	}
}

func TestValidateHTTPURL(t *testing.T) {
	for _, valid := range []string{"https://cdn.example/image.png", "HTTPS://cdn.example/image.png", "http://127.0.0.1/upload"} {
		if _, err := validateHTTPURL(valid); err != nil {
			t.Fatalf("valid URL %q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{"javascript:alert(1)", "data:image/png;base64,AA==", "ftp://cdn.example/image.png", "https://user:pass@cdn.example/image.png", "https://cdn.example/image.png#fragment"} {
		if _, err := validateHTTPURL(invalid); err == nil {
			t.Fatalf("invalid URL %q accepted", invalid)
		}
	}
}

func TestUploadImageToHostUsesServerCredentialAndValidatesResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer server-side-secret" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.FormValue("storage_id"); got != "2" {
			t.Errorf("storage_id = %q", got)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		body, _ := io.ReadAll(file)
		if string(body) != "image-bytes" {
			t.Errorf("file body = %q", body)
		}
		if got := header.Header.Get("Content-Type"); got != "image/png" {
			t.Errorf("file content type = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status": true,
			"data":   map[string]interface{}{"links": map[string]string{"url": "https://cdn.example/image.png"}},
		})
	}))
	defer server.Close()

	got, err := uploadImageToHost(context.Background(), server.Client(), imageHostConfig{
		APIURL: server.URL, APIKey: "server-side-secret", StrategyID: "2",
	}, "image.png", "image/png", []byte("image-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://cdn.example/image.png" {
		t.Fatalf("URL = %q", got)
	}
}

func TestUploadImageToHostDoesNotExposeProviderError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("provider says the secret credential was rejected"))
	}))
	defer server.Close()

	_, err := uploadImageToHost(context.Background(), server.Client(), imageHostConfig{
		APIURL: server.URL, APIKey: "secret",
	}, "image.png", "image/png", []byte("image"))
	if err == nil {
		t.Fatal("provider error was accepted")
	}
	if strings.Contains(err.Error(), "credential") || strings.Contains(err.Error(), "provider says") {
		t.Fatalf("provider response leaked through error: %v", err)
	}
}

func TestUploadImageToHostLimitsResponseAndRejectsUnsafeURL(t *testing.T) {
	t.Run("response limit", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("x", int(maxImageHostResponseBytes+1))))
		}))
		defer server.Close()
		if _, err := uploadImageToHost(context.Background(), server.Client(), imageHostConfig{APIURL: server.URL, APIKey: "secret"}, "image.png", "image/png", []byte("image")); err == nil {
			t.Fatal("oversized response was accepted")
		}
	})

	t.Run("unsafe returned URL", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"status":true,"data":{"url":"javascript:alert(1)"}}`)
		}))
		defer server.Close()
		if _, err := uploadImageToHost(context.Background(), server.Client(), imageHostConfig{APIURL: server.URL, APIKey: "secret"}, "image.png", "image/png", []byte("image")); err == nil {
			t.Fatal("unsafe returned URL was accepted")
		}
	})
}
