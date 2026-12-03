// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package agents

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cgrates/birpc"
	"github.com/cgrates/birpc/context"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
	"github.com/cgrates/go-diameter/diam"
	"github.com/cgrates/go-diameter/diam/avp"
	"github.com/cgrates/go-diameter/diam/datatype"
	"github.com/cgrates/go-diameter/diam/dict"
	"github.com/cgrates/go-diameter/diam/sm"
	"github.com/cgrates/go-diameter/diam/sm/smpeer"
)

const (
	all = "ALL"
	raa = "RAA"
	dpa = "DPA"
)

var (
	diamDictOnce sync.Once
)

// NewDiameterAgent initializes a new DiameterAgent
func NewDiameterAgent(cgrCfg *config.CGRConfig, filterS *engine.FilterS,
	connMgr *engine.ConnManager, caps *engine.Caps) (*DiameterAgent, error) {
	da := &DiameterAgent{
		cgrCfg:     cgrCfg,
		filterS:    filterS,
		connMgr:    connMgr,
		caps:       caps,
		raa:        make(map[string]chan *diam.Message),
		dpa:        make(map[string]chan *diam.Message),
		peers:      make(map[string]diam.Conn),
		sySNR:      make(map[string]chan struct{}),
		sySNA:      make(map[string]chan struct{}),
		dictionary: dict.Default,
	}
	srv, err := birpc.NewServiceWithMethodsRename(da, utils.AgentV1, true, func(oldFn string) (newFn string) {
		return strings.TrimPrefix(oldFn, "V1")
	})
	if err != nil {
		return nil, err
	}
	da.ctx = context.WithClient(context.TODO(), srv)
	dictsPath := cgrCfg.DiameterAgentCfg().DictionariesPath
	if len(dictsPath) != 0 {
		if !cgrCfg.DiameterAgentCfg().DictionariesAppendDefaults {
			if da.dictionary, err = dict.NewParser(); err != nil {
				return nil, err
			}
		}
		diamDictOnce.Do(func() {
			err = loadDictionaries(da.dictionary, dictsPath, utils.DiameterAgent)
		})
		if err != nil {
			return nil, err
		}
	}
	msgTemplates := da.cgrCfg.TemplatesCfg()
	// Inflate *template field types
	for _, procsr := range da.cgrCfg.DiameterAgentCfg().RequestProcessors {
		if tpls, err := config.InflateTemplates(procsr.RequestFields, msgTemplates); err != nil {
			return nil, err
		} else if tpls != nil {
			procsr.RequestFields = tpls
		}
		if tpls, err := config.InflateTemplates(procsr.ReplyFields, msgTemplates); err != nil {
			return nil, err
		} else if tpls != nil {
			procsr.ReplyFields = tpls
		}
	}
	return da, nil
}

// DiameterAgent describes the diameter server
type DiameterAgent struct {
	cgrCfg  *config.CGRConfig
	filterS *engine.FilterS
	connMgr *engine.ConnManager
	caps    *engine.Caps

	raaLck   sync.RWMutex
	raa      map[string]chan *diam.Message
	peersLck sync.Mutex
	peers    map[string]diam.Conn // peer index by OriginHost;OriginRealm
	dpaLck   sync.RWMutex
	dpa      map[string]chan *diam.Message

	sySNR    map[string]chan struct{} // channels created when trying to send SNR and deleted on terminate. Used for blocking SNRs from being sent per session while an SNR is already waiting for an answer
	sySNRMux sync.Mutex               // protects sySNR

	sySNA      map[string]chan struct{} // channels created when starting to wait for SNR and deleted on SNA, used to wait for SNA or timeout general reply timeout
	sySNAMux   sync.RWMutex             // protects sySNA
	dictionary *dict.Parser             // Holds the dictionary to be used by the agent

	ctx *context.Context
}

// ListenAndServe is called when DiameterAgent is started, usually from within cmd/cgr-engine
func (da *DiameterAgent) ListenAndServe(stopChan <-chan struct{}) (err error) {
	dSM := da.handlers()
	errChan := make(chan error, len(da.cgrCfg.DiameterAgentCfg().Listeners))
	var activeListeners []net.Listener
	for _, lstnrCfg := range da.cgrCfg.DiameterAgentCfg().Listeners {
		utils.Logger.Info(fmt.Sprintf("<%s> Start listening on <%s>", utils.DiameterAgent, lstnrCfg.Address))
		srv := &diam.Server{
			Network: lstnrCfg.Network,
			Addr:    lstnrCfg.Address,
			Handler: dSM,
			Dict:    nil,
		}
		lsn, err := diam.MultistreamListen(
			utils.FirstNonEmpty(srv.Network, utils.TCP),
			utils.FirstNonEmpty(srv.Addr, ":3868"),
		)
		if err != nil {
			utils.Logger.Err(fmt.Sprintf("<%s> failed to bind listener %s: %v", utils.DiameterAgent, lstnrCfg.Address, err))
			for _, l := range activeListeners {
				l.Close()
			}
			return err
		}
		activeListeners = append(activeListeners, lsn)
		go func(s *diam.Server, l net.Listener) {
			errChan <- s.Serve(l)
		}(srv, lsn)
	}

	go da.handleConns(dSM.HandshakeNotify())

	go func() {
		errCh := dSM.ErrorReports()
		for {
			select {
			case err, ok := <-errCh:
				if !ok {
					return
				}
				utils.Logger.Err(fmt.Sprintf("<%s> sm error: %v", utils.DiameterAgent, err))
			case <-stopChan:
				return
			}
		}
	}()

	select {
	case err = <-errChan:
		utils.Logger.Err(fmt.Sprintf("<%s> listener error: %v", utils.DiameterAgent, err))
	case <-stopChan:
		utils.Logger.Info(fmt.Sprintf("<%s> received stop signal", utils.DiameterAgent))
	}

	for _, lsn := range activeListeners {
		lsn.Close()
	}

	return err

}

