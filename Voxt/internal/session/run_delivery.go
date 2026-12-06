package session

import (
	"context"
	"errors"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/deliver"
	"github.com/sgl-project/sglang-omni/Voxt/internal/dict"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

// finishOpts say how a result is delivered: card, when set, sends it to
// the answer card without trying to insert it (the reason it shows
// there); replace replaces the selection, only in the app it was made in
// (deliver.Request.Replace).
type finishOpts struct {
	card    deliver.Reason
	replace bool
}

// finish delivers result (unless it is a try or empty; a note's is
// saved), keeps the history entry and ends the session.
func (r *run) finish(st State, problem *Problem, result string, o finishOpts) {
	cfg := r.m.cfg
	var dres deliver.Result
	noted := false
	agentSent := false
	switch {
	case result == "" || r.req.Try:
	case r.agent.Load():
		agentSent, problem = r.submitAgent(result, problem)
		if !agentSent {
			st = Failed
			o.card, dres.Reason = deliver.ReasonCard, deliver.ReasonCard
		}
	case r.req.Note:
		if err := r.saveNote(result); err != nil {
			r.logf("error", "note not saved, the card shows it: %v", err)
			problem = &Problem{Code: ProblemInternal, Err: err, Degraded: true}
			break
		}
		noted = true
	case o.card != "":
		dres.Reason = o.card
		r.m.update(r, func(s *Snapshot) { s.Result, s.Card = result, true })
	default:
		if r.req.Kind == store.KindTranscribe {
			if !r.m.beginTranscribeDelivery(r, result) {
				// Cancellation or loss of the current session slot must not
				// insert this result into another session's target.
				r.endCancelled(nil)
				return
			}
		} else {
			r.m.update(r, func(s *Snapshot) { s.State, s.Result = Delivering, result })
		}
		press := r.press(o.replace) // app enhancement's auto key
		ctx, cancel := context.WithTimeout(context.Background(), cfg.DeliverTime)
		dres = deliver.Insert(ctx, cfg.Text, deliver.Request{Text: result, Target: r.req.Target, Press: press, Self: cfg.Self, Activate: cfg.Activate,
			Replace: o.replace, VerifyMS: deliver.DefaultVerifyMS, Stop: r.ctx, KeepClipboard: r.settings.General.CopyResult})
		cancel()
		if r.cancelled.Load() && errors.Is(dres.Err, context.Canceled) {
			// Cancelled before the paste was sent: nothing went in.
			r.endCancelled(nil)
			return
		}
		if dres.Err != nil {
			r.logf("warning", "insert: %v", dres.Err)
		}
		if stopAt := r.stoppedAt(); !stopAt.IsZero() {
			r.logf("info", "stop_to_delivery=%v", r.now().Sub(stopAt).Round(time.Millisecond))
		}
		r.logf("info", "delivery: %s", dres.Diag())
		switch {
		case dres.Reason == deliver.ReasonUnconfirmed || dres.Reason == deliver.ReasonSecureInput:
			r.logf("warning", "pasted into %s, but the text did not show there (%s): the card shows it, the clipboard holds it", dres.To.BundleID, dres.Reason)
		case dres.Inserted && dres.Moved(r.req.Target):
			r.logf("info", "inserted into %s, not %s (the user switched apps; no auto key) in %v", dres.To.BundleID, r.req.Target.BundleID, dres.Elapsed.Round(time.Millisecond))
		case dres.Inserted:
			r.logf("info", "inserted in %v", dres.Elapsed.Round(time.Millisecond))
		default:
			r.logf("info", "not inserted (%s; %s in front) in %v", dres.Reason, dres.Front.BundleID, dres.Elapsed.Round(time.Millisecond))
		}
	}
	if r.asrDegraded != nil && (problem == nil || problem.Degraded) {
		problem = r.asrDegraded
	}
	snap := r.m.snapshot(r)
	total := r.now().Sub(snap.StartedAt)
	var highlights []dict.Span
	if r.req.Kind == store.KindTranscribe && r.settings.Dictionary.Enabled {
		highlights = dict.HighlightSpans(result, r.terms)
	}
	status := store.StatusDone
	if st == Failed {
		status = store.StatusFailed
	}
	r.m.end(r, st, func(s *Snapshot) {
		s.Result, s.Problem = result, problem
		s.Highlights = highlights
		s.Recording = r.keepsRecording(status)
		s.Inserted = dres.Inserted
		s.Agent = agentSent
		if l, ok := dres.Landing(); ok {
			s.Landing = &l
		}
		// A text that did not go in shows in the card only when it must (a
		// forced card, an unsaved note, Rewrite's follow-ups) or the
		// feature's card is on; else the app copies it and says so.
		s.Card = result != "" && !r.req.Try && !dres.Inserted && !noted && !agentSent &&
			(o.card != "" || r.req.Note || r.req.Kind == store.KindRewrite || r.settings.Features.ShowsCard(string(r.req.Kind)))
		s.Delivery = dres.Reason
		s.Timings.Deliver, s.Timings.Total = dres.Elapsed, total
	}, func(s Snapshot) { r.keep(s, status) })
}
