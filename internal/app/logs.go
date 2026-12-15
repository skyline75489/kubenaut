package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/skyline75489/kubenaut/internal/kube"
)

func (a *App) stopLogStream() {
	a.logStreamMu.Lock()
	cancel := a.logStreamCancel
	a.logStreamCancel = nil
	a.logStreamSeq++
	stopSeq := a.logStreamSeq
	a.logStreamMu.Unlock()

	if cancel != nil {
		cancel()
		a.postUI(func() {
			a.logStreamMu.Lock()
			same := a.logStreamSeq == stopSeq
			a.logStreamMu.Unlock()
			if same {
				a.podStreamLive.Set(false)
				a.podLogsLoading.Set(false)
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
	container := a.podContainer.Peek()
	tail, err := strconv.Atoi(a.podTail.Peek())
	if err != nil || tail <= 0 {
		tail = 200
	}
	prev := a.podPrevLogs.Peek()
	timestamps := a.podTimestamps.Peek()
	follow := a.podFollow.Peek() && !prev

	a.logStreamMu.Lock()
	a.logStreamSeq++
	seq := a.logStreamSeq
	var streamCtx context.Context
	if follow {
		var cancel context.CancelFunc
		streamCtx, cancel = context.WithCancel(context.Background())
		a.logStreamCancel = cancel
	}
	a.logStreamMu.Unlock()

	gen := a.contextGen.Load()
	client := a.client
	isCurrentSeq := func() bool {
		a.logStreamMu.Lock()
		defer a.logStreamMu.Unlock()
		return a.logStreamSeq == seq && a.contextGen.Load() == gen
	}

	if follow {
		a.podLogs.Set("")
		a.podLogsLoading.Set(true)
		a.podStreamLive.Set(true)
		go func() {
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
								a.podLogsLoading.Set(false)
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
						a.podLogsLoading.Set(false)
						a.podLogs.Set(kube.AppendRollingLog("", chunk, kube.MaxStreamingLogBytes))
						return
					}
					a.podLogs.Set(kube.AppendRollingLog(a.podLogs.Peek(), chunk, kube.MaxStreamingLogBytes))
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
				a.podLogsLoading.Set(false)
				a.podStreamLive.Set(false)
				if logTerm == nil {
					if err != nil {
						if firstChunk {
							a.podLogs.Set("Error streaming logs: " + err.Error())
						} else {
							a.podLogs.Set(kube.AppendRollingLog(a.podLogs.Peek(), "\n[stream ended: "+err.Error()+"]\n", kube.MaxStreamingLogBytes))
						}
					} else if firstChunk {
						a.podLogs.Set("(no log output)")
					}
				}
			})
		}()
		return
	}

	a.podLogs.Set("")
	a.podLogsLoading.Set(true)
	go func() {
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
					a.podLogsLoading.Set(false)
				}
			})
			return
		}
		a.postUI(func() {
			if isCurrentSeq() {
				a.podLogsLoading.Set(false)
				a.podLogs.Set(text)
			}
		})
	}()
}
