// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package utils

import "time"

// Session holds the data for one CGRID.
type Session struct {
	ID             string    // CGRID
	OriginCGREvent *CGREvent // initial event for the session
	ClientConnID   string    // connection towards the client for passive sessions
	SRuns          map[string]*SRun
	Passive        bool
	TTL            *SessionTTL
}

type SessionTTL struct {
	Deadline  time.Time
	Duration  time.Duration
	LastUsed  *time.Duration
	Usage     *time.Duration
	LastUsage *time.Duration
}

func (t *SessionTTL) Clone() *SessionTTL {
	if t == nil {
		return nil
	}
	cln := *t
	if t.LastUsed != nil {
		cln.LastUsed = new(*t.LastUsed)
	}
	if t.Usage != nil {
		cln.Usage = new(*t.Usage)
	}
	if t.LastUsage != nil {
		cln.LastUsage = new(*t.LastUsage)
	}
	return &cln
}

// Clone returns a copy of the session and its SRuns. Nested values in events
// and opts are not cloned.
// TODO: Also clone those values for internaldb backups.
func (s *Session) Clone() *Session {
	cln := &Session{
		ID:           s.ID,
		ClientConnID: s.ClientConnID,
		Passive:      s.Passive,
		TTL:          s.TTL.Clone(),
	}
	if s.OriginCGREvent != nil {
		cln.OriginCGREvent = s.OriginCGREvent.Clone()
	}
	if s.SRuns != nil {
		cln.SRuns = make(map[string]*SRun, len(s.SRuns))
		for id, run := range s.SRuns {
			cln.SRuns[id] = run.Clone()
		}
	}
	return cln
}

// SRun holds the data for one billing run of a session.
type SRun struct {
	ID                 string
	CGREvent           *CGREvent
	InterimUsage       *Decimal // last requested usage
	UsageAdjustment    *Decimal // unused grant or additional usage to debit
	TotalUsage         *Decimal // sum of interim usage
	Charges            *EventCharges
	AutoChargeInterval *time.Duration
	NextAutoCharge     *time.Time
}

// Clone returns a copy of the SRun without cloning nested values in the
// event or opts.
func (sr *SRun) Clone() *SRun {
	if sr == nil {
		return nil
	}
	cln := &SRun{
		ID:              sr.ID,
		CGREvent:        sr.CGREvent.Clone(),
		InterimUsage:    sr.InterimUsage.Clone(),
		UsageAdjustment: sr.UsageAdjustment.Clone(),
		TotalUsage:      sr.TotalUsage.Clone(),
		Charges:         sr.Charges.Clone(),
	}
	if sr.AutoChargeInterval != nil {
		cln.AutoChargeInterval = new(*sr.AutoChargeInterval)
	}
	if sr.NextAutoCharge != nil {
		cln.NextAutoCharge = new(*sr.NextAutoCharge)
	}
	return cln
}
