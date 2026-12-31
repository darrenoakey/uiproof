package async

// Panel shows the content of one selected subject at a time. The zero value has
// the zero subject selected and nothing asked for.
type Panel[K, T comparable] struct {
	selected K
	slot     Slot[T]
}

// PanelView is everything a panel puts on the surface.
type PanelView[K, T comparable] struct {
	Selected K
	Content  Content[T]
}

// View returns what the surface has to show.
func (p Panel[K, T]) View() PanelView[K, T] {
	return PanelView[K, T]{Selected: p.selected, Content: p.slot.Content()}
}

// Select shows a subject. The previous subject's content and any awaited reply
// are abandoned. Selecting the subject on show changes nothing.
func (p Panel[K, T]) Select(subject K) (Panel[K, T], []Effect[PanelView[K, T]]) {
	content := p.slot.Content()
	if p.selected == subject && (content.Busy || content.Loaded) {
		return p, nil
	}
	p.selected = subject
	slot, generation, started := p.slot.Reset().Begin()
	p.slot = slot
	effects := []Effect[PanelView[K, T]]{commit(p.View())}
	if started {
		effects = append(effects, fetch[PanelView[K, T]](generation))
	}
	return p, effects
}

// Reply takes the content. An obsolete reply changes nothing and commits nothing.
func (p Panel[K, T]) Reply(reply Reply[T]) (Panel[K, T], []Effect[PanelView[K, T]]) {
	slot, accepted := p.slot.Settle(reply)
	if !accepted {
		return p, nil
	}
	p.slot = slot
	return p, []Effect[PanelView[K, T]]{commit(p.View())}
}
