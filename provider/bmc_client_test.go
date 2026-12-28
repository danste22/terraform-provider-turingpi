package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBMCClient_GetJSONAndProblem(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bmc/about" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("missing bearer token")
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"api": "1.0", "firmware": "2.59.0"})
	}))
	defer server.Close()

	client := &BMCClient{Endpoint: server.URL, Token: "tok", HTTP: server.Client()}
	var about map[string]string
	if err := client.GetJSON(context.Background(), "/api/bmc/about", nil, &about); err != nil {
		t.Fatal(err)
	}
	if about["firmware"] != "2.59.0" {
		t.Fatalf("about = %#v", about)
	}
}

func TestBMCClient_ProblemJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(Problem{Title: "Bad Request", Status: 400, Detail: "not a hostname"})
	}))
	defer server.Close()

	client := &BMCClient{Endpoint: server.URL, Token: "tok", HTTP: server.Client()}
	err := client.PostJSON(context.Background(), "/api/bmc/hostname", map[string]string{"name": "hive bmc"}, nil)
	if err == nil {
		t.Fatal("expected problem error")
	}
	if got := err.Error(); got != "not a hostname" {
		t.Fatalf("error = %q", got)
	}
}

func TestBMCClient_NoContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := &BMCClient{Endpoint: server.URL, Token: "tok", HTTP: server.Client()}
	if err := client.PostForm(context.Background(), "/api/bmc/reload", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestBMCClient_Logout(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bmc/logout" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := &BMCClient{Endpoint: server.URL, Token: "tok", HTTP: server.Client()}
	if err := logout(context.Background(), client); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("logout was not called")
	}
}

func TestBMCClient_LoginUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("wrong password"))
	}))
	defer server.Close()

	_, err := authenticate(context.Background(), server.Client(), server.URL, "root", "bad")
	if err == nil {
		t.Fatal("expected 401")
	}
}
