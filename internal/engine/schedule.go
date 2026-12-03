package engine

import (
	"container/heap"
	"time"

	"github.com/google/uuid"
)

// entry is a planned run of a check.
type entry struct {
	id    uuid.UUID
	due   time.Time
	index int
}

// schedule is a min-heap of planned runs ordered by due time, with an index
// by check id so a check can be moved or removed in O(log n).
type schedule struct {
	items []*entry
	byID  map[uuid.UUID]*entry
}

func newSchedule() *schedule { return &schedule{byID: map[uuid.UUID]*entry{}} }

// Len, Less, Swap, Push and Pop implement heap.Interface; callers use set,
// remove, peek and pop.

// Len returns the number of planned runs.
func (s *schedule) Len() int { return len(s.items) }

// Less orders runs by due time.
func (s *schedule) Less(i, j int) bool { return s.items[i].due.Before(s.items[j].due) }

// Swap swaps two runs and keeps their heap indexes.
func (s *schedule) Swap(i, j int) {
	s.items[i], s.items[j] = s.items[j], s.items[i]
	s.items[i].index, s.items[j].index = i, j
}

// Push appends a run (heap.Push only).
func (s *schedule) Push(x any) {
	e := x.(*entry)
	e.index = len(s.items)
	s.items = append(s.items, e)
}

// Pop removes the last run (heap.Pop only).
func (s *schedule) Pop() any {
	old := s.items
	e := old[len(old)-1]
	old[len(old)-1] = nil
	s.items = old[:len(old)-1]
	return e
}

// set plans the next run of id at due, replacing any planned run.
func (s *schedule) set(id uuid.UUID, due time.Time) {
	if e, ok := s.byID[id]; ok {
		e.due = due
		heap.Fix(s, e.index)
		return
	}
	e := &entry{id: id, due: due}
	s.byID[id] = e
	heap.Push(s, e)
}

// remove drops the planned run of id, if any.
func (s *schedule) remove(id uuid.UUID) {
	if e, ok := s.byID[id]; ok {
		heap.Remove(s, e.index)
		delete(s.byID, id)
	}
}

// peek returns the earliest planned run.
func (s *schedule) peek() (uuid.UUID, time.Time, bool) {
	if len(s.items) == 0 {
		return uuid.UUID{}, time.Time{}, false
	}
	return s.items[0].id, s.items[0].due, true
}

// pop removes and returns the earliest planned run.
func (s *schedule) pop() (uuid.UUID, time.Time) {
	e := heap.Pop(s).(*entry)
	delete(s.byID, e.id)
	return e.id, e.due
}