// Creates the message handlers
func (da *DiameterAgent) handlers() *sm.StateMachine {
	settings := &sm.Settings{
		Dict:             da.dictionary,
		SupportedApps:    da.cgrCfg.DiameterAgentCfg().CeApplications,
		OriginHost:       datatype.DiameterIdentity(da.cgrCfg.DiameterAgentCfg().OriginHost),
		OriginRealm:      datatype.DiameterIdentity(da.cgrCfg.DiameterAgentCfg().OriginRealm),
		VendorID:         datatype.Unsigned32(da.cgrCfg.DiameterAgentCfg().VendorID),
		ProductName:      datatype.UTF8String(da.cgrCfg.DiameterAgentCfg().ProductName),
		FirmwareRevision: datatype.Unsigned32(utils.DiameterFirmwareRevision),
	}
	var hosts []net.IP
	for _, l := range da.cgrCfg.DiameterAgentCfg().Listeners {
		host, _, err := net.SplitHostPort(l.Address)
		if err != nil {
			host = l.Address
		}
		if host == "" {
			continue
		}

		if ip := net.ParseIP(host); ip != nil {
			hosts = append(hosts, ip)
		}

	}
	if len(hosts) == 0 {
		interfaces, err := net.Interfaces()
		if err != nil {
			utils.Logger.Err(fmt.Sprintf("<%s> error : %v, when querying interfaces for address", utils.DiameterAgent, err))
		}
		for _, inter := range interfaces {
			addrs, err := inter.Addrs()
			if err != nil {
				utils.Logger.Err(fmt.Sprintf("<%s> error: %+v, when taking address from interface: %+v",
					utils.DiameterAgent, err, inter.Name))
				continue
			}
			for _, iAddr := range addrs {
				hosts = append(hosts, net.ParseIP(strings.Split(iAddr.String(), utils.HDRValSep)[0])) // address came in form x.y.z.t/24
			}
		}
	}
	settings.HostIPAddresses = make([]datatype.Address, len(hosts))
	for i, host := range hosts {
		settings.HostIPAddresses[i] = datatype.Address(host)
	}

	dSM := sm.New(settings)
	if da.cgrCfg.DiameterAgentCfg().SyncedConnReqs {
		dSM.HandleFunc(all, da.handleMessage)
		dSM.HandleFunc(raa, da.handleRAA)
		dSM.HandleFunc(dpa, da.handleDPA)
	} else {
		dSM.HandleFunc(all, func(c diam.Conn, m *diam.Message) { go da.handleMessage(c, m) })
		dSM.HandleFunc(raa, func(c diam.Conn, m *diam.Message) { go da.handleRAA(c, m) })
		dSM.HandleFunc(dpa, func(c diam.Conn, m *diam.Message) { go da.handleDPA(c, m) })
	}
	return dSM
}

