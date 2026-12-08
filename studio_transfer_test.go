package bibleit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStudioTransferResponseValidation(t *testing.T) {
	id := "00000000-0000-0000-0000-000000000001"
	ref := StudioTransfer{StudioWriteIntent{id, "ticket"}, id}
	for _, body := range []string{`{}`, `{"result_state":"applied","applied":true,"terminal":true,"id":"00000000-0000-0000-0000-000000000001","revision":1}`, `{"result_state":"applied_receipt_expired","applied":false,"terminal":true,"replayed":true}`} {
		c, _ := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != ServerEndpoint+"/oauth/mcp/broadcast/commit_setup_transfer" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer oa_fixture" {
				t.Fatal("unexpected request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})})
		if _, err := c.CommitStudioTransfer(t.Context(), ref); !errors.Is(err, ErrStudioCommitUnknown) {
			t.Fatal("accepted invalid receipt")
		}
	}
	c, _ := NewStudioTransferClient("oa_fixture", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })})
	if _, err := c.AppendStudioTransfer(t.Context(), ref, 1023, []byte("ab")); err == nil {
		t.Fatal("oversized chunk")
	}
	if _, err := c.BeginStudioTransfer(t.Context(), StudioWriteIntent{}); err == nil {
		t.Fatal("invalid intent")
	}
}

// TestStudioTransferJoinedBackend runs only against the private disposable
// Common Test fixture. The backend independently counts drafts and receipts.
func TestStudioTransferJoinedBackend(t *testing.T) {
	dir := os.Getenv("BIBLEIT_MCP_SETUP_TRANSFER_PROBE_DIR")
	if dir == "" {
		t.Skip("requires disposable backend")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal("invalid fixture directory")
	}
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal("missing fixture")
	}
	var f struct {
		Issuer, Original, Independent string
		Organization                  string `json:"organization_id"`
	}
	if json.Unmarshal(b, &f) != nil || f.Original == f.Independent {
		t.Fatal("invalid fixture")
	}
	upstream, e := url.Parse(f.Issuer)
	if e != nil || upstream.Scheme != "http" || upstream.Hostname() != "127.0.0.1" || upstream.Port() == "" || upstream.User != nil || upstream.Path != "/oauth/mcp" || upstream.RawQuery != "" {
		t.Fatal("expected loopback fixture")
	}
	t.Cleanup(func() {
		marker, _ := json.Marshal(map[string]bool{"passed": !t.Failed()})
		path := filepath.Join(dir, "done.json")
		if os.WriteFile(path+".tmp", marker, 0600) != nil || os.Rename(path+".tmp", path) != nil {
			t.Error("could not signal fixture")
		}
	})
	upstream.Path = ""
	var commits atomic.Int32
	first := make(chan string, 1)
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	direct := &http.Transport{}
	defer direct.CloseIdleConnections()
	proxy.Transport = direct
	proxy.ModifyResponse = func(r *http.Response) error {
		if strings.HasSuffix(r.Request.URL.Path, "/commit_setup_transfer") && commits.Add(1) == 1 {
			defer r.Body.Close()
			var receipt StudioTransferReceipt
			if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&receipt) != nil || !receipt.Applied || receipt.Replayed || !studioID.MatchString(receipt.ID) {
				t.Error("unexpected first commit receipt")
			} else {
				first <- receipt.ID
			}
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = upstream.Host; proxy.ServeHTTP(w, r) }))
	defer srv.Close()
	local, _ := url.Parse(srv.URL)
	newClient := func(token string) *StudioTransferClient {
		h := &http.Client{Timeout: 10 * time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Scheme != "https" || r.URL.Host != "bibleit.app" || !strings.HasPrefix(r.URL.Path, "/oauth/mcp/broadcast/") {
				return nil, errors.New("unexpected SDK destination")
			}
			req := r.Clone(r.Context())
			req.URL.Host = local.Host
			req.URL.Scheme = local.Scheme
			req.Host = local.Host
			return direct.RoundTrip(req)
		})}
		c, err := NewStudioTransferClient(token, h)
		if err != nil {
			t.Fatal("client setup")
		}
		return c
	}
	c := newClient(f.Original)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	payload := []byte(`{"name":"Synthetic draft"}`)
	p, err := c.PrepareStudioTransfer(ctx, f.Organization, payload)
	if err != nil {
		t.Fatal("prepare", err)
	}
	intent := StudioWriteIntent{f.Organization, p.RequestID}
	progress, err := c.BeginStudioTransfer(ctx, intent)
	if err != nil {
		t.Fatal("begin", err)
	}
	ref := StudioTransfer{intent, progress.TransferID}
	if _, err := newClient(f.Independent).InspectStudioTransfer(ctx, ref); err == nil {
		t.Fatal("second grant accepted")
	}
	for _, offset := range []int{0, 0, 5} {
		chunk := payload[:5]
		if offset == 5 {
			chunk = payload[5:]
		}
		if _, err = c.AppendStudioTransfer(ctx, ref, offset, chunk); err != nil {
			t.Fatal("append", err)
		}
	}
	if progress, err = c.InspectStudioTransfer(ctx, ref); err != nil || progress.ReceivedBytes != len(payload) {
		t.Fatal("inspect", err)
	}
	if _, err = c.CommitStudioTransfer(ctx, ref); !errors.Is(err, ErrStudioCommitUnknown) || commits.Load() != 1 {
		t.Fatal("missing uncertain outcome or implicit retry")
	}
	status, err := c.StudioTransferStatus(ctx, intent)
	if err != nil || !status.Applied || !status.Terminal {
		t.Fatal("reconciliation failed")
	}
	replay, err := c.CommitStudioTransfer(ctx, ref)
	if err != nil || !replay.Replayed || replay.Revision != 1 || commits.Load() != 2 {
		t.Fatal("replay failed")
	}
	select {
	case id := <-first:
		if replay.ID != id {
			t.Fatal("draft changed")
		}
	default:
		t.Fatal("no dropped commit response")
	}
	if err := c.AbortStudioTransfer(ctx, ref); err != nil {
		t.Fatal("abort", err)
	}
}
