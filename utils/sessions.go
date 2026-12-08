// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package utils

import "time"

// Session holds the data for one CGRID.
type Session struct {
	ID             string    // Unique identifier per Session, defaults to APIOpts[*cgrID]
	OriginCGREvent *CGREvent // initial CGREvent received
	ClientConnID   string    // connection ID towards the client so we can recover from passive

	SRuns       map[string]*SRun // new way of indexing SRuns
	Passive     bool
	TTLDeadline time.Time
}

// Clone returns a copy of the session and its SRuns. Nested values in events
// and opts are not cloned.
// TODO: Also clone those values for internaldb backups.
func (s *Session) Clone() (cln *Session) {
	cln = &Session{
		ID:           s.ID,
		ClientConnID: s.ClientConnID,
		Passive:      s.Passive,
		TTLDeadline:  s.TTLDeadline,
	}
	if s.OriginCGREvent != nil {
		cln.OriginCGREvent = s.OriginCGREvent.Clone()
	}
	if s.SRuns != nil {
		cln.SRuns = make(map[string]*SRun)
		for rID, sR := range s.SRuns {
			cln.SRuns[rID] = sR.Clone()
		}
	}
	return
}

// SRun holds the data for one billing run of a session.
type SRun struct {
	ID                 string         // Identifier of the SRun, inherited from CGREvent.APIOpts[*runID]
	CGREvent           *CGREvent      // Event received from ChargerS
	InterimUsage       *Decimal       // last requested Usage
	UsageAdjustment    *Decimal       // holds the extra usage either negative (ie. correction from consumed) or positive (ie. from roundingIncrements or correction)
	TotalUsage         *Decimal       // sum of InterimUsage
	Charges            *EventCharges  // list of charges this session run has performed
	AutoChargeInterval *time.Duration // Enable auto-charging
	NextAutoCharge     *time.Time     // Save here the next auto-charge so we can continue on failover
}

// Clone returns a copy of the SRun without cloning nested values in the
// event or opts.
func (sr *SRun) Clone() (clsr *SRun) {
	if sr == nil {
		return nil
	}
	clsr = &SRun{
		ID:              sr.ID,
		CGREvent:        sr.CGREvent.Clone(),
		InterimUsage:    sr.InterimUsage.Clone(),
		UsageAdjustment: sr.UsageAdjustment.Clone(),
		TotalUsage:      sr.TotalUsage.Clone(),
		Charges:         sr.Charges.Clone(),
	}
	if sr.AutoChargeInterval != nil {
		d := *sr.AutoChargeInterval
		clsr.AutoChargeInterval = &d
	}
	if sr.NextAutoCharge != nil {
		d := *sr.NextAutoCharge
		clsr.NextAutoCharge = &d
	}
	return
}
