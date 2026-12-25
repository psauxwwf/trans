package trans

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := f(req)
	if resp != nil {
		resp.Request = req
	}
	return resp, err
}

func newResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestTranslate(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantLang string
		want     []string
		wantErr  string
	}{
		{
			name:     "success",
			status:   http.StatusOK,
			body:     `[[["Привет","Hello",null,null,10]],null,"en"]`,
			wantLang: "en",
			want:     []string{"Привет"},
		},
		{
			name:     "multiple chunks",
			status:   http.StatusOK,
			body:     `[[["Первая","First",null,null,10],["Вторая","Second",null,null,10]],null,"en"]`,
			wantLang: "en",
			want:     []string{"Первая", "Вторая"},
		},
		{
			name:    "rate limited html",
			status:  http.StatusTooManyRequests,
			body:    `<html><head><title>Sorry...</title></head></html>`,
			wantErr: "unexpected http status 429 Too Many Requests",
		},
		{
			name:    "invalid json",
			status:  http.StatusOK,
			body:    `<html>`,
			wantErr: "failed to parse json",
		},
		{
			name:    "invalid root",
			status:  http.StatusOK,
			body:    `{}`,
			wantErr: "invalid json",
		},
		{
			name:    "missing detected language",
			status:  http.StatusOK,
			body:    `[[["Привет","Hello",null,null,10]],null,1]`,
			wantErr: "failed to detect lang",
		},
		{
			name:    "invalid translations field",
			status:  http.StatusOK,
			body:    `[null,null,"en"]`,
			wantErr: "invalid translate field",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &http.Client{
				Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return newResponse(tt.status, tt.body), nil
				}),
			}
			tr := New("ru", client)

			lang, got, err := tr.Translate(context.Background(), "Hello")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if lang != tt.wantLang {
				t.Fatalf("lang = %q, want %q", lang, tt.wantLang)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestTranslateRequest(t *testing.T) {
	var got *http.Request
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			got = req
			return newResponse(http.StatusOK, `[[["Привет","Hello",null,null,10]],null,"en"]`), nil
		}),
	}
	tr := New("de", client)

	if _, _, err := tr.Translate(context.Background(), "Hello, world", "en"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	query := got.URL.Query()
	want := map[string]string{
		"client": "dict-chrome-ex",
		"sl":     "en",
		"tl":     "de",
		"dt":     "t",
		"q":      "Hello, world",
	}
	for key, value := range want {
		if actual := query.Get(key); actual != value {
			t.Errorf("%s = %q, want %q", key, actual, value)
		}
	}
}

func TestTranslateCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, req.Context().Err()
		}),
	}
	tr := New("ru", client)

	_, _, err := tr.Translate(ctx, "Hello")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
