package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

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
		// Best-effort cleanup: Close only terminates the stdin pipe.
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

func validatePodRunningForExec(ctx context.Context, client *Client, namespace, pod, container string) error {
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	path := fmt.Sprintf("/api/v1/namespaces/%s/pods/%s", url.PathEscape(namespace), url.PathEscape(pod))
	body, err := client.do(checkCtx, http.MethodGet, path)
	if err != nil {
		// If the user lacks GET permission on pods but has pods/exec RBAC, let the API server decide.
		if strings.Contains(err.Error(), "HTTP 403") {
			return nil
		}
		return err
	}
	var podObj struct {
		Metadata struct {
			DeletionTimestamp *time.Time `json:"deletionTimestamp"`
		} `json:"metadata"`
		Status struct {
			Phase             string `json:"phase"`
			Reason            string `json:"reason"`
			ContainerStatuses []struct {
				Name  string `json:"name"`
				State struct {
					Running *struct{} `json:"running"`
					Waiting *struct {
						Reason string `json:"reason"`
					} `json:"waiting"`
					Terminated *struct {
						Reason string `json:"reason"`
					} `json:"terminated"`
				} `json:"state"`
			} `json:"containerStatuses"`
		} `json:"status"`
	}
	if err := json.Unmarshal(body, &podObj); err != nil {
		// If the pod status document cannot be parsed, let the API server
		// validate the exec request instead of blocking on missing fields.
		return nil
	}
	if podObj.Metadata.DeletionTimestamp != nil {
		return fmt.Errorf("pod %s/%s is not running (status: Terminating)", namespace, pod)
	}
	phase := podObj.Status.Phase
	if !strings.EqualFold(phase, "Running") {
		status := phase
		if podObj.Status.Reason != "" {
			status = podObj.Status.Reason
		}
		for _, cs := range podObj.Status.ContainerStatuses {
			if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
				status = cs.State.Waiting.Reason
				break
			}
			if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" {
				status = cs.State.Terminated.Reason
				break
			}
		}
		if status == "" {
			status = "Unknown"
		}
		return fmt.Errorf("pod %s/%s is not running (status: %s)", namespace, pod, status)
	}
	if len(podObj.Status.ContainerStatuses) > 0 {
		target := container
		if target == "" {
			target = podObj.Status.ContainerStatuses[0].Name
		}
		for _, cs := range podObj.Status.ContainerStatuses {
			if cs.Name != target {
				continue
			}
			if cs.State.Running == nil {
				reason := ""
				if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
					reason = cs.State.Waiting.Reason
				} else if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" {
					reason = cs.State.Terminated.Reason
				}
				if reason != "" {
					return fmt.Errorf("container %q in pod %s/%s is not running (%s)", cs.Name, namespace, pod, reason)
				}
				return fmt.Errorf("container %q in pod %s/%s is not running", cs.Name, namespace, pod)
			}
			break
		}
	}
	return nil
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
	if err := validatePodRunningForExec(parentCtx, client, namespace, pod, container); err != nil {
		return nil, err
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
		defer recoverGoroutine("pod-exec-stream")
		streamErr := executor.StreamWithContext(ctx, remotecommand.StreamOptions{
			Stdin:             stdinR,
			Stdout:            stdoutW,
			Stderr:            stdoutW,
			Tty:               true,
			TerminalSizeQueue: sq,
		})
		if streamErr != nil && ctx.Err() == nil {
			// Best-effort diagnostic line into the terminal stream; the pipe may
			// already be closed if the terminal detached.
			_, _ = fmt.Fprintf(stdoutW, "\r\n\x1b[31m[exec error: %v]\x1b[0m\r\n", streamErr)
		}
		// Best-effort pipe cleanup when the exec session ends.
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
