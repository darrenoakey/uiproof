package async

// Disclosure is a row that loads its children when it is first opened. The zero
// value is collapsed and empty.
type Disclosure[T comparable] struct {
	expanded bool
	slot     Slot[T]
}

// DisclosureView is everything a disclosure puts on the surface.
type DisclosureView[T comparable] struct {
	Expanded bool
	Content  Content[T] // empty while collapsed
}

// View returns what the surface has to show.
func (d Disclosure[T]) View() DisclosureView[T] {
	if !d.expanded {
		return DisclosureView[T]{}
	}
	return DisclosureView[T]{Expanded: true, Content: d.slot.Content()}
}

// Toggle opens or collapses the row. Opening commits the busy view before it
// asks for the children.
func (d Disclosure[T]) Toggle() (Disclosure[T], []Effect[DisclosureView[T]]) {
	if d.expanded {
		d.expanded = false
		d.slot = d.slot.Collapse()
		return d, []Effect[DisclosureView[T]]{commit(d.View())}
	}
	d.expanded = true
	slot, generation, started := d.slot.Begin()
	d.slot = slot
	effects := []Effect[DisclosureView[T]]{commit(d.View())}
	if started {
		effects = append(effects, fetch[DisclosureView[T]](generation))
	}
	return d, effects
}

// Reply takes the children. An obsolete reply changes nothing and commits
// nothing.
func (d Disclosure[T]) Reply(reply Reply[T]) (Disclosure[T], []Effect[DisclosureView[T]]) {
	slot, accepted := d.slot.Settle(reply)
	if !accepted {
		return d, nil
	}
	d.slot = slot
	return d, []Effect[DisclosureView[T]]{commit(d.View())}
}

// Awaits reports whether a reply of this generation would land.
func (d Disclosure[T]) Awaits(generation int64) bool { return d.slot.Awaits(generation) }
