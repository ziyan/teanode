package models

import "testing"

func waitOfMS(waitMS int) *int { return &waitMS }

// A summary takes the median and the slowest tenth of each wait over the
// turns that saw it, all together and by surface.
func TestVoiceTimingsAreSummedUp(t *testing.T) {
	var timings []*AgentVoiceTurnTiming
	for index := 1; index <= 10; index++ {
		timings = append(timings, &AgentVoiceTurnTiming{Surface: "voice", AnswerWaitMS: waitOfMS(index * 100)})
	}
	timings = append(timings, &AgentVoiceTurnTiming{Surface: "ios_voice", AnswerWaitMS: waitOfMS(5000), CueWaitMS: waitOfMS(700)})
	overall, bySurface := SummarizeVoiceTurnTimings(timings)
	if overall.Surface != "" || overall.TurnCount != 11 || overall.AnswerWait.SampleCount != 11 {
		t.Fatalf("overall %+v", overall)
	}
	if *overall.AnswerWait.MedianMS != 600 || *overall.AnswerWait.NinetiethPercentMS != 1000 {
		t.Fatalf("overall answer wait %d / %d", *overall.AnswerWait.MedianMS, *overall.AnswerWait.NinetiethPercentMS)
	}
	if overall.CueWait.SampleCount != 1 || *overall.CueWait.MedianMS != 700 {
		t.Fatalf("the cue wait counts only the turn that had one: %+v", overall.CueWait)
	}
	if overall.SendWait.SampleCount != 0 || overall.SendWait.MedianMS != nil {
		t.Fatalf("a wait no turn saw has no median: %+v", overall.SendWait)
	}
	if len(bySurface) != 2 || bySurface[0].Surface != "ios_voice" || bySurface[1].Surface != "voice" {
		t.Fatalf("by surface %+v", bySurface)
	}
	if *bySurface[1].AnswerWait.MedianMS != 500 || *bySurface[1].AnswerWait.NinetiethPercentMS != 900 {
		t.Fatalf("the drawer's answer wait %d / %d", *bySurface[1].AnswerWait.MedianMS, *bySurface[1].AnswerWait.NinetiethPercentMS)
	}
	if overall, bySurface := SummarizeVoiceTurnTimings(nil); overall.TurnCount != 0 || len(bySurface) != 0 {
		t.Fatalf("no timings summed to %+v %+v", overall, bySurface)
	}
}
