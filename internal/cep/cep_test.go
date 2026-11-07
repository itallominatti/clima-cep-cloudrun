package cep

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsValid(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"01001000", true},
		{"29902555", true},
		{"", false},
		{"0100100", false},   // 7 dígitos
		{"010010000", false}, // 9 dígitos
		{"01001-000", false}, // hífen
		{"0100100a", false},
		{" 1001000", false},
		{"０1001000", false}, // dígito unicode de largura total
	}
	for _, tt := range tests {
		if got := IsValid(tt.in); got != tt.want {
			t.Errorf("IsValid(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func newServer(t *testing.T, status int, body string) (*httptest.Server, *string) {
	t.Helper()
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &gotPath
}

func TestLookupSuccess(t *testing.T) {
	srv, path := newServer(t, http.StatusOK, `{"cep":"01001-000","localidade":"São Paulo","uf":"SP","estado":"São Paulo"}`)

	loc, err := NewViaCEPClient(srv.URL, srv.Client()).Lookup(context.Background(), "01001000")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *path != "/ws/01001000/json/" {
		t.Errorf("path = %q", *path)
	}
	want := Location{City: "São Paulo", State: "São Paulo", UF: "SP"}
	if loc != want {
		t.Errorf("loc = %+v, want %+v", loc, want)
	}
}

func TestLookupNotFound(t *testing.T) {
	for name, body := range map[string]string{
		"erro string":  `{"erro":"true"}`,
		"erro boolean": `{"erro":true}`,
		"sem cidade":   `{"cep":"99999-999","localidade":""}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := newServer(t, http.StatusOK, body)
			_, err := NewViaCEPClient(srv.URL, srv.Client()).Lookup(context.Background(), "99999999")
			if !errors.Is(err, ErrZipcodeNotFound) {
				t.Fatalf("err = %v, want ErrZipcodeNotFound", err)
			}
		})
	}
}

func TestLookupInvalidFormatSkipsRequest(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer srv.Close()

	_, err := NewViaCEPClient(srv.URL, srv.Client()).Lookup(context.Background(), "123")
	if !errors.Is(err, ErrInvalidZipcode) {
		t.Fatalf("err = %v, want ErrInvalidZipcode", err)
	}
	if called {
		t.Error("ViaCEP should not be called for an invalid zipcode")
	}
}

func TestLookupUpstreamStatus(t *testing.T) {
	tests := []struct {
		status  int
		wantErr error
	}{
		{http.StatusBadRequest, ErrInvalidZipcode},
		{http.StatusNotFound, ErrZipcodeNotFound},
		{http.StatusInternalServerError, nil}, // erro genérico
	}
	for _, tt := range tests {
		srv, _ := newServer(t, tt.status, `{}`)
		_, err := NewViaCEPClient(srv.URL, srv.Client()).Lookup(context.Background(), "01001000")
		if err == nil {
			t.Fatalf("status %d: expected error", tt.status)
		}
		if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
			t.Errorf("status %d: err = %v, want %v", tt.status, err, tt.wantErr)
		}
		if tt.wantErr == nil && (errors.Is(err, ErrInvalidZipcode) || errors.Is(err, ErrZipcodeNotFound)) {
			t.Errorf("status %d: got domain error %v, want generic error", tt.status, err)
		}
	}
}

func TestLookupMalformedJSON(t *testing.T) {
	srv, _ := newServer(t, http.StatusOK, `{not json`)
	if _, err := NewViaCEPClient(srv.URL, srv.Client()).Lookup(context.Background(), "01001000"); err == nil {
		t.Fatal("expected decode error")
	}
}
