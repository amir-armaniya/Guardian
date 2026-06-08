package proxy

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"time"

	"guardian/internal/risk"
	"guardian/internal/snapshot"
	"guardian/internal/store"
)

// Config controls proxy behavior.
type Config struct {
	ListenAddr string
	Timeout    time.Duration
}

// Proxy is the main guardian proxy server.
type Proxy struct {
	cfg       Config
	engine    snapshot.Engine
	store     store.Store
	evaluator risk.Evaluator
	logger    *slog.Logger
}

// New creates a new Proxy.
func New(cfg Config, eng snapshot.Engine, st store.Store, evaluator risk.Evaluator, logger *slog.Logger) *Proxy {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:8081"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &Proxy{
		cfg:      cfg,
		engine:   eng,
		store:    st,
		evaluator: evaluator,
		logger:   logger,
	}
}

// ListenAndServe starts the proxy server.
func (p *Proxy) ListenAndServe(ctx context.Context) error {
	server := &http.Server{
		Addr:         p.cfg.ListenAddr,
		Handler:      p.handler(),
		ReadTimeout:  p.cfg.Timeout,
		WriteTimeout: p.cfg.Timeout,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	p.logger.Info("proxy starting", "addr", p.cfg.ListenAddr)
	return server.ListenAndServe()
}

func (p *Proxy) handler() http.Handler {
	director := func(req *http.Request) {
		// Keep original request URL intact for proxying.
		// httputil.ReverseProxy will use req.URL.
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}
	rp := &httputil.ReverseProxy{
		Director:  director,
		Transport: transport,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			HealthHandler(w, r)
			return
		}

		reqDesc := risk.Request{
			Method:  r.Method,
			URL:     r.URL.String(),
			Headers: map[string]string{},
		}
		for k, v := range r.Header {
			if len(v) > 0 {
				reqDesc.Headers[k] = v[0]
			}
		}

		decision := p.evaluator.Evaluate(reqDesc)
		if !decision.Allow {
			p.logger.Warn("request blocked", "method", r.Method, "url", r.URL.String(), "reason", decision.Reason, "rule", decision.MatchedRuleName)
			http.Error(w, "blocked by guardian: "+decision.Reason, http.StatusForbidden)
			return
		}

		if decision.RequireSnapshot {
			if p.engine == nil || p.store == nil {
				http.Error(w, "guardian misconfigured: snapshot engine/store missing", http.StatusInternalServerError)
				return
			}
			snap, err := p.engine.Create("auto-proxy")
			if err != nil {
				p.logger.Error("snapshot create failed", "error", err)
				http.Error(w, "internal guardian error", http.StatusInternalServerError)
				return
			}
			if err := p.store.SaveSnapshot(store.SnapshotRecord{
				ID:        snap.ID,
				Path:      snap.Path,
				CreatedAt: snap.CreatedAt,
				Reason:    snap.Reason,
				ReadOnly:  snap.ReadOnly,
			}); err != nil {
				p.logger.Error("save snapshot failed", "error", err)
			}
			p.logger.Info("snapshot created", "id", snap.ID, "path", snap.Path)
		}

		rp.ServeHTTP(w, r)
	})
}

// Simple health endpoint helper (optional usage).
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, "ok")
}