// handleALL is the handler of all messages coming in via Diameter
func (da *DiameterAgent) handleMessage(c diam.Conn, m *diam.Message) {
	dApp, err := m.Dictionary().App(m.Header.ApplicationID)
	if err != nil {
		utils.Logger.Err(fmt.Sprintf("<%s> decoding app: %d, err: %s",
			utils.DiameterAgent, m.Header.ApplicationID, err.Error()))
		writeOnConn(c, diamErrMsg(m, diam.NoCommonApplication, err.Error()))
		return
	}
	dCmd, err := m.Dictionary().FindCommand(
		m.Header.ApplicationID,
		m.Header.CommandCode)
	if err != nil {
		utils.Logger.Warning(fmt.Sprintf("<%s> decoding app: %d, command %d, err: %s",
			utils.DiameterAgent, m.Header.ApplicationID, m.Header.CommandCode, err.Error()))
		writeOnConn(c, diamErrMsg(m, diam.CommandUnsupported, err.Error()))
		return
	}
	diamDP := newDADataProvider(c, m)
	reqVars := &utils.DataNode{
		Type: utils.NMMapType,
		Map: map[string]*utils.DataNode{
			utils.OriginHost:  utils.NewLeafNode(da.cgrCfg.DiameterAgentCfg().OriginHost), // used in templates
			utils.OriginRealm: utils.NewLeafNode(da.cgrCfg.DiameterAgentCfg().OriginRealm),
			utils.ProductName: utils.NewLeafNode(da.cgrCfg.DiameterAgentCfg().ProductName),
			utils.MetaApp:     utils.NewLeafNode(dApp.Name),
			utils.MetaAppID:   utils.NewLeafNode(dApp.ID),
			utils.MetaCmd:     utils.NewLeafNode(dCmd.Short + "R"),
			utils.RemoteHost:  utils.NewLeafNode(c.RemoteAddr().String()),
		},
	}
	if peer, ok := smpeer.FromContext(c.Context()); ok {
		reqVars.Map[utils.PeerOriginHost] = utils.NewLeafNode(string(peer.OriginHost))
		reqVars.Map[utils.PeerOriginRealm] = utils.NewLeafNode(string(peer.OriginRealm))
	}
	if da.caps.IsLimited() {
		if err := da.caps.Allocate(); err != nil {
			diamErr(c, m, diam.TooBusy, reqVars, da.cgrCfg, da.filterS)
			return
		}
		defer da.caps.Deallocate()
	}
	if m.Header.CommandCode == SSN { // Handle SNA
		sessID, err := diamDP.FieldAsString([]string{"Session-Id"})
		if err != nil {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> failed retrieving Session-Id err: %s, message: %s",
					utils.DiameterAgent, err.Error(), m))
			return
		}
		originHst, err := diamDP.FieldAsString([]string{"Origin-Host"})
		if err != nil {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> failed retrieving Origin-Host err: %s, message: %s",
					utils.DiameterAgent, err.Error(), m))
			return
		}
		da.sySNAMux.RLock()
		snaCh, has := da.sySNA[sessID+originHst]
		da.sySNAMux.RUnlock()
		if !has {
			utils.Logger.Warning(fmt.Sprintf("<%s> app: %d, command %d, failed to find live session with id <%s> and origin host <%s>",
				utils.DiameterAgent, m.Header.ApplicationID, m.Header.CommandCode, sessID, originHst))
			return
		}
		select { // channel is buffered(1), so this never blocks the connection handler
		case snaCh <- struct{}{}:
		default: // duplicate SNA, one is already pending
		}
		// make sure msg we got was successful
		avps, err := m.FindAVPsWithPath([]any{"Result-Code"}, dict.UndefinedVendorID)
		if err != nil {
			utils.Logger.Warning(fmt.Sprintf("<%s> app: %d, command %d, failed to find Result-Code, err: %s",
				utils.DiameterAgent, m.Header.ApplicationID, m.Header.CommandCode, err.Error()))
			return
		}
		if rc := avps[0].Data.(datatype.Unsigned32); rc != 2001 {
			utils.Logger.Warning(fmt.Sprintf("<%s> app: %d, command %d, returned Result-Code <%v>",
				utils.DiameterAgent, m.Header.ApplicationID, m.Header.CommandCode, rc))
		}
		return // no need for further processing
	}
	// cache message for ASR, RAR, or SNR
	handleTemplate := func(prefix string) {
		sessID, err := diamDP.FieldAsString([]string{"Session-Id"})
		if err != nil {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> failed retrieving Session-Id err: %s, message: %s",
					utils.DiameterAgent, err.Error(), m))
			diamErr(c, m, diam.UnableToComply, reqVars, da.cgrCfg, da.filterS)
			return
		}
		if errCh := engine.Cache.Set(utils.CacheDiameterMessages, prefix+sessID,
			&diamMsgData{c, m, reqVars}, nil, true, utils.NonTransactional); errCh != nil {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> failed message: %s to set Cache: %s",
					utils.DiameterAgent, m, errCh.Error()))
			diamErr(c, m, diam.UnableToComply, reqVars, da.cgrCfg, da.filterS)
			return
		}
	}
	if da.cgrCfg.DiameterAgentCfg().ASRTemplate != utils.EmptyString {
		handleTemplate(utils.MetaASR)
	}
	if da.cgrCfg.DiameterAgentCfg().RARTemplate != utils.EmptyString {
		handleTemplate(utils.MetaRAR)
	}

	cgrRplyNM := &utils.DataNode{Type: utils.NMMapType, Map: map[string]*utils.DataNode{}}
	opts := utils.MapStorage{}
	rply := utils.NewOrderedNavigableMap() // share it among different processors
	var processed bool
	for _, reqProcessor := range da.cgrCfg.DiameterAgentCfg().RequestProcessors {
		agReq := NewAgentRequest(diamDP, reqVars, cgrRplyNM, rply, opts,
			reqProcessor.Tenant, da.cgrCfg.GeneralCfg().DefaultTenant,
			utils.FirstNonEmpty(reqProcessor.Timezone,
				da.cgrCfg.GeneralCfg().DefaultTimezone), da.filterS, nil)
		if slices.Contains(reqProcessor.Filters, utils.ConcatenatedKey(utils.MetaString,
			utils.DynamicDataPrefix+utils.MetaVars+utils.NestingSep+utils.MetaCmd,
			utils.SLR)) { // check if request process is made for SLR requests by looking for filter: "*string:~*vars.*cmd:SLR"
			var hasSyPolicy bool // set default request if no *syPolicyFilters are found in original request
			for _, reqFields := range reqProcessor.RequestFields {
				if strings.HasPrefix(reqFields.Path, utils.MetaOpts+utils.NestingSep+utils.OptsSyPolicyFilters) {
					hasSyPolicy = true
					break
				}
			}
			if !hasSyPolicy {
				if err = agReq.SetFields(da.cgrCfg.TemplatesCfg()[da.cgrCfg.DiameterAgentCfg().SLRTemplate]); err != nil {
					utils.Logger.Warning(
						fmt.Sprintf("<%s> cannot process SLR, err: %s",
							utils.DiameterAgent, err.Error()))
					continue
				}
			}
		}
		var lclProcessed bool
		lclProcessed, err = processRequest(
			da.ctx,
			reqProcessor,
			agReq,
			utils.DiameterAgent, da.connMgr,
			da.cgrCfg.DiameterAgentCfg().SessionSConns,
			da.cgrCfg.DiameterAgentCfg().StatSConns,
			da.cgrCfg.DiameterAgentCfg().ThresholdSConns,
			da.filterS)
		if lclProcessed {
			processed = lclProcessed
		}
		if err != nil ||
			(lclProcessed && !reqProcessor.Flags.GetBool(utils.MetaContinue)) {
			break
		}
	}
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> error: %s processing message: %s",
				utils.DiameterAgent, err.Error(), m))
		diamErr(c, m, diam.UnableToComply, reqVars, da.cgrCfg, da.filterS)
		return
	}
	if !processed {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> no request processor enabled, ignoring message %s from %s",
				utils.DiameterAgent, m, c.RemoteAddr()))
		diamErr(c, m, diam.UnableToComply, reqVars, da.cgrCfg, da.filterS)
		return
	}
	a, err := diamAnswer(m, 0, false,
		rply, da.cgrCfg.GeneralCfg().DefaultTimezone)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> err: %s, replying to message: %+v",
				utils.DiameterAgent, err.Error(), m))
		diamErr(c, m, diam.UnableToComply, reqVars, da.cgrCfg, da.filterS)
		return
	}
	writeOnConn(c, a)
	if a.Header.CommandCode == diam.SessionTermination {
		sessID, _ := diamDP.FieldAsString([]string{"Session-Id"})     // Session-Id will always be present in sy templates
		originHst, _ := diamDP.FieldAsString([]string{"Origin-Host"}) // Session-Id will always be present in sy templates
		da.sySNRMux.Lock()
		delete(da.sySNR, sessID+originHst) // delete SNR locker for the session
		da.sySNRMux.Unlock()
	}
}

