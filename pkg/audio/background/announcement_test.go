package background

import "testing"

type mixingProducer struct{ producer }

func (*mixingProducer) MixAnnouncements() bool { return true }

func TestAnnouncementDuckingDoesNotReleaseConversationDucking(t *testing.T) {
	for _, conversationFirst := range []bool{false, true} {
		a := &Arbiter{}
		p := &mixingProducer{}
		a.Took(p)
		if conversationFirst {
			a.Duck(true)
		}
		a.Announce(true)
		if !p.quiet() || p.held() || !a.Owns(p) {
			t.Fatal("announcement did not duck the active mixer")
		}
		if !conversationFirst {
			a.Duck(true)
		}
		a.Announce(false)
		if !p.quiet() {
			t.Fatal("announcement released a conversation's ducking")
		}
		a.Duck(false)
		if p.quiet() || p.held() {
			t.Fatal("ducking outlived both reasons")
		}
	}
}

func TestConversationEndingDoesNotReleaseAnnouncementDucking(t *testing.T) {
	a := &Arbiter{}
	p := &mixingProducer{}
	a.Took(p)
	a.Duck(true)
	a.Announce(true)
	a.Duck(false)
	if !p.quiet() || p.held() {
		t.Fatal("conversation ending interrupted the announcement's music")
	}
	a.Announce(false)
	if p.quiet() {
		t.Fatal("music remained ducked")
	}
}

func TestAnnouncementPreservesExclusiveHoldsAndSourceArbitration(t *testing.T) {
	a := &Arbiter{}
	first, second := &mixingProducer{}, &mixingProducer{}
	queued := &producer{}
	a.Took(first)
	a.Announce(true)
	a.Took(queued)
	if !queued.held() || a.Owns(queued) || !first.held() {
		t.Fatal("queued source did not retain exclusive handoff")
	}
	a.Took(second)
	if second.held() || !second.quiet() || !a.Owns(second) || !first.held() {
		t.Fatal("mixer starting mid-announcement did not inherit ducking and ownership")
	}
	a.Stand(true)
	if !second.held() {
		t.Fatal("announcement overrode an exclusive hold")
	}
	a.Announce(false)
	if !second.held() || second.quiet() {
		t.Fatal("ending announcement released exclusive hold")
	}
	a.Stand(false)
	if second.held() {
		t.Fatal("exclusive hold did not release")
	}
	a.Gave(second)
	if queued.held() || !first.held() {
		t.Fatal("source stack changed")
	}
}
