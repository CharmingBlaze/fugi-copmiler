// Command fuji-lsp implements the Language Server Protocol for Fuji over stdio.
package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/fuji/compiler/internal/lsp"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.uber.org/zap"
)

func main() {
	logger := zap.NewNop()
	stream := jsonrpc2.NewStream(rwc{os.Stdin, os.Stdout})
	conn := jsonrpc2.NewConn(stream)

	srv := lsp.NewServer()
	client := protocol.ClientDispatcher(conn, logger.Named("client"))
	srv.SetClient(client)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctx = protocol.WithClient(ctx, client)

	conn.Go(ctx, protocol.Handlers(
		protocol.ServerHandler(srv, jsonrpc2.MethodNotFoundHandler),
	))

	<-conn.Done()
	if err := conn.Err(); err != nil && err != io.EOF {
		os.Exit(1)
	}
}

type rwc struct {
	r *os.File
	w *os.File
}

func (s rwc) Read(p []byte) (int, error)  { return s.r.Read(p) }
func (s rwc) Write(p []byte) (int, error) { return s.w.Write(p) }
func (s rwc) Close() error {
	_ = s.r.Close()
	return s.w.Close()
}