// V1DisconnectSession is part of the sessions.BiRPClient
func (da *DiameterAgent) V1DisconnectSession(ctx *context.Context, cgrEv utils.CGREvent, reply *string) (err error) {
	ssID, has := cgrEv.Event[utils.OriginID]
	if !has {
		utils.Logger.Info(
			fmt.Sprintf("<%s> cannot disconnect session, missing OriginID in event: %s",
				utils.DiameterAgent, utils.ToJSON(cgrEv.Event)))
		return utils.ErrMandatoryIeMissing
	}
	originID := ssID.(string)
	switch da.cgrCfg.DiameterAgentCfg().ForcedDisconnect {
	case utils.MetaNone:
		*reply = utils.OK
		return
	case utils.MetaASR:
		return da.sendASR(originID, reply)
	case utils.MetaRAR:
		return da.V1AlterSession(ctx, utils.CGREvent{Event: cgrEv.Event}, reply)
	default:
		return fmt.Errorf("Unsupported request type <%s>", da.cgrCfg.DiameterAgentCfg().ForcedDisconnect)
	}
}

func (da *DiameterAgent) sendASR(originID string, reply *string) (err error) {
	msg, has := engine.Cache.Get(utils.CacheDiameterMessages, utils.MetaASR+originID)
	if !has {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot retrieve message from cache with OriginID: <%s>",
				utils.DiameterAgent, originID))
		return utils.ErrMandatoryIeMissing
	}
	dmd := msg.(*diamMsgData)
	aReq := NewAgentRequest(
		newDADataProvider(dmd.c, dmd.m),
		dmd.vars, nil, nil, nil, nil,
		da.cgrCfg.GeneralCfg().DefaultTenant,
		da.cgrCfg.GeneralCfg().DefaultTimezone, da.filterS, nil)
	if err = aReq.SetFields(da.cgrCfg.TemplatesCfg()[da.cgrCfg.DiameterAgentCfg().ASRTemplate]); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot disconnect session with OriginID: <%s>, err: %s",
				utils.DiameterAgent, originID, err.Error()))
		return utils.ErrServerError
	}
	m := diam.NewRequest(dmd.m.Header.CommandCode,
		dmd.m.Header.ApplicationID, dmd.m.Dictionary())
	// RFC 6733 section 6.1.9: PXY flag is mandatory for ASR
	m.Header.CommandFlags |= diam.ProxiableFlag
	if err = updateDiamMsgFromNavMap(m, aReq.diamreq,
		da.cgrCfg.GeneralCfg().DefaultTimezone); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot disconnect session with OriginID: <%s>, err: %s",
				utils.DiameterAgent, originID, err.Error()))
		return utils.ErrServerError
	}
	if err = writeOnConn(dmd.c, m); err != nil {
		return utils.ErrServerError
	}
	*reply = utils.OK
	return
}

