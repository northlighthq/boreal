package nav

import (
	"time"

	"gioui.org/layout"
)

type Screen interface {
	Title() string
	Layout(gtx layout.Context) layout.Dimensions
}

type Stack struct {
	screens []Screen
	moved   time.Time
	back    bool
}

func NewStack(root Screen) *Stack {
	return &Stack{screens: []Screen{root}}
}

func (stack *Stack) Top() Screen {
	return stack.screens[len(stack.screens)-1]
}

func (stack *Stack) Depth() int {
	return len(stack.screens)
}

func (stack *Stack) CanPop() bool {
	return len(stack.screens) > 1
}

func (stack *Stack) Push(sc Screen, now time.Time) {
	stack.screens = append(stack.screens, sc)
	stack.moved, stack.back = now, false
}

func (stack *Stack) Pop(now time.Time) bool {
	if !stack.CanPop() {
		return false
	}

	stack.screens[len(stack.screens)-1] = nil
	stack.screens = stack.screens[:len(stack.screens)-1]
	stack.moved, stack.back = now, true
	return true
}

func (stack *Stack) PopToRoot(now time.Time) bool {
	if !stack.CanPop() {
		return false
	}

	clear(stack.screens[1:])
	stack.screens = stack.screens[:1]
	stack.moved, stack.back = now, true
	return true
}

func (stack *Stack) Transition(now time.Time, wait time.Duration) (progress float32, back bool) {
	if stack.moved.IsZero() || wait <= 0 {
		return 1, stack.back
	}

	otherProgress := float32(now.Sub(stack.moved)) / float32(wait)
	return min(max(otherProgress, 0), 1), stack.back
}
