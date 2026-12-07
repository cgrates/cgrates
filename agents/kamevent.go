// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package agents

import (
	"encoding/json"
	"strings"

	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
)

const (
	EVENT                  = "event"
	CGR_SESSION_DISCONNECT = "CGR_SESSION_DISCONNECT"
	KamTRIndex             = "trIndex"
	KamTRLabel             = "trLabel"
	KamHashEntry           = "hEntry"
	KamHashID              = "hID"
	KamReplyRoute          = "replyRoute"
	KamReplyEvent          = "Event"
	KamReplyTRIndex        = "TransactionIndex"
	KamReplyTRLabel        = "TransactionLabel"
	EvapiConnID            = "evapiConnID"
	CGR_DLG_LIST           = "CGR_DLG_LIST"
)

func NewKamSessionDisconnect(hEntry, hID, reason string) *KamSessionDisconnect {
	return &KamSessionDisconnect{
		Event:     CGR_SESSION_DISCONNECT,
		HashEntry: hEntry,
		HashId:    hID,
		Reason:    reason}
}

type KamSessionDisconnect struct {
	Event     string
	HashEntry string
	HashId    string
	Reason    string
}

func (ksd *KamSessionDisconnect) String() string {
	return utils.ToJSON(ksd)
}

// NewKamEvent parses bytes received over the wire from Kamailio into KamEvent
func NewKamEvent(kamEvData []byte, alias, adress string) (KamEvent, error) {
	kev := make(map[string]string)
	if err := json.Unmarshal(kamEvData, &kev); err != nil {
		return nil, err
	}
	kev[utils.OriginHost] = utils.FirstNonEmpty(kev[utils.OriginHost], alias, adress)
	return kev, nil
}

// KamEvent represents one event received from Kamailio
type KamEvent map[string]string

// String is used for pretty printing event in logs
func (kev KamEvent) String() string {
	return utils.ToJSON(kev)
}

type kamDlgReply struct {
	Event string
	Body  *kamJsonDlgBody `json:"jsonrpl_body"`
}

type kamJsonDlgBody struct {
	ID      int           `json:"id"`
	Jsonrpc string        `json:"jsonrpc"`
	Result  []*kamDlgInfo `json:"result"`
}

type kamDlgInfo struct {
	CallID    string        `json:"call-id"`
	Caller    *kamCallerDlg `json:"caller"`    // d.list only
	FromTag   string        `json:"from_tag"`  // d.briefing only
	Variables []kamDlgVar   `json:"variables"` // d.list only
}

type kamCallerDlg struct {
	Tag string `json:"tag"`
}

type kamDlgVar struct {
	CgrOriginID   string `json:"cgrOriginID,omitempty"`
	CgrOriginHost string `json:"cgrOriginHost,omitempty"`
}

func (d *kamDlgInfo) callerTag() string {
	if d.Caller != nil {
		return d.Caller.Tag
	}
	return d.FromTag
}

func (d *kamDlgInfo) sessionID(defaultHost string) *sessions.SessionID {
	host, id := defaultHost, d.CallID
	if tag := d.callerTag(); tag != "" {
		id += ";" + tag
	}
	for _, v := range d.Variables {
		if v.CgrOriginHost != "" {
			host = v.CgrOriginHost
		}
		if v.CgrOriginID != "" {
			id = v.CgrOriginID
		}
	}
	return &sessions.SessionID{OriginHost: host, OriginID: id}
}

// GetOptions returns the posible options
func (kev KamEvent) GetOptions() (mp map[string]any) {
	mp = make(map[string]any)
	for k := range utils.CGROptionsSet {
		if val, has := kev[k]; has {
			mp[k] = val
		}
	}
	return
}

func (kev KamEvent) setCGRRequest(nm *utils.OrderedNavigableMap, opts utils.MapStorage) (err error) {
	for k, v := range kev {
		if strings.HasPrefix(k, utils.Meta) {
			opts[k] = v
			continue
		}
		if err = nm.Set(&utils.FullPath{Path: k, PathSlice: []string{k}}, v); err != nil {
			return
		}
	}
	return
}