// V1AlterSession  sends a rar message to diameter client
func (da *DiameterAgent) V1AlterSession(ctx *context.Context, cgrEv utils.CGREvent, reply *string) (err error) {
	originID, err := cgrEv.FieldAsString(utils.OriginID)
	if err != nil {
		return fmt.Errorf("could not retrieve OriginID: %w", err)
	}
	if originID == "" {
		utils.Logger.Info(
			fmt.Sprintf("<%s> cannot send RAR, missing session ID",
				utils.DiameterAgent))
		return utils.ErrMandatoryIeMissing
	}
	msg, has := engine.Cache.Get(utils.CacheDiameterMessages, utils.MetaRAR+originID)
	if !has {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot retrieve message from cache with OriginID: <%s>",
				utils.DiameterAgent, originID))
		return utils.ErrMandatoryIeMissing
	}
	dmd := msg.(*diamMsgData)
	aReq := NewAgentRequest(
		newDADataProvider(dmd.c, dmd.m),
		dmd.vars, nil, nil, nil, nil,
		da.cgrCfg.GeneralCfg().DefaultTenant,
		da.cgrCfg.GeneralCfg().DefaultTimezone, da.filterS, nil)
	if err = aReq.SetFields(da.cgrCfg.TemplatesCfg()[da.cgrCfg.DiameterAgentCfg().RARTemplate]); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot send RAR with OriginID: <%s>, err: %s",
				utils.DiameterAgent, originID, err.Error()))
		return utils.ErrServerError
	}
	m := diam.NewRequest(diam.ReAuth,
		dmd.m.Header.ApplicationID, dmd.m.Dictionary())
	// (RFC 6733 section 8.3.1): PXY flag is mandatory for RAR
	m.Header.CommandFlags |= diam.ProxiableFlag
	if err = updateDiamMsgFromNavMap(m, aReq.diamreq,
		da.cgrCfg.GeneralCfg().DefaultTimezone); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot send RAR with OriginID: <%s>, err: %s",
				utils.DiameterAgent, originID, err.Error()))
		return utils.ErrServerError
	}
	raaCh := make(chan *diam.Message, 1)
	da.raaLck.Lock()
	da.raa[originID] = raaCh
	da.raaLck.Unlock()
	defer func() {
		da.raaLck.Lock()
		delete(da.raa, originID)
		da.raaLck.Unlock()
	}()
	if err = writeOnConn(dmd.c, m); err != nil {
		return utils.ErrServerError
	}
	select {
	case raa := <-raaCh:
		var avps []*diam.AVP
		if avps, err = raa.FindAVPsWithPath([]any{avp.ResultCode}, dict.UndefinedVendorID); err != nil {
			return
		}
		if len(avps) == 0 {
			return fmt.Errorf("Missing AVP")
		}
		var data any
		if data, err = diamAVPAsIface(avps[0]); err != nil {
			return
		} else if data != uint32(diam.Success) {
			return fmt.Errorf("Wrong result code: <%v>", data)
		}
	case <-time.After(time.Second):
		return utils.ErrTimedOut
	}
	*reply = utils.OK
	return
}

// handleRAA is used to handle all Re-Authorize Answers that are received
func (da *DiameterAgent) handleRAA(c diam.Conn, m *diam.Message) {
	avp, err := m.FindAVP(avp.SessionID, dict.UndefinedVendorID)
	if err != nil {
		return
	}
	originID, err := diamAVPAsString(avp)
	if err != nil {
		return
	}
	da.raaLck.Lock()
	ch, has := da.raa[originID]
	da.raaLck.Unlock()
	if !has {
		return
	}
	ch <- m
}

// sendConnStatusReport reports connection status changes to StatS and ThresholdS.
func (da *DiameterAgent) sendConnStatusReport(metadata *smpeer.Metadata, status, localAddr, remoteAddr string) {
	daCfg := da.cgrCfg.DiameterAgentCfg()
	if len(daCfg.StatSConns) == 0 && len(daCfg.ThresholdSConns) == 0 {
		return // nothing to do
	}

	ev := &utils.CGREvent{
		Tenant: da.cgrCfg.GeneralCfg().DefaultTenant,
		ID:     utils.GenUUID(),
		Time:   utils.TimePointer(time.Now()),
		Event: map[string]any{
			utils.ConnLocalAddr:  localAddr,
			utils.ConnRemoteAddr: remoteAddr,
			utils.OriginHost:     metadata.OriginHost,
			utils.OriginRealm:    metadata.OriginRealm,
			utils.ConnStatus:     status,
			utils.Source:         utils.DiameterAgent,
		},
		APIOpts: map[string]any{
			utils.MetaEventType: utils.EventConnectionStatusReport,
		},
	}

	if len(daCfg.StatSConns) != 0 {
		ev.APIOpts[utils.OptsStatsProfileIDs] = daCfg.ConnStatusStatQueueIDs
		var reply []string
		if err := da.connMgr.Call(context.TODO(), daCfg.StatSConns,
			utils.StatSv1ProcessEvent, ev, &reply); err != nil {
			utils.Logger.Err(fmt.Sprintf("failed to process %s event in %s: %v",
				utils.EventConnectionStatusReport, utils.StatS, err))
		}
		delete(ev.APIOpts, utils.OptsStatsProfileIDs)
	}
	if len(daCfg.ThresholdSConns) != 0 {
		ev.APIOpts[utils.OptsThresholdsProfileIDs] = daCfg.ConnStatusThresholdIDs
		var reply []string
		if err := da.connMgr.Call(context.TODO(), daCfg.ThresholdSConns,
			utils.ThresholdSv1ProcessEvent, ev, &reply); err != nil {
			utils.Logger.Err(fmt.Sprintf("failed to process %s event in %s: %v",
				utils.EventConnectionStatusReport, utils.ThresholdS, err))
		}
	}
}

