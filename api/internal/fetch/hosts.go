package fetch

import (
	"context"
	"sync"
	"time"
)

const sameHostDelay = time.Second

type hostGate struct {
	mu    sync.Mutex
	hosts map[string]*hostTurn
}

type hostTurn struct {
	held    chan struct{}
	waiting int
}

func newHostGate() *hostGate {
	return &hostGate{hosts: map[string]*hostTurn{}}
}

func (g *hostGate) wait(ctx context.Context, host string) (func(), error) {
	g.mu.Lock()
	turn := g.hosts[host]
	if turn == nil {
		turn = &hostTurn{held: make(chan struct{}, 1)}
		g.hosts[host] = turn
	}
	turn.waiting++
	g.mu.Unlock()

	select {
	case turn.held <- struct{}{}:
		return func() {
			time.AfterFunc(sameHostDelay, func() {
				<-turn.held
				g.leave(host, turn)
			})
		}, nil
	case <-ctx.Done():
		g.leave(host, turn)
		return nil, ctx.Err()
	}
}

func (g *hostGate) leave(host string, turn *hostTurn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	turn.waiting--
	if turn.waiting == 0 {
		delete(g.hosts, host)
	}
}
