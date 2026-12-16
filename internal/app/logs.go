package app

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/skyline75489/kubenaut/internal/kube"
)

type podLogState struct {
	container  *ui.Signal[string]
	tail       *ui.Signal[string]
	prev       *ui.Signal[bool]
	timestamps *ui.Signal[bool]
	follow     *ui.Signal[bool]
	streamLive *ui.Signal[bool]
	loading    *ui.Signal[bool]
	loaded     string
	text       *ui.Signal[string]
	find       *ui.Signal[string]
	findStatus *ui.Signal[terminal.SearchStatus]
	findEl     ui.Element

	termMu       sync.Mutex
	term         *terminal.Terminal
	termConn     *readOnlyLogConn
	termID       *ui.Signal[int]
	streamMu     sync.Mutex
	streamCancel context.CancelFunc
	streamSeq    uint64
}

func newPodLogState() podLogState {
	return podLogState{
		container:  ui.NewSignal(""),
		tail:       ui.NewSignal("200"),
		prev:       ui.NewSignal(false),
		timestamps: ui.NewSignal(false),
		follow:     ui.NewSignal(false),
		streamLive: ui.NewSignal(false),
		loading:    ui.NewSignal(false),
		text:       ui.NewSignal(""),
		find:       ui.NewSignal(""),
		findStatus: ui.NewSignal(terminal.SearchStatus{}),
		termID:     ui.NewSignal(0),
	}
}

func (l *podLogState) currentTerm() *terminal.Terminal {
	l.termMu.Lock()
	defer l.termMu.Unlock()
	return l.term
}

func (a *App) stopLogStream() {
	a.logs.streamMu.Lock()
	cancel := a.logs.streamCancel
	a.logs.streamCancel = nil
	a.logs.streamSeq++
	stopSeq := a.logs.streamSeq
	a.logs.streamMu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() {
			a.logs.streamMu.Lock()
			same := a.logs.streamSeq == stopSeq
			a.logs.streamMu.Unlock()
			if same {
				a.logs.streamLive.Set(false)
				a.logs.loading.Set(false)
			}
		})
	}
}

func (a *App) loadPodLogs() {
	a.stopLogStream()
	if a.client == nil {
		return
	}
	ins := a.inspector.Peek()
	if !ins.Open || ins.Kind != "Pod" {
		return
	}
	container := a.logs.container.Peek()
	tail, err := strconv.Atoi(a.logs.tail.Peek())
	if err != nil || tail <= 0 {
		tail = 200
	}
	prev := a.logs.prev.Peek()
	timestamps := a.logs.timestamps.Peek()
	follow := a.logs.follow.Peek() && !prev

	a.logs.streamMu.Lock()
	a.logs.streamSeq++
	seq := a.logs.streamSeq
	var streamCtx context.Context
	if follow {
		var cancel context.CancelFunc
		streamCtx, cancel = context.WithCancel(context.Background())
		a.logs.streamCancel = cancel
	}
	a.logs.streamMu.Unlock()

	gen := a.contextGen.Load()
	client := a.client
	isCurrentSeq := func() bool {
		a.logs.streamMu.Lock()
		defer a.logs.streamMu.Unlock()
		return a.logs.streamSeq == seq && a.contextGen.Load() == gen
	}

	if follow {
		a.logs.text.Set("")
		a.logs.loading.Set(true)
		a.logs.streamLive.Set(true)
		a.safeGo("pod-logs-stream", func() {
			logTerm := a.resetLogTerminal()
			if !isCurrentSeq() {
				if logTerm != nil {
					a.postUI(a.closeLogTerminal)
				}
				return
			}
			firstChunk := true
			prevCR := false
			err := client.StreamPodLogs(streamCtx, ins.Namespace, ins.Name, container, tail, false, timestamps, func(chunk string) {
				if !isCurrentSeq() {
					return
				}
				if logTerm != nil {
					if norm := normalizeLogChunkForVT([]byte(chunk), &prevCR); len(norm) > 0 {
						logTerm.Feed(norm)
					}
					if firstChunk {
						firstChunk = false
						a.postUI(func() {
							if isCurrentSeq() {
								a.logs.loading.Set(false)
							}
						})
					}
					return
				}
				a.postUI(func() {
					if !isCurrentSeq() {
						return
					}
					if firstChunk {
						firstChunk = false
						a.logs.loading.Set(false)
						a.logs.text.Set(kube.AppendRollingLog("", chunk, kube.MaxStreamingLogBytes))
						return
					}
					a.logs.text.Set(kube.AppendRollingLog(a.logs.text.Peek(), chunk, kube.MaxStreamingLogBytes))
				})
			})
			if logTerm != nil && isCurrentSeq() {
				if err != nil {
					if firstChunk {
						logTerm.Feed(normalizeLogChunkForVT([]byte("Error streaming logs: "+err.Error()+"\n"), &prevCR))
					} else {
						logTerm.Feed(normalizeLogChunkForVT([]byte("\n[stream ended: "+err.Error()+"]\n"), &prevCR))
					}
				} else if firstChunk {
					logTerm.Feed([]byte("(no log output)\r\n"))
				}
			}
			a.postUI(func() {
				if !isCurrentSeq() {
					return
				}
				a.logs.loading.Set(false)
				a.logs.streamLive.Set(false)
				if logTerm == nil {
					if err != nil {
						if firstChunk {
							a.logs.text.Set("Error streaming logs: " + err.Error())
						} else {
							a.logs.text.Set(kube.AppendRollingLog(a.logs.text.Peek(), "\n[stream ended: "+err.Error()+"]\n", kube.MaxStreamingLogBytes))
						}
					} else if firstChunk {
						a.logs.text.Set("(no log output)")
					}
				}
			})
		})
		return
	}

	a.logs.text.Set("")
	a.logs.loading.Set(true)
	a.safeGo("pod-logs-fetch", func() {
		logTerm := a.resetLogTerminal()
		if !isCurrentSeq() {
			if logTerm != nil {
				a.postUI(a.closeLogTerminal)
			}
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		logs, err := client.FetchPodLogsWithOpts(ctx, ins.Namespace, ins.Name, container, tail, prev, timestamps)
		if !isCurrentSeq() {
			return
		}
		text := logs
		if err != nil {
			text = "Error fetching logs: " + err.Error()
		} else if strings.TrimSpace(logs) == "" {
			text = "(no log output)"
		}
		if logTerm != nil {
			prevCR := false
			logTerm.Feed(normalizeLogChunkForVT([]byte(text), &prevCR))
			a.postUI(func() {
				if isCurrentSeq() {
					a.logs.loading.Set(false)
				}
			})
			return
		}
		a.postUI(func() {
			if isCurrentSeq() {
				a.logs.loading.Set(false)
				a.logs.text.Set(text)
			}
		})
	})
}