// handleConns handles all connections to the agent and registers them for DPR and SNR support.
func (da *DiameterAgent) handleConns(peers <-chan diam.Conn) {
	for c := range peers {
		localAddr, remoteAddr := c.LocalAddr().String(), c.RemoteAddr().String()
		meta, ok := smpeer.FromContext(c.Context())
		if !ok {
			utils.Logger.Warning(fmt.Sprintf(
				"<%s> could not extract peer metadata from connection %s, skipping status tracking",
				utils.DiameterAgent, remoteAddr))
			continue
		}
		da.peersLck.Lock()
		da.peers[remoteAddr] = c
		da.peersLck.Unlock()
		connStatus := utils.ConnStatusUp
		da.sendConnStatusReport(meta, connStatus, localAddr, remoteAddr)
		go func() {
			// Use hybrid approach to detect connection closure. CloseNotify() may not
			// fire if the serve() goroutine is blocked in Read(), so we also perform
			// periodic write checks as a fallback.
			// TODO: Remove fallback once go-diameter fixes CloseNotify race condition.
			defer func() {
				da.peersLck.Lock()
				delete(da.peers, remoteAddr)
				da.peersLck.Unlock()
				da.sendConnStatusReport(meta, utils.ConnStatusDown, localAddr, remoteAddr)
			}()

			closeChan := c.(diam.CloseNotifier).CloseNotify()

			// Setup optional health check ticker. If interval is 0, tickChan remains nil
			// and that select case blocks forever, effectively disabling periodic checks.
			var tickChan <-chan time.Time
			interval := da.cgrCfg.DiameterAgentCfg().ConnHealthCheckInterval
			if interval > 0 {
				ticker := time.NewTicker(interval)
				defer ticker.Stop()
				tickChan = ticker.C
			}

			for {
				select {
				case <-closeChan:
					return
				case <-tickChan:
					// Periodic health check: write 0 bytes to detect broken connections.
					if _, err := c.Connection().Write([]byte{}); err != nil {
						return
					}
				}
			}
		}()
	}
}

// handleDPA is used to handle all DisconnectPeer Answers that are received
func (da *DiameterAgent) handleDPA(c diam.Conn, m *diam.Message) {
	remoteAddr := c.RemoteAddr().String()
	da.dpaLck.Lock()
	ch, has := da.dpa[remoteAddr]
	da.dpaLck.Unlock()
	if !has {
		return
	}
	ch <- m
	c.Close()
}

// V1DisconnectPeer sends a DPR message to diameter client.
// Looks up connection by RemoteAddr if provided, otherwise by OriginHost+OriginRealm.
func (da *DiameterAgent) V1DisconnectPeer(ctx *context.Context, args *utils.DPRArgs, reply *string) (err error) {
	if args == nil {
		utils.Logger.Info(
			fmt.Sprintf("<%s> cannot send DPR, missing arguments",
				utils.DiameterAgent))
		return utils.ErrMandatoryIeMissing
	}

	if args.DisconnectCause < 0 || args.DisconnectCause > 2 {
		return errors.New("WRONG_DISCONNECT_CAUSE")
	}

	var conn diam.Conn
	var key string

	da.peersLck.Lock()
	if args.RemoteAddr != "" {
		// Direct lookup by RemoteAddr if provided
		key = args.RemoteAddr
		conn = da.peers[key]
	} else {
		// Fallback: scan for first connection matching OriginHost+OriginRealm
		for rAddr, c := range da.peers {
			meta, ok := smpeer.FromContext(c.Context())
			if ok &&
				string(meta.OriginHost) == args.OriginHost &&
				string(meta.OriginRealm) == args.OriginRealm {
				key = rAddr
				conn = c
				break
			}
		}
	}
	da.peersLck.Unlock()

	if conn == nil {
		return utils.ErrNotFound
	}

	// RFC 6733 Section 5.4.1: DPR contains sender's Origin-Host/Realm
	m := diam.NewRequest(diam.DisconnectPeer,
		diam.CHARGING_CONTROL_APP_ID, da.dictionary)
	m.NewAVP(avp.OriginHost, avp.Mbit, 0,
		datatype.DiameterIdentity(da.cgrCfg.DiameterAgentCfg().OriginHost))
	m.NewAVP(avp.OriginRealm, avp.Mbit, 0,
		datatype.DiameterIdentity(da.cgrCfg.DiameterAgentCfg().OriginRealm))
	m.NewAVP(avp.DisconnectCause, avp.Mbit, 0, datatype.Enumerated(args.DisconnectCause))

	dpaCh := make(chan *diam.Message, 1)
	da.dpaLck.Lock()
	da.dpa[key] = dpaCh
	da.dpaLck.Unlock()
	defer func() {
		da.dpaLck.Lock()
		delete(da.dpa, key)
		da.dpaLck.Unlock()
	}()

	if err = writeOnConn(conn, m); err != nil {
		return utils.ErrServerError
	}

	select {
	case dpa := <-dpaCh:
		var avps []*diam.AVP
		if avps, err = dpa.FindAVPsWithPath([]any{avp.ResultCode}, dict.UndefinedVendorID); err != nil {
			return
		}
		if len(avps) == 0 {
			return fmt.Errorf("Missing AVP")
		}
		var data any
		if data, err = diamAVPAsIface(avps[0]); err != nil {
			return
		} else if data != uint32(diam.Success) {
			return fmt.Errorf("Wrong result code: <%v>", data)
		}
	case <-time.After(10 * time.Second):
		return utils.ErrTimedOut
	}
	*reply = utils.OK
	return
}

