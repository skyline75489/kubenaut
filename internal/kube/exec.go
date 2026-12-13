package kube

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"k8s.io/apimachinery/pkg/util/httpstream"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
)

type termSizeQueue struct {
	ch   chan remotecommand.TerminalSize
	done <-chan struct{}
}

func newTermSizeQueue(done <-chan struct{}) *termSizeQueue {
	q := &termSizeQueue{
		ch:   make(chan remotecommand.TerminalSize, 1),
		done: done,
	}
	q.Push(80, 24)
	return q
}

func (q *termSizeQueue) Push(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	sz := remotecommand.TerminalSize{
		Width:  uint16(cols),
		Height: uint16(rows),
	}
	for {
		select {
		case q.ch <- sz:
			return
		default:
			select {
			case <-q.ch:
			default:
			}
		}
	}
}

func (q *termSizeQueue) Next() *remotecommand.TerminalSize {
	select {
	case <-q.done:
		return nil
	case sz, ok := <-q.ch:
		if !ok {
			return nil
		}
		return &sz
	}
}

// PodExecConn bridges Kubernetes pods/exec (WebSocket v5 + SPDY fallback) to mygo/plugins/terminal's Conn.
type PodExecConn struct {
	stdinW    *io.PipeWriter
	stdoutR   *io.PipeReader
	sizeQueue *termSizeQueue
	cancel    context.CancelFunc
	done      chan struct{}
	closeOnce sync.Once
}

func (c *PodExecConn) Read(p []byte) (int, error)  { return c.stdoutR.Read(p) }
func (c *PodExecConn) Write(p []byte) (int, error) { return c.stdinW.Write(p) }

func (c *PodExecConn) Resize(cols, rows int) error {
	c.sizeQueue.Push(cols, rows)
	return nil
}

func (c *PodExecConn) Close() error {
	c.closeOnce.Do(func() {
		c.cancel()
		_ = c.stdinW.Close()
	})
	return nil
}

func shellCommandArgs(shellProfile string) []string {
	switch strings.TrimSpace(shellProfile) {
	case "/bin/bash":
		return []string{"/bin/bash"}
	case "/bin/sh":
		return []string{"/bin/sh"}
	case "/bin/ash":
		return []string{"/bin/ash"}
	case "pwsh":
		return []string{"pwsh"}
	case "cmd.exe":
		return []string{"cmd.exe"}
	default:
		return []string{"/bin/sh", "-c", "export TERM=xterm-256color; if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"}
	}
}

func buildExecURL(host, namespace, pod, container string, cmd []string) (*url.URL, error) {
	base, err := url.Parse(strings.TrimRight(host, "/"))
	if err != nil {
		return nil, err
	}
	base.Path = strings.TrimRight(base.Path, "/") + fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/exec",
		url.PathEscape(namespace), url.PathEscape(pod))

	q := url.Values{}
	q.Set("stdin", "true")
	q.Set("stdout", "true")
	q.Set("stderr", "true")
	q.Set("tty", "true")
	if container != "" {
		q.Set("container", container)
	}
	for _, arg := range cmd {
		q.Add("command", arg)
	}
	base.RawQuery = q.Encode()
	return base, nil
}

func newPodExecExecutor(restCfg *rest.Config, execURL *url.URL) (remotecommand.Executor, error) {
	spdyExec, err := remotecommand.NewSPDYExecutor(restCfg, http.MethodPost, execURL)
	if err != nil {
		return nil, err
	}
	wsExec, wsErr := remotecommand.NewWebSocketExecutor(restCfg, http.MethodGet, execURL.String())
	if wsErr != nil {
		return spdyExec, nil
	}
	return remotecommand.NewFallbackExecutor(wsExec, spdyExec, func(err error) bool {
		return httpstream.IsUpgradeFailure(err) || httpstream.IsHTTPSProxyError(err)
	})
}

func StartPodExec(
	parentCtx context.Context,
	client *Client,
	namespace, pod, container, shellProfile string,
	onExit func(err error),
) (*PodExecConn, error) {
	if client == nil {
		return nil, fmt.Errorf("no Kubernetes client configured")
	}
	restCfg, err := client.RestConfig()
	if err != nil {
		return nil, err
	}
	cmdArgs := shellCommandArgs(shellProfile)
	execURL, err := buildExecURL(restCfg.Host, namespace, pod, container, cmdArgs)
	if err != nil {
		return nil, err
	}
	executor, err := newPodExecExecutor(restCfg, execURL)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	sq := newTermSizeQueue(done)

	conn := &PodExecConn{
		stdinW:    stdinW,
		stdoutR:   stdoutR,
		sizeQueue: sq,
		cancel:    cancel,
		done:      done,
	}

	go func() {
		defer close(done)
		streamErr := executor.StreamWithContext(ctx, remotecommand.StreamOptions{
			Stdin:             stdinR,
			Stdout:            stdoutW,
			Stderr:            stdoutW,
			Tty:               true,
			TerminalSizeQueue: sq,
		})
		if streamErr != nil && ctx.Err() == nil {
			_, _ = fmt.Fprintf(stdoutW, "\r\n\x1b[31m[exec error: %v]\x1b[0m\r\n", streamErr)
		}
		_ = stdoutW.Close()
		_ = stdinW.Close()
		if onExit != nil {
			if ctx.Err() != nil {
				onExit(nil)
			} else {
				onExit(streamErr)
			}
		}
	}()

	return conn, nil
}
