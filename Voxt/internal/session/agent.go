package session

import "errors"

func (r *run) submitAgent(result string, problem *Problem) (bool, *Problem) {
	if r.skipped.Load() || r.stopped.Load() {
		return false, &Problem{Code: ProblemInternal, Err: errors.New("incomplete command was not submitted")}
	}
	if problem == nil {
		problem = r.asrDegraded
	}
	if problem == nil && r.m.cfg.Agent != nil && r.ctx.Err() == nil {
		if err := r.m.cfg.Agent(r.id, result); err != nil {
			problem = &Problem{Code: ProblemInternal, Err: err}
		} else {
			return true, nil
		}
	}
	if problem == nil {
		problem = &Problem{Code: ProblemInternal, Err: errors.New("agent submission unavailable")}
	}
	return false, problem
}