// V1GetActiveSessionIDs is part of the sessions.BiRPClient
func (da *DiameterAgent) V1GetActiveSessionIDs(*context.Context, string,
	*[]*sessions.SessionID) error {
	return utils.ErrNotImplemented
}

// V1WarnDisconnect is used to implement the sessions.BiRPClient interface
func (*DiameterAgent) V1WarnDisconnect(*context.Context, map[string]any, *string) error {
	return utils.ErrNotImplemented
}

// V1SpendingStatusNotification creates and sends SNR to diameter agent
func (da *DiameterAgent) V1SpendingStatusNotification(_ *context.Context, cgrEv *utils.CGREvent, reply *string) (err error) {
	ssID, err := cgrEv.FieldAsString(utils.OriginID)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot send SNR, missing OriginID in event: %s",
				utils.DiameterAgent, utils.ToJSON(cgrEv.Event)))
		return utils.NewErrMandatoryIeMissing(utils.OriginID)
	}
	// try to get the conection from registered peers using RemoteAddress or PeerOriginHost and PeerOriginRealm if RemoteAddress isnt found
	remoteHost, err := cgrEv.OptAsString(utils.RemoteHost)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> RemoteHost not found in SNR event, trying to find peer using PeerOriginHost and PeerOriginHost: %s",
				utils.DiameterAgent, utils.ToJSON(cgrEv.Event)))
	}
	peerOriginHost, err := cgrEv.OptAsString(utils.PeerOriginHost)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot send SNR, missing PeerOriginHost in event: %s",
				utils.DiameterAgent, utils.ToJSON(cgrEv.Event)))
		return utils.NewErrMandatoryIeMissing(utils.PeerOriginHost)
	}
	peerOriginRealm, err := cgrEv.OptAsString(utils.PeerOriginRealm)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot send SNR, missing PeerOriginRealm in event: %s",
				utils.DiameterAgent, utils.ToJSON(cgrEv.Event)))
		return utils.NewErrMandatoryIeMissing(utils.PeerOriginRealm)
	}
	originHost, err := cgrEv.FieldAsString(utils.OriginHost)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot send SNR, missing OriginHost in event: %s",
				utils.DiameterAgent, utils.ToJSON(cgrEv.Event)))
		return utils.NewErrMandatoryIeMissing(utils.OriginHost)
	}

	// the first connection matching OriginHost and OriginRealm
	conn := da.findPeerConn(remoteHost, peerOriginHost, peerOriginRealm)
	if conn == nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> could't retrieve a peer conection from OriginID <%s>, PeerOriginHost <%v> and PeerOriginRealm <%v>",
				utils.DiameterAgent, ssID, peerOriginHost, peerOriginRealm))
		return utils.ErrMandatoryIeMissing
	}

	appID, err := cgrEv.FieldAsInt32(utils.AuthApplicationId)
	if err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%s> cannot send SNR, missing AuthApplicationId in event: %s",
				utils.DiameterAgent, utils.ToJSON(cgrEv.Event)))
		return utils.ErrMandatoryIeMissing
	}
	sessionMessage := diam.NewRequest(SSN, uint32(appID), da.dictionary)
	vars := &utils.DataNode{
		Type: utils.NMMapType,
		Map: map[string]*utils.DataNode{
			utils.OriginHost:  utils.NewLeafNode(da.cgrCfg.DiameterAgentCfg().OriginHost),
			utils.OriginRealm: utils.NewLeafNode(da.cgrCfg.DiameterAgentCfg().OriginRealm),
			utils.ProductName: utils.NewLeafNode(da.cgrCfg.DiameterAgentCfg().ProductName),
			utils.RemoteHost:  utils.NewLeafNode(conn.RemoteAddr().String()),
			utils.MetaAppID:   utils.NewLeafNode(uint32(sessionMessage.Header.ApplicationID)),
			utils.MetaCmd:     utils.NewLeafNode(utils.SNR),
		},
	}
	aReq := NewAgentRequest(
		utils.MapStorage(cgrEv.Event),
		vars, nil, nil, utils.MapStorage(cgrEv.APIOpts), nil,
		da.cgrCfg.GeneralCfg().DefaultTenant,
		da.cgrCfg.GeneralCfg().DefaultTimezone, da.filterS, nil)
	passFilters := false // take from template if it didnt pass any RequestProcessors filters
	for _, reqProcessor := range da.cgrCfg.DiameterAgentCfg().RequestProcessors {
		if pass, err := da.filterS.Pass(aReq.Tenant,
			reqProcessor.Filters, aReq); err != nil {
			return err
		} else if !pass {
			continue
		}
		passFilters = true
		if err = aReq.SetFields(reqProcessor.RequestFields); err != nil {
			return
		}
	}
	if !passFilters { // take from *snr template if it didnt pass any RequestProcessors filters
		if err = aReq.SetFields(da.cgrCfg.TemplatesCfg()[da.cgrCfg.DiameterAgentCfg().SNRTemplate]); err != nil {
			utils.Logger.Warning(
				fmt.Sprintf("<%s> cannot send SNR with OriginID <%s> and OriginHost <%v>, err: <%v>",
					utils.DiameterAgent, ssID, originHost, err))
			return utils.ErrServerError
		}
	}
	m := diam.NewRequest(SSN, // SSN is Spending Status Notification command code
		sessionMessage.Header.ApplicationID, sessionMessage.Dictionary())
	// TS 29.219 section 5.6.3: PXY flag is mandatory for SNR
	m.Header.CommandFlags |= diam.ProxiableFlag
	if err = updateDiamMsgFromNavMap(m, aReq.diamreq,
		da.cgrCfg.GeneralCfg().DefaultTimezone); err != nil {
		utils.Logger.Warning(
			fmt.Sprintf("<%v> cannot send SNR session with OriginID <%s>and  OriginHost <%v>, err: <%v>",
				utils.DiameterAgent, ssID, originHost, err))
		return utils.ErrServerError
	}

	key := ssID + originHost
	replyTimeout := da.cgrCfg.GeneralCfg().ReplyTimeout

	// Serialize SNRs per session: wait for the previous SNR of this session to
	// finish. No mutex is held while waiting.
	da.sySNRMux.Lock()
	currentSNR, has := da.sySNR[key]
	if !has {
		currentSNR = make(chan struct{}, 1)
		currentSNR <- struct{}{}
		da.sySNR[key] = currentSNR
	}
	da.sySNRMux.Unlock()

	select {
	case <-currentSNR:
	case <-time.After(replyTimeout):
		utils.Logger.Warning(
			fmt.Sprintf("<%s> Timed out after %v waiting for previous SNR to finish for OriginID: <%s> and OriginHost: <%s>",
				utils.DiameterAgent, replyTimeout, ssID, originHost))
		return utils.ErrTimedOut
	}

	defer func() { // always give the token back, whatever path we exit through
		select {
		case currentSNR <- struct{}{}:
		default: // cannot happen (cap 1, we hold the token), but never block
		}
	}()

	// Register the SNA waiter before sending so the answer cannot be missed.
	snaCh := make(chan struct{}, 1)
	da.sySNAMux.Lock()
	da.sySNA[key] = snaCh
	da.sySNAMux.Unlock()
	defer func() {
		da.sySNAMux.Lock()
		if da.sySNA[key] == snaCh { // only remove our own registration
			delete(da.sySNA, key)
		}
		da.sySNAMux.Unlock()
	}()

	if err = writeOnConn(conn, m); err != nil { // send SNR to the diameter client
		return utils.ErrServerError
	}

	select {
	case <-snaCh: // SNA received
		*reply = utils.OK
		return nil
	case <-time.After(replyTimeout):
		utils.Logger.Warning(
			fmt.Sprintf("<%s> Failed to receive SNA with OriginID: <%s> and OriginHost: <%s>. Timed out after %v",
				utils.DiameterAgent, ssID, originHost, replyTimeout))
		return utils.ErrTimedOut
	}
}

// findPeerConn returns the connection for a Sy peer. It first tries the exact
// RemoteHost address, then falls back to any live connection whose CER identity
// (Origin-Host/Origin-Realm) matches, e.g. the same client after a reconnect.
// Not thread-safe
func (da *DiameterAgent) findPeerConn(remoteHost, originHost, originRealm string) diam.Conn {
	da.peersLck.Lock()
	defer da.peersLck.Unlock()
	if remoteHost != "" {
		if c, has := da.peers[remoteHost]; has {
			return c
		}
	}
	for _, c := range da.peers {
		if peer, ok := smpeer.FromContext(c.Context()); ok &&
			string(peer.OriginHost) == originHost &&
			string(peer.OriginRealm) == originRealm {
			return c
		}
	}
	return nil
}
