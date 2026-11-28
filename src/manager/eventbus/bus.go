package eventbus

import (
	"mahjong/src/constant"
	"mahjong/src/domain/value"
)

const defaultCapacity = 4096

// Bus 是单张牌桌的事件日志；序号单调递增，容量满时淘汰最旧事件。
type Bus interface {
	Seq() int64
	Publish(kind constant.EventKind, payload value.EventPayload, at int64) value.Event
	Since(seq int64) []value.Event
}

type memoryBus struct {
	tableId  string
	capacity int
	seq      int64
	events   []value.Event
}

// New 创建指定牌桌的事件总线；capacity 非正时使用默认容量。
func New(tableId string, capacity int) Bus {
	if capacity <= 0 {
		capacity = defaultCapacity
	}
	return &memoryBus{tableId: tableId, capacity: capacity, events: make([]value.Event, 0, capacity)}
}

func (b *memoryBus) Seq() int64 {
	return b.seq
}

// Publish 追加一条事件并返回带序号的副本；调用方负责串行访问。
func (b *memoryBus) Publish(kind constant.EventKind, payload value.EventPayload, at int64) value.Event {
	b.seq++
	event := value.Event{
		TableId: b.tableId,
		Seq:     b.seq,
		Kind:    kind,
		At:      at,
		Payload: payload,
	}
	b.events = append(b.events, event)
	if len(b.events) > b.capacity {
		overflow := len(b.events) - b.capacity
		copy(b.events, b.events[overflow:])
		b.events = b.events[:b.capacity]
	}
	return event
}

// Since 返回序号大于 seq 的事件副本，含已被淘汰的事件时只返回现存部分。
func (b *memoryBus) Since(seq int64) []value.Event {
	result := make([]value.Event, 0)
	for _, event := range b.events {
		if event.Seq > seq {
			result = append(result, event)
		}
	}
	return result
}
