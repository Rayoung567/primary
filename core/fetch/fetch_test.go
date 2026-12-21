package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseUserinfo(t *testing.T) {
	m := ParseUserinfo("upload=455727941; download=6174315083; total=1073741824000; expire=2218532293; bogus; x=y")
	if m.Upload != 455727941 || m.Download != 6174315083 || m.Total != 1073741824000 || m.Expire != 2218532293 {
		t.Errorf("%+v", m)
	}
	if m := ParseUserinfo("download=10"); m.Download != 10 || m.Total != 0 {
		t.Errorf("partial: %+v", m)
	}
	if m := ParseUserinfo(""); m != (ParseUserinfo("garbage")) {
		t.Errorf("empty: %+v", m)
	}
}

func TestParseHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Subscription-Userinfo", "upload=1; download=2; total=3; expire=4")
	h.Set("Profile-Update-Interval", "12")
	h.Set("Profile-Web-Page-Url", "https://panel.example.com")
	h.Set("Content-Disposition", "attachment; filename*=UTF-8''My%20Plan")
	m := ParseHeaders(h)
	if m.UpdateIntervalHours != 12 || m.WebPage != "https://panel.example.com" || m.Name != "My Plan" || m.Total != 3 {
		t.Errorf("%+v", m)
	}
	h.Set("Profile-Title", "base64:5rWL6K+V") // 测试
	if got := ParseHeaders(h).Name; got != "测试" {
		t.Errorf("profile-title = %q", got)
	}
}

func TestFetchSuccessAndETag(t *testing.T) {
	var gotUA, gotINM string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotINM = r.Header.Get("User-Agent"), r.Header.Get("If-None-Match")
		if gotINM == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Subscription-Userinfo", "total=100")
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	res, err := Fetch(context.Background(), srv.URL+"/sub?token=secret", Options{UserAgent: "test-ua"})
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Body) != "hello" || res.ETag != `"v1"` || res.Meta.Total != 100 || gotUA != "test-ua" {
		t.Errorf("res=%+v ua=%q", res, gotUA)
	}

	res, err = Fetch(context.Background(), srv.URL+"/sub?token=secret", Options{ETag: res.ETag})
	if err != nil {
		t.Fatal(err)
	}
	if !res.NotModified || res.ETag != `"v1"` || gotUA != DefaultUserAgent {
		t.Errorf("res=%+v ua=%q", res, gotUA)
	}
}

func TestFetchErrorsDoNotLeakToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusForbidden)
	}))
	url := srv.URL + "/sub?token=SECRET123"
	_, err := Fetch(context.Background(), url, Options{})
	if err == nil || strings.Contains(err.Error(), "SECRET123") || !strings.Contains(err.Error(), "403") {
		t.Errorf("status error = %v", err)
	}
	srv.Close()
	_, err = Fetch(context.Background(), url, Options{Timeout: time.Second})
	if err == nil || strings.Contains(err.Error(), "SECRET123") {
		t.Errorf("connection error = %v", err)
	}
}

func TestFetchValidation(t *testing.T) {
	for _, u := range []string{"file:///etc/passwd", "ftp://example.com/x", "http://", "::bad"} {
		if _, err := Fetch(context.Background(), u, Options{}); err == nil {
			t.Errorf("%q: expected error", u)
		}
	}
}

func TestFetchSizeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", 100)))
	}))
	defer srv.Close()
	if _, err := Fetch(context.Background(), srv.URL, Options{MaxBytes: 10}); err == nil {
		t.Error("expected size limit error")
	}
}
