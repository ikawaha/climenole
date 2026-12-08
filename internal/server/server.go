// Package server serves the notify service on HTTP: the REST API under
// /api/ (for the CLI and the hooks of Claude Code) and the MCP tools on /mcp.
// It listens on the loopback only, and refuses requests from web pages.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"

	goahttp "goa.design/goa/v3/http"
	goa "goa.design/goa/v3/pkg"

	genhttp "github.com/ikawaha/climenole/gen/http/notify/server"
	mcpnotifysvr "github.com/ikawaha/climenole/gen/jsonrpc/mcp_notify/server"
	mcpnotify "github.com/ikawaha/climenole/gen/mcp_notify"
	notify "github.com/ikawaha/climenole/gen/notify"
)

// DefaultAddr is the address climenole listens on.
const DefaultAddr = "127.0.0.1:7320"

var errMCPFailed = errors.New("the notification failed; see the log of climenole")

// New returns the handler of svc for the address addr.
func New(svc notify.Service, addr string) http.Handler {
	mux := goahttp.NewMuxer()
	eh := func(ctx context.Context, w http.ResponseWriter, err error) {
		slog.ErrorContext(ctx, "request failed", "error", err)
	}
	genhttp.Mount(mux, genhttp.New(notify.NewEndpoints(svc), mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, eh, nil))
	mcpEndpoints := mcpnotify.NewEndpoints(mcpnotify.NewMCPAdapter(notify.NewEndpoints(svc), &mcpnotify.MCPAdapterOptions{ErrorMapper: mcpError}))
	mcpnotifysvr.Mount(mux, mcpnotifysvr.New(mcpEndpoints, mux, goahttp.RequestDecoder, goahttp.ResponseEncoder, eh))

	root := http.NewServeMux()
	root.Handle("/api/", mux)
	root.Handle("/mcp", mux)
	root.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	return guard(addr, root)
}

// guard refuses the requests that do not come from this machine's programs:
// a Host that is not the address (DNS rebinding), and any Origin (a web page
// in a browser; the CLI, the hooks and Claude Code send none).
func guard(addr string, next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(addr)
	hosts := map[string]bool{addr: true, "localhost:" + port: true, "127.0.0.1:" + port: true, "[::1]:" + port: true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts[strings.ToLower(r.Host)] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Header.Get("Origin") != "" {
			http.Error(w, "requests from web pages are not taken", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mcpError passes the errors of the design to MCP clients as they are, and
// hides the others.
func mcpError(err error) error {
	var se *goa.ServiceError
	if errors.As(err, &se) && !se.Fault {
		return err
	}
	slog.Error("MCP request failed", "error", err)
	return errMCPFailed
}

// Listen listens on addr, which must be on the loopback.
func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("%s is not on the loopback: climenole takes requests only from this machine", addr)
	}
	return net.Listen("tcp", addr)
}

// Serve serves h on l until ctx ends.
func Serve(ctx context.Context, l net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
