package eventloop

import (
	"container/list"
	"time"

	"github.com/t4chib4ne/tinygo-wasm-wasip2-netdev-driver/internal/wasi/io/poll"
)

type EventLoop interface {
	Start()
	Block(poll.Pollable) <-chan struct{}
}

func New() EventLoop {
	return &eventLoop{events: list.New(), interval: 10 * time.Millisecond}
}

type eventLoop struct {
	events   *list.List
	interval time.Duration
	started  bool
}

type event struct {
	pollable poll.Pollable
	ready    chan struct{}
}

func (el *eventLoop) Start() {
	if el.started {
		panic("eventLoop was started again")
	}
	el.started = true

	ticker := time.Tick(el.interval)

	go func() {
		for {
			<-ticker
			el.pollAll()
		}
	}()
}

// Takes ownership and drops the Pollable upon completion.
func (el *eventLoop) Block(pollable poll.Pollable) <-chan struct{} {
	ready := make(chan struct{})
	el.events.PushBack(event{pollable: pollable, ready: ready})
	return ready
}

func (el *eventLoop) pollAll() {
	elem := el.events.Front()
	for elem != nil {
		e := elem.Value.(event)

		// Remove the element from the list and let
		// Go decide if we yield.
		if e.pollable.Ready() {
			el.events.Remove(elem)
			e.pollable.ResourceDrop()
			close(e.ready)
		}

		elem = elem.Next()
	}
}
