// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"time"

	"github.com/cgrates/cgrates/utils"
)

const (
	SessionsAccountsDftOpt               = false
	SessionsRatesDftOpt                  = false
	SessionsAttributesDftOpt             = false
	SessionsEEsDftOpt                    = false
	SessionsChargersDftOpt               = false
	SessionsResourcesDftOpt              = false
	SessionsIPsDftOpt                    = false
	SessionsRoutesDftOpt                 = false
	SessionsStatsDftOpt                  = false
	SessionsThresholdsDftOpt             = false
	SessionsInitiateDftOpt               = false
	SessionsUpdateDftOpt                 = false
	SessionsTerminateDftOpt              = false
	SessionsMessageDftOpt                = false
	SessionsAttributesDerivedReplyDftOpt = false
	SessionsBlockerErrorDftOpt           = false
	SessionsResourcesAuthorizeDftOpt     = false
	SessionsResourcesAllocateDftOpt      = false
	SessionsResourcesReleaseDftOpt       = false
	SessionsResourcesDerivedReplyDftOpt  = false
	SessionsIPsAuthorizeDftOpt           = false
	SessionsIPsAllocateDftOpt            = false
	SessionsIPsReleaseDftOpt             = false
	SessionsRoutesDerivedReplyDftOpt     = false
	SessionsStatsDerivedReplyDftOpt      = false
	SessionsThresholdsDerivedReplyDftOpt = false
	SessionsMaxUsageDftOpt               = false
	SessionsTTLDftOpt                    = 0
	SessionsChargeableDftOpt             = true
	SessionsTTLMaxDelayDftOpt            = 0
	SessionsAutoChargeIntervalDftOpt     = 0
)

var SessionsAlterableFieldsDftOpt = []string{}

type SessionsOpts struct {
	Accounts               []*DynamicBoolOpt
	Rates                  []*DynamicBoolOpt
	Attributes             []*DynamicBoolOpt
	Chargers               []*DynamicBoolOpt
	Resources              []*DynamicBoolOpt
	IPs                    []*DynamicBoolOpt
	Routes                 []*DynamicBoolOpt
	Stats                  []*DynamicBoolOpt
	Thresholds             []*DynamicBoolOpt
	Authorize              []*DynamicBoolOpt
	Debit                  []*DynamicBoolOpt
	Refund                 []*DynamicBoolOpt
	Initiate               []*DynamicBoolOpt
	Update                 []*DynamicBoolOpt
	Terminate              []*DynamicBoolOpt
	Message                []*DynamicBoolOpt
	AttributesDerivedReply []*DynamicBoolOpt
	BlockerError           []*DynamicBoolOpt
	ResourcesAuthorize     []*DynamicBoolOpt
	ResourcesAllocate      []*DynamicBoolOpt
	ResourcesRelease       []*DynamicBoolOpt
	ResourcesDerivedReply  []*DynamicBoolOpt
	ResourcesUsageID       []*DynamicStringOpt
	ResourcesUnits         []*DynamicIntOpt
	IPsAuthorize           []*DynamicBoolOpt
	IPsAllocate            []*DynamicBoolOpt
	IPsRelease             []*DynamicBoolOpt
	RoutesDerivedReply     []*DynamicBoolOpt
	StatsDerivedReply      []*DynamicBoolOpt
	ThresholdsDerivedReply []*DynamicBoolOpt
	MaxUsage               []*DynamicBoolOpt
	InterimConsumed        []*DynamicDecimalOpt
	InterimUsage           []*DynamicDecimalOpt
	TotalUsage             []*DynamicDecimalOpt
	Usage                  []*DynamicDecimalOpt
	ForceUsage             []*DynamicBoolOpt
	TTL                    []*DynamicDurationOpt
	Chargeable             []*DynamicBoolOpt
	TTLLastUsage           []*DynamicDurationPointerOpt
	TTLLastUsed            []*DynamicDurationPointerOpt
	TTLMaxDelay            []*DynamicDurationOpt
	TTLUsage               []*DynamicDurationPointerOpt
	CGRid                  []*DynamicStringOpt
	OriginID               []*DynamicStringOpt
	HostID                 []*DynamicStringOpt
	AccountsForceUsage     []*DynamicBoolOpt
	AccountsAuthorize      []*DynamicBoolOpt
	AccountsDebit          []*DynamicBoolOpt
	AccountsRefund         []*DynamicBoolOpt
	Session                []*DynamicBoolOpt
	AutoChargeInterval     []*DynamicDurationOpt
	AutoChargeUsage        []*DynamicDecimalOpt
	AutoChargeMinGranted   []*DynamicDecimalOpt
	EEs                    []*DynamicBoolOpt
	EEsIDs                 []*DynamicStringOpt
	UR                     []*DynamicBoolOpt // UsageRecord generation
	AlterableFields        []*DynamicStringSliceOpt
}

// SessionSCfg is the config section for SessionS
type SessionSCfg struct {
	Enabled             bool
	ListenBiJSON        string
	ListenBiGob         string
	SessionIndexes      utils.StringSet
	ClientProtocol      float64
	StoreInterval       time.Duration
	ChannelSyncInterval time.Duration
	ChannelSyncTimeout  time.Duration
	TerminateAttempts   int
	TTLRequestFields    []*FCTemplate
	Conns               map[string][]*DynamicConns
	STIRCfg             *STIRcfg
	Opts                *SessionsOpts
}

// loadSessionSCfg loads the SessionS section of the configuration
func (scfg *SessionSCfg) Load(ctx context.Context, jsnCfg ConfigDB, cfg *CGRConfig) (err error) {
	jsnSessionSCfg := new(SessionSJsonCfg)
	if err = jsnCfg.GetSection(ctx, SessionSJSON, jsnSessionSCfg); err != nil {
		return
	}
	return scfg.loadFromJSONCfg(jsnSessionSCfg, cfg.templates)
}

func (sesOpts *SessionsOpts) loadFromJSONCfg(jsnCfg *SessionsOptsJson) error {
	if jsnCfg == nil {
		return nil
	}
	if jsnCfg.Accounts != nil {
		opt, err := IfaceToBoolDynamicOpts(jsnCfg.Accounts)
		if err != nil {
			return err
		}
		sesOpts.Accounts = append(opt, sesOpts.Accounts...)
	}
	if jsnCfg.Rates != nil {
		opt, err := IfaceToBoolDynamicOpts(jsnCfg.Rates)
		if err != nil {
			return err
		}
		sesOpts.Rates = append(opt, sesOpts.Rates...)
	}
	if jsnCfg.Attributes != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Attributes)
		if err != nil {
			return err
		}
		sesOpts.Attributes = append(opts, sesOpts.Attributes...)
	}
	if jsnCfg.Chargers != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Chargers)
		if err != nil {
			return err
		}
		sesOpts.Chargers = append(opts, sesOpts.Chargers...)
	}
	if jsnCfg.Resources != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Resources)
		if err != nil {
			return err
		}
		sesOpts.Resources = append(opts, sesOpts.Resources...)
	}
	if jsnCfg.IPs != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.IPs)
		if err != nil {
			return err
		}
		sesOpts.IPs = append(opts, sesOpts.IPs...)
	}
	if jsnCfg.Routes != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Routes)
		if err != nil {
			return err
		}
		sesOpts.Routes = append(opts, sesOpts.Routes...)
	}
	if jsnCfg.Stats != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Stats)
		if err != nil {
			return err
		}
		sesOpts.Stats = append(opts, sesOpts.Stats...)
	}
	if jsnCfg.Thresholds != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Thresholds)
		if err != nil {
			return err
		}
		sesOpts.Thresholds = append(opts, sesOpts.Thresholds...)
	}
	if jsnCfg.Authorize != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Authorize)
		if err != nil {
			return err
		}
		sesOpts.Authorize = append(opts, sesOpts.Authorize...)
	}
	if jsnCfg.Debit != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Debit)
		if err != nil {
			return err
		}
		sesOpts.Debit = append(opts, sesOpts.Debit...)
	}
	if jsnCfg.Refund != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Refund)
		if err != nil {
			return err
		}
		sesOpts.Refund = append(opts, sesOpts.Refund...)
	}
	if jsnCfg.Initiate != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Initiate)
		if err != nil {
			return err
		}
		sesOpts.Initiate = append(opts, sesOpts.Initiate...)
	}
	if jsnCfg.Update != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Update)
		if err != nil {
			return err
		}
		sesOpts.Update = append(opts, sesOpts.Update...)
	}
	if jsnCfg.Terminate != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Terminate)
		if err != nil {
			return err
		}
		sesOpts.Terminate = append(opts, sesOpts.Terminate...)
	}
	if jsnCfg.Message != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Message)
		if err != nil {
			return err
		}
		sesOpts.Message = append(opts, sesOpts.Message...)
	}
	if jsnCfg.AttributesDerivedReply != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.AttributesDerivedReply)
		if err != nil {
			return err
		}
		sesOpts.AttributesDerivedReply = append(opts, sesOpts.AttributesDerivedReply...)
	}
	if jsnCfg.BlockerError != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.BlockerError)
		if err != nil {
			return err
		}
		sesOpts.BlockerError = append(opts, sesOpts.BlockerError...)
	}
	if jsnCfg.ResourcesAuthorize != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.ResourcesAuthorize)
		if err != nil {
			return err
		}
		sesOpts.ResourcesAuthorize = append(opts, sesOpts.ResourcesAuthorize...)
	}
	if jsnCfg.ResourcesAllocate != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.ResourcesAllocate)
		if err != nil {
			return err
		}
		sesOpts.ResourcesAllocate = append(opts, sesOpts.ResourcesAllocate...)
	}
	if jsnCfg.ResourcesRelease != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.ResourcesRelease)
		if err != nil {
			return err
		}
		sesOpts.ResourcesRelease = append(opts, sesOpts.ResourcesRelease...)
	}
	if jsnCfg.ResourcesDerivedReply != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.ResourcesDerivedReply)
		if err != nil {
			return err
		}
		sesOpts.ResourcesDerivedReply = append(opts, sesOpts.ResourcesDerivedReply...)
	}
	if jsnCfg.ResourcesUsageID != nil {
		opts, err := InterfaceToDynamicStringOpts(jsnCfg.ResourcesUsageID)
		if err != nil {
			return err
		}
		sesOpts.ResourcesUsageID = append(opts, sesOpts.ResourcesUsageID...)
	}
	if jsnCfg.ResourcesUnits != nil {
		opts, err := IfaceToIntDynamicOpts(jsnCfg.ResourcesUnits)
		if err != nil {
			return err
		}
		sesOpts.ResourcesUnits = append(opts, sesOpts.ResourcesUnits...)
	}
	if jsnCfg.IPsAuthorize != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.IPsAuthorize)
		if err != nil {
			return err
		}
		sesOpts.IPsAuthorize = append(opts, sesOpts.IPsAuthorize...)
	}
	if jsnCfg.IPsAllocate != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.IPsAllocate)
		if err != nil {
			return err
		}
		sesOpts.IPsAllocate = append(opts, sesOpts.IPsAllocate...)
	}
	if jsnCfg.IPsRelease != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.IPsRelease)
		if err != nil {
			return err
		}
		sesOpts.IPsRelease = append(opts, sesOpts.IPsRelease...)
	}
	if jsnCfg.RoutesDerivedReply != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.RoutesDerivedReply)
		if err != nil {
			return err
		}
		sesOpts.RoutesDerivedReply = append(opts, sesOpts.RoutesDerivedReply...)
	}
	if jsnCfg.StatsDerivedReply != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.StatsDerivedReply)
		if err != nil {
			return err
		}
		sesOpts.StatsDerivedReply = append(opts, sesOpts.StatsDerivedReply...)
	}
	if jsnCfg.ThresholdsDerivedReply != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.ThresholdsDerivedReply)
		if err != nil {
			return err
		}
		sesOpts.ThresholdsDerivedReply = append(opts, sesOpts.ThresholdsDerivedReply...)
	}
	if jsnCfg.MaxUsage != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.MaxUsage)
		if err != nil {
			return err
		}
		sesOpts.MaxUsage = append(opts, sesOpts.MaxUsage...)
	}
	if jsnCfg.InterimConsumed != nil {
		opts, err := IfaceToDecimalBigDynamicOpts(jsnCfg.InterimConsumed)
		if err != nil {
			return err
		}
		sesOpts.InterimConsumed = append(opts, sesOpts.InterimConsumed...)
	}
	if jsnCfg.InterimUsage != nil {
		opts, err := IfaceToDecimalBigDynamicOpts(jsnCfg.InterimUsage)
		if err != nil {
			return err
		}
		sesOpts.InterimUsage = append(opts, sesOpts.InterimUsage...)
	}
	if jsnCfg.TotalUsage != nil {
		opts, err := IfaceToDecimalBigDynamicOpts(jsnCfg.TotalUsage)
		if err != nil {
			return err
		}
		sesOpts.TotalUsage = append(opts, sesOpts.TotalUsage...)
	}
	if jsnCfg.Usage != nil {
		opts, err := IfaceToDecimalBigDynamicOpts(jsnCfg.Usage)
		if err != nil {
			return err
		}
		sesOpts.Usage = append(opts, sesOpts.Usage...)
	}
	if jsnCfg.ForceUsage != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.ForceUsage)
		if err != nil {
			return err
		}
		sesOpts.ForceUsage = append(opts, sesOpts.ForceUsage...)
	}
	if jsnCfg.TTL != nil {
		ttl, err := IfaceToDurationDynamicOpts(jsnCfg.TTL)
		if err != nil {
			return err
		}
		sesOpts.TTL = append(ttl, sesOpts.TTL...)
	}
	if jsnCfg.Chargeable != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Chargeable)
		if err != nil {
			return err
		}
		sesOpts.Chargeable = append(opts, sesOpts.Chargeable...)
	}
	if jsnCfg.TTLLastUsage != nil {
		lastUsage, err := IfaceToDurationPointerDynamicOpts(jsnCfg.TTLLastUsage)
		if err != nil {
			return err
		}
		sesOpts.TTLLastUsage = append(lastUsage, sesOpts.TTLLastUsage...)
	}
	if jsnCfg.TTLLastUsed != nil {
		lastUsed, err := IfaceToDurationPointerDynamicOpts(jsnCfg.TTLLastUsed)
		if err != nil {
			return err
		}
		sesOpts.TTLLastUsed = append(lastUsed, sesOpts.TTLLastUsed...)
	}
	if jsnCfg.TTLMaxDelay != nil {
		maxDelay, err := IfaceToDurationDynamicOpts(jsnCfg.TTLMaxDelay)
		if err != nil {
			return err
		}
		sesOpts.TTLMaxDelay = append(maxDelay, sesOpts.TTLMaxDelay...)
	}
	if jsnCfg.TTLUsage != nil {
		usage, err := IfaceToDurationPointerDynamicOpts(jsnCfg.TTLUsage)
		if err != nil {
			return err
		}
		sesOpts.TTLUsage = append(usage, sesOpts.TTLUsage...)
	}
	if jsnCfg.CGRid != nil {
		opts, err := InterfaceToDynamicStringOpts(jsnCfg.CGRid)
		if err != nil {
			return err
		}
		sesOpts.CGRid = append(opts, sesOpts.CGRid...)
	}
	if jsnCfg.OriginID != nil {
		originID, err := InterfaceToDynamicStringOpts(jsnCfg.OriginID)
		if err != nil {
			return err
		}
		sesOpts.OriginID = append(originID, sesOpts.OriginID...)
	}
	if jsnCfg.HostID != nil {
		opts, err := InterfaceToDynamicStringOpts(jsnCfg.HostID)
		if err != nil {
			return err
		}
		sesOpts.HostID = append(opts, sesOpts.HostID...)
	}
	if jsnCfg.AccountsForceUsage != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.AccountsForceUsage)
		if err != nil {
			return err
		}
		sesOpts.AccountsForceUsage = append(opts, sesOpts.AccountsForceUsage...)
	}
	if jsnCfg.AccountsAuthorize != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.AccountsAuthorize)
		if err != nil {
			return err
		}
		sesOpts.AccountsAuthorize = append(opts, sesOpts.AccountsAuthorize...)
	}
	if jsnCfg.AccountsDebit != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.AccountsDebit)
		if err != nil {
			return err
		}
		sesOpts.AccountsDebit = append(opts, sesOpts.AccountsDebit...)
	}
	if jsnCfg.AccountsRefund != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.AccountsRefund)
		if err != nil {
			return err
		}
		sesOpts.AccountsRefund = append(opts, sesOpts.AccountsRefund...)
	}
	if jsnCfg.Session != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.Session)
		if err != nil {
			return err
		}
		sesOpts.Session = append(opts, sesOpts.Session...)
	}
	if jsnCfg.AutoChargeInterval != nil {
		aCInterval, err := IfaceToDurationDynamicOpts(jsnCfg.AutoChargeInterval)
		if err != nil {
			return err
		}
		sesOpts.AutoChargeInterval = append(aCInterval, sesOpts.AutoChargeInterval...)
	}
	if jsnCfg.AutoChargeUsage != nil {
		opts, err := IfaceToDecimalBigDynamicOpts(jsnCfg.AutoChargeUsage)
		if err != nil {
			return err
		}
		sesOpts.AutoChargeUsage = append(opts, sesOpts.AutoChargeUsage...)
	}
	if jsnCfg.AutoChargeMinGranted != nil {
		opts, err := IfaceToDecimalBigDynamicOpts(jsnCfg.AutoChargeMinGranted)
		if err != nil {
			return err
		}
		sesOpts.AutoChargeMinGranted = append(opts, sesOpts.AutoChargeMinGranted...)
	}
	if jsnCfg.EEs != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.EEs)
		if err != nil {
			return err
		}
		sesOpts.EEs = append(opts, sesOpts.EEs...)
	}
	if jsnCfg.EEsIDs != nil {
		opts, err := InterfaceToDynamicStringOpts(jsnCfg.EEsIDs)
		if err != nil {
			return err
		}
		sesOpts.EEsIDs = append(opts, sesOpts.EEsIDs...)
	}
	if jsnCfg.UR != nil {
		opts, err := IfaceToBoolDynamicOpts(jsnCfg.UR)
		if err != nil {
			return err
		}
		sesOpts.UR = append(opts, sesOpts.UR...)
	}
	if jsnCfg.AlterableFields != nil {
		sesOpts.AlterableFields = append(sesOpts.AlterableFields, jsnCfg.AlterableFields...)
	}
	return nil
}

func (scfg *SessionSCfg) loadFromJSONCfg(jsnCfg *SessionSJsonCfg, msgTemplates map[string][]*FCTemplate) (err error) {
	if jsnCfg == nil {
		return nil
	}
	if jsnCfg.Enabled != nil {
		scfg.Enabled = *jsnCfg.Enabled
	}
	if jsnCfg.ListenBiJSON != nil {
		scfg.ListenBiJSON = *jsnCfg.ListenBiJSON
	}
	if jsnCfg.ListenBiGob != nil {
		scfg.ListenBiGob = *jsnCfg.ListenBiGob
	}
	if jsnCfg.SessionIndexes != nil {
		scfg.SessionIndexes = utils.NewStringSet(*jsnCfg.SessionIndexes)
	}
	if jsnCfg.ClientProtocol != nil {
		scfg.ClientProtocol = *jsnCfg.ClientProtocol
	}
	if jsnCfg.StoreInterval != nil {
		if scfg.StoreInterval, err = utils.ParseDurationWithNanosecs(*jsnCfg.StoreInterval); err != nil {
			return err
		}
	}
	if jsnCfg.ChannelSyncInterval != nil {
		if scfg.ChannelSyncInterval, err = utils.ParseDurationWithNanosecs(*jsnCfg.ChannelSyncInterval); err != nil {
			return err
		}
	}
	if jsnCfg.ChannelSyncTimeout != nil {
		if scfg.ChannelSyncTimeout, err = utils.ParseDurationWithNanosecs(*jsnCfg.ChannelSyncTimeout); err != nil {
			return err
		}
	}
	if jsnCfg.TerminateAttempts != nil {
		scfg.TerminateAttempts = *jsnCfg.TerminateAttempts
	}
	if jsnCfg.TTLRequestFields != nil {
		if scfg.TTLRequestFields, err = FCTemplatesFromFCTemplatesJSONCfg(*jsnCfg.TTLRequestFields); err != nil {
			return
		}
		if tpls, err := InflateTemplates(scfg.TTLRequestFields, msgTemplates); err != nil {
			return err
		} else if tpls != nil {
			scfg.TTLRequestFields = tpls
		}
	}
	if jsnCfg.Stir != nil {
		if err = scfg.STIRCfg.loadFromJSONCfg(jsnCfg.Stir); err != nil {
			return
		}
	}
	if jsnCfg.Opts != nil {
		if err = scfg.Opts.loadFromJSONCfg(jsnCfg.Opts); err != nil {
			return
		}
	}
	if jsnCfg.Conns != nil {
		tagged := TagConns(jsnCfg.Conns)
		for connType, opts := range tagged {
			scfg.Conns[connType] = opts
		}
	}
	return
}

// AsMapInterface returns the config as a map[string]any
func (scfg SessionSCfg) AsMapInterface() any {
	opts := map[string]any{
		utils.MetaAccounts:                  scfg.Opts.Accounts,
		utils.MetaRates:                     scfg.Opts.Rates,
		utils.MetaAttributes:                scfg.Opts.Attributes,
		utils.MetaChargers:                  scfg.Opts.Chargers,
		utils.MetaResources:                 scfg.Opts.Resources,
		utils.MetaIPs:                       scfg.Opts.IPs,
		utils.MetaRoutes:                    scfg.Opts.Routes,
		utils.MetaStats:                     scfg.Opts.Stats,
		utils.MetaThresholds:                scfg.Opts.Thresholds,
		utils.MetaAuthorize:                 scfg.Opts.Authorize,
		utils.MetaDebit:                     scfg.Opts.Debit,
		utils.MetaRefund:                    scfg.Opts.Refund,
		utils.MetaInitiate:                  scfg.Opts.Initiate,
		utils.MetaUpdate:                    scfg.Opts.Update,
		utils.MetaTerminate:                 scfg.Opts.Terminate,
		utils.MetaMessage:                   scfg.Opts.Message,
		utils.MetaAttributesDerivedReplyCfg: scfg.Opts.AttributesDerivedReply,
		utils.MetaBlockerErrorCfg:           scfg.Opts.BlockerError,
		utils.MetaResourcesAuthorizeCfg:     scfg.Opts.ResourcesAuthorize,
		utils.MetaResourcesAllocateCfg:      scfg.Opts.ResourcesAllocate,
		utils.MetaResourcesReleaseCfg:       scfg.Opts.ResourcesRelease,
		utils.MetaResourcesDerivedReplyCfg:  scfg.Opts.ResourcesDerivedReply,
		utils.OptsResourcesUsageID:          scfg.Opts.ResourcesUsageID,
		utils.OptsResourcesUnits:            scfg.Opts.ResourcesUnits,
		utils.MetaIPsAuthorizeCfg:           scfg.Opts.IPsAuthorize,
		utils.MetaIPsAllocateCfg:            scfg.Opts.IPsAllocate,
		utils.MetaIPsReleaseCfg:             scfg.Opts.IPsRelease,
		utils.MetaRoutesDerivedReplyCfg:     scfg.Opts.RoutesDerivedReply,
		utils.MetaStatsDerivedReplyCfg:      scfg.Opts.StatsDerivedReply,
		utils.MetaThresholdsDerivedReplyCfg: scfg.Opts.ThresholdsDerivedReply,
		utils.MetaMaxUsageCfg:               scfg.Opts.MaxUsage,
		utils.MetaInterimConsumed:           scfg.Opts.InterimConsumed,
		utils.MetaInterimUsage:              scfg.Opts.InterimUsage,
		utils.MetaTotalUsage:                scfg.Opts.TotalUsage,
		utils.MetaUsage:                     scfg.Opts.Usage,
		utils.MetaForceUsageCfg:             scfg.Opts.ForceUsage,
		utils.MetaTTLCfg:                    scfg.Opts.TTL,
		utils.MetaChargeableCfg:             scfg.Opts.Chargeable,
		utils.MetaTTLLastUsageCfg:           scfg.Opts.TTLLastUsage,
		utils.MetaTTLLastUsedCfg:            scfg.Opts.TTLLastUsed,
		utils.MetaTTLMaxDelayCfg:            scfg.Opts.TTLMaxDelay,
		utils.MetaTTLUsageCfg:               scfg.Opts.TTLUsage,
		utils.MetaCGRid:                     scfg.Opts.CGRid,
		utils.MetaOriginID:                  scfg.Opts.OriginID,
		utils.MetaHostID:                    scfg.Opts.HostID,
		utils.MetaAccountsForceUsage:        scfg.Opts.AccountsForceUsage,
		utils.MetaAccountsAuthorizeCfg:      scfg.Opts.AccountsAuthorize,
		utils.MetaAccountsDebitCfg:          scfg.Opts.AccountsDebit,
		utils.MetaAccountsRefundCfg:         scfg.Opts.AccountsRefund,
		utils.MetaSession:                   scfg.Opts.Session,
		utils.MetaAutoChargeIntervalCfg:     scfg.Opts.AutoChargeInterval,
		utils.MetaAutoChargeUsageCfg:        scfg.Opts.AutoChargeUsage,
		utils.MetaAutoChargeMinGranted:      scfg.Opts.AutoChargeMinGranted,
		utils.MetaEEs:                       scfg.Opts.EEs,
		utils.MetaEEsIDs:                    scfg.Opts.EEsIDs,
		utils.MetaUR:                        scfg.Opts.UR,
		utils.MetaAlterableFields:           scfg.Opts.AlterableFields,
	}
	mp := map[string]any{
		utils.EnabledCfg:             scfg.Enabled,
		utils.ListenBijsonCfg:        scfg.ListenBiJSON,
		utils.ListenBigobCfg:         scfg.ListenBiGob,
		utils.SessionIndexesCfg:      scfg.SessionIndexes.AsSlice(),
		utils.ClientProtocolCfg:      scfg.ClientProtocol,
		utils.TerminateAttemptsCfg:   scfg.TerminateAttempts,
		utils.STIRCfg:                scfg.STIRCfg.AsMapInterface(),
		utils.StoreIntervalCfg:       "",
		utils.ChannelSyncIntervalCfg: "0",
		utils.ChannelSyncTimeoutCfg:  "0",
		utils.OptsCfg:                opts,
		utils.ConnsCfg:               StripConns(scfg.Conns),
	}
	if scfg.StoreInterval != 0 {
		mp[utils.StoreIntervalCfg] = scfg.StoreInterval.String()
	}
	if scfg.ChannelSyncInterval != 0 {
		mp[utils.ChannelSyncIntervalCfg] = scfg.ChannelSyncInterval.String()
	}
	if scfg.ChannelSyncTimeout != 0 {
		mp[utils.ChannelSyncTimeoutCfg] = scfg.ChannelSyncTimeout.String()
	}
	if scfg.TTLRequestFields != nil {
		ttlRequestFields := make([]map[string]any, len(scfg.TTLRequestFields))
		for i, item := range scfg.TTLRequestFields {
			ttlRequestFields[i] = item.AsMapInterface()
		}
		mp[utils.TTLRequestFieldsCfg] = ttlRequestFields
	}
	return mp
}

func (SessionSCfg) SName() string              { return SessionSJSON }
func (scfg SessionSCfg) CloneSection() Section { return scfg.Clone() }

func (o *SessionsOpts) Clone() *SessionsOpts {
	return &SessionsOpts{
		Accounts:               CloneDynamicBoolOpt(o.Accounts),
		Rates:                  CloneDynamicBoolOpt(o.Rates),
		Attributes:             CloneDynamicBoolOpt(o.Attributes),
		Chargers:               CloneDynamicBoolOpt(o.Chargers),
		Resources:              CloneDynamicBoolOpt(o.Resources),
		IPs:                    CloneDynamicBoolOpt(o.IPs),
		Routes:                 CloneDynamicBoolOpt(o.Routes),
		Stats:                  CloneDynamicBoolOpt(o.Stats),
		Thresholds:             CloneDynamicBoolOpt(o.Thresholds),
		Authorize:              CloneDynamicBoolOpt(o.Authorize),
		Debit:                  CloneDynamicBoolOpt(o.Debit),
		Refund:                 CloneDynamicBoolOpt(o.Refund),
		Initiate:               CloneDynamicBoolOpt(o.Initiate),
		Update:                 CloneDynamicBoolOpt(o.Update),
		Terminate:              CloneDynamicBoolOpt(o.Terminate),
		Message:                CloneDynamicBoolOpt(o.Message),
		AttributesDerivedReply: CloneDynamicBoolOpt(o.AttributesDerivedReply),
		BlockerError:           CloneDynamicBoolOpt(o.BlockerError),
		ResourcesAuthorize:     CloneDynamicBoolOpt(o.ResourcesAuthorize),
		ResourcesAllocate:      CloneDynamicBoolOpt(o.ResourcesAllocate),
		ResourcesRelease:       CloneDynamicBoolOpt(o.ResourcesRelease),
		ResourcesDerivedReply:  CloneDynamicBoolOpt(o.ResourcesDerivedReply),
		ResourcesUsageID:       CloneDynamicStringOpt(o.ResourcesUsageID),
		ResourcesUnits:         CloneDynamicIntOpt(o.ResourcesUnits),
		IPsAuthorize:           CloneDynamicBoolOpt(o.IPsAuthorize),
		IPsAllocate:            CloneDynamicBoolOpt(o.IPsAllocate),
		IPsRelease:             CloneDynamicBoolOpt(o.IPsRelease),
		RoutesDerivedReply:     CloneDynamicBoolOpt(o.RoutesDerivedReply),
		StatsDerivedReply:      CloneDynamicBoolOpt(o.StatsDerivedReply),
		ThresholdsDerivedReply: CloneDynamicBoolOpt(o.ThresholdsDerivedReply),
		MaxUsage:               CloneDynamicBoolOpt(o.MaxUsage),
		InterimConsumed:        CloneDynamicDecimalOpt(o.InterimConsumed),
		InterimUsage:           CloneDynamicDecimalOpt(o.InterimUsage),
		TotalUsage:             CloneDynamicDecimalOpt(o.TotalUsage),
		Usage:                  CloneDynamicDecimalOpt(o.Usage),
		ForceUsage:             CloneDynamicBoolOpt(o.ForceUsage),
		TTL:                    CloneDynamicDurationOpt(o.TTL),
		Chargeable:             CloneDynamicBoolOpt(o.Chargeable),
		TTLLastUsage:           CloneDynamicDurationPointerOpt(o.TTLLastUsage),
		TTLLastUsed:            CloneDynamicDurationPointerOpt(o.TTLLastUsed),
		TTLMaxDelay:            CloneDynamicDurationOpt(o.TTLMaxDelay),
		TTLUsage:               CloneDynamicDurationPointerOpt(o.TTLUsage),
		CGRid:                  CloneDynamicStringOpt(o.CGRid),
		OriginID:               CloneDynamicStringOpt(o.OriginID),
		HostID:                 CloneDynamicStringOpt(o.HostID),
		AccountsForceUsage:     CloneDynamicBoolOpt(o.AccountsForceUsage),
		AccountsAuthorize:      CloneDynamicBoolOpt(o.AccountsAuthorize),
		AccountsDebit:          CloneDynamicBoolOpt(o.AccountsDebit),
		AccountsRefund:         CloneDynamicBoolOpt(o.AccountsRefund),
		Session:                CloneDynamicBoolOpt(o.Session),
		AutoChargeInterval:     CloneDynamicDurationOpt(o.AutoChargeInterval),
		AutoChargeUsage:        CloneDynamicDecimalOpt(o.AutoChargeUsage),
		AutoChargeMinGranted:   CloneDynamicDecimalOpt(o.AutoChargeMinGranted),
		EEs:                    CloneDynamicBoolOpt(o.EEs),
		EEsIDs:                 CloneDynamicStringOpt(o.EEsIDs),
		UR:                     CloneDynamicBoolOpt(o.UR),
		AlterableFields:        CloneDynamicStringSliceOpt(o.AlterableFields),
	}
}

// Clone returns a deep copy of SessionSCfg
func (scfg SessionSCfg) Clone() (cln *SessionSCfg) {
	cln = &SessionSCfg{
		Enabled:             scfg.Enabled,
		ListenBiJSON:        scfg.ListenBiJSON,
		ListenBiGob:         scfg.ListenBiGob,
		ClientProtocol:      scfg.ClientProtocol,
		StoreInterval:       scfg.StoreInterval,
		ChannelSyncInterval: scfg.ChannelSyncInterval,
		ChannelSyncTimeout:  scfg.ChannelSyncTimeout,
		TerminateAttempts:   scfg.TerminateAttempts,
		Conns:               CloneConnsMap(scfg.Conns),
		SessionIndexes:      scfg.SessionIndexes.Clone(),
		STIRCfg:             scfg.STIRCfg.Clone(),
		Opts:                scfg.Opts.Clone(),
	}
	if scfg.TTLRequestFields != nil {
		cln.TTLRequestFields = make([]*FCTemplate, len(scfg.TTLRequestFields))
		for i, fld := range scfg.TTLRequestFields {
			cln.TTLRequestFields[i] = fld.Clone()
		}
	}
	return
}

// STIRcfg the confuguration structure for STIR
type STIRcfg struct {
	AllowedAttest      utils.StringSet
	PayloadMaxduration time.Duration
	DefaultAttest      string
	PublicKeyPath      string
	PrivateKeyPath     string
}

func (stirCfg *STIRcfg) loadFromJSONCfg(jsnCfg *STIRJsonCfg) (err error) {
	if jsnCfg == nil {
		return nil
	}
	if jsnCfg.Allowed_attest != nil {
		stirCfg.AllowedAttest = utils.NewStringSet(*jsnCfg.Allowed_attest)
	}
	if jsnCfg.Payload_maxduration != nil {
		if stirCfg.PayloadMaxduration, err = utils.ParseDurationWithNanosecs(*jsnCfg.Payload_maxduration); err != nil {
			return err
		}
	}
	if jsnCfg.Default_attest != nil {
		stirCfg.DefaultAttest = *jsnCfg.Default_attest
	}
	if jsnCfg.Publickey_path != nil {
		stirCfg.PublicKeyPath = *jsnCfg.Publickey_path
	}
	if jsnCfg.Privatekey_path != nil {
		stirCfg.PrivateKeyPath = *jsnCfg.Privatekey_path
	}
	return nil
}

// AsMapInterface returns the config as a map[string]any
func (stirCfg *STIRcfg) AsMapInterface() (initialMP map[string]any) {
	initialMP = map[string]any{
		utils.DefaultAttestCfg:      stirCfg.DefaultAttest,
		utils.PublicKeyPathCfg:      stirCfg.PublicKeyPath,
		utils.PrivateKeyPathCfg:     stirCfg.PrivateKeyPath,
		utils.AllowedAtestCfg:       stirCfg.AllowedAttest.AsSlice(),
		utils.PayloadMaxdurationCfg: "0",
	}
	if stirCfg.PayloadMaxduration > 0 {
		initialMP[utils.PayloadMaxdurationCfg] = stirCfg.PayloadMaxduration.String()
	} else if stirCfg.PayloadMaxduration < 0 {
		initialMP[utils.PayloadMaxdurationCfg] = "-1"
	}
	return
}

// Clone returns a deep copy of STIRcfg
func (stirCfg STIRcfg) Clone() *STIRcfg {
	return &STIRcfg{
		AllowedAttest:      stirCfg.AllowedAttest.Clone(),
		PayloadMaxduration: stirCfg.PayloadMaxduration,
		DefaultAttest:      stirCfg.DefaultAttest,
		PublicKeyPath:      stirCfg.PublicKeyPath,
		PrivateKeyPath:     stirCfg.PrivateKeyPath,
	}
}

type STIRJsonCfg struct {
	Allowed_attest      *[]string `json:"allowedAttest"`
	Payload_maxduration *string   `json:"payloadMaxduration"`
	Default_attest      *string   `json:"defaultAttest"`
	Publickey_path      *string   `json:"publicKeyPath"`
	Privatekey_path     *string   `json:"privateKeyPath"`
}

func diffSTIRJsonCfg(d *STIRJsonCfg, v1, v2 *STIRcfg) *STIRJsonCfg {
	if d == nil {
		d = new(STIRJsonCfg)
	}
	if v1.AllowedAttest.Equals(v2.AllowedAttest) {
		d.Allowed_attest = nil
		if v2.AllowedAttest != nil {
			d.Allowed_attest = utils.SliceStringPointer(v2.AllowedAttest.AsSlice())
		}
	}
	if v1.PayloadMaxduration != v2.PayloadMaxduration {
		d.Payload_maxduration = utils.StringPointer(v2.PayloadMaxduration.String())
	}
	if v1.DefaultAttest != v2.DefaultAttest {
		d.Default_attest = utils.StringPointer(v2.DefaultAttest)
	}
	if v1.PublicKeyPath != v2.PublicKeyPath {
		d.Publickey_path = utils.StringPointer(v2.PublicKeyPath)
	}
	if v1.PrivateKeyPath != v2.PrivateKeyPath {
		d.Privatekey_path = utils.StringPointer(v2.PrivateKeyPath)
	}
	return d
}

type SessionsOptsJson struct {
	Accounts               []*DynamicInterfaceOpt   `json:"*accounts"`
	Rates                  []*DynamicInterfaceOpt   `json:"*rates"`
	Attributes             []*DynamicInterfaceOpt   `json:"*attributes"`
	Chargers               []*DynamicInterfaceOpt   `json:"*chargers"`
	Resources              []*DynamicInterfaceOpt   `json:"*resources"`
	IPs                    []*DynamicInterfaceOpt   `json:"*ips"`
	Routes                 []*DynamicInterfaceOpt   `json:"*routes"`
	Stats                  []*DynamicInterfaceOpt   `json:"*stats"`
	Thresholds             []*DynamicInterfaceOpt   `json:"*thresholds"`
	Authorize              []*DynamicInterfaceOpt   `json:"*authorize"`
	Debit                  []*DynamicInterfaceOpt   `json:"*debit"`
	Refund                 []*DynamicInterfaceOpt   `json:"*refund"`
	Initiate               []*DynamicInterfaceOpt   `json:"*initiate"`
	Update                 []*DynamicInterfaceOpt   `json:"*update"`
	Terminate              []*DynamicInterfaceOpt   `json:"*terminate"`
	Message                []*DynamicInterfaceOpt   `json:"*message"`
	AttributesDerivedReply []*DynamicInterfaceOpt   `json:"*attributesDerivedReply"`
	BlockerError           []*DynamicInterfaceOpt   `json:"*blockerError"`
	ResourcesAuthorize     []*DynamicInterfaceOpt   `json:"*resourcesAuthorize"`
	ResourcesAllocate      []*DynamicInterfaceOpt   `json:"*resourcesAllocate"`
	ResourcesRelease       []*DynamicInterfaceOpt   `json:"*resourcesRelease"`
	ResourcesDerivedReply  []*DynamicInterfaceOpt   `json:"*resourcesDerivedReply"`
	ResourcesUsageID       []*DynamicInterfaceOpt   `json:"*resourcesUsageID"`
	ResourcesUnits         []*DynamicInterfaceOpt   `json:"*resourcesUnits"`
	IPsAuthorize           []*DynamicInterfaceOpt   `json:"*ipsAuthorize"`
	IPsAllocate            []*DynamicInterfaceOpt   `json:"*ipsAllocate"`
	IPsRelease             []*DynamicInterfaceOpt   `json:"*ipsRelease"`
	RoutesDerivedReply     []*DynamicInterfaceOpt   `json:"*routesDerivedReply"`
	StatsDerivedReply      []*DynamicInterfaceOpt   `json:"*statsDerivedReply"`
	ThresholdsDerivedReply []*DynamicInterfaceOpt   `json:"*thresholdsDerivedReply"`
	MaxUsage               []*DynamicInterfaceOpt   `json:"*maxUsage"`
	InterimConsumed        []*DynamicInterfaceOpt   `json:"*interimConsumed"`
	InterimUsage           []*DynamicInterfaceOpt   `json:"*interimUsage"`
	TotalUsage             []*DynamicInterfaceOpt   `json:"*totalUsage"`
	Usage                  []*DynamicInterfaceOpt   `json:"*usage"`
	ForceUsage             []*DynamicInterfaceOpt   `json:"*forceUsage"`
	TTL                    []*DynamicInterfaceOpt   `json:"*ttl"`
	Chargeable             []*DynamicInterfaceOpt   `json:"*chargeable"`
	TTLLastUsage           []*DynamicInterfaceOpt   `json:"*ttlLastUsage"`
	TTLLastUsed            []*DynamicInterfaceOpt   `json:"*ttlLastUsed"`
	TTLMaxDelay            []*DynamicInterfaceOpt   `json:"*ttlMaxDelay"`
	TTLUsage               []*DynamicInterfaceOpt   `json:"*ttlUsage"`
	CGRid                  []*DynamicInterfaceOpt   `json:"*cgrID"`
	OriginID               []*DynamicInterfaceOpt   `json:"*originID"`
	HostID                 []*DynamicInterfaceOpt   `json:"*hostID"`
	AccountsForceUsage     []*DynamicInterfaceOpt   `json:"*accountsForceUsage"`
	AccountsAuthorize      []*DynamicInterfaceOpt   `json:"*accountsAuthorize"`
	AccountsDebit          []*DynamicInterfaceOpt   `json:"*accountsDebit"`
	AccountsRefund         []*DynamicInterfaceOpt   `json:"*accountsRefund"`
	Session                []*DynamicInterfaceOpt   `json:"*session"`
	AutoChargeInterval     []*DynamicInterfaceOpt   `json:"*autoChargeInterval"`
	AutoChargeUsage        []*DynamicInterfaceOpt   `json:"*autoChargeUsage"`
	AutoChargeMinGranted   []*DynamicInterfaceOpt   `json:"*autoChargeMinGranted"`
	EEs                    []*DynamicInterfaceOpt   `json:"*ees"`
	EEsIDs                 []*DynamicInterfaceOpt   `json:"*eesIDs"`
	UR                     []*DynamicInterfaceOpt   `json:"*ur"`
	AlterableFields        []*DynamicStringSliceOpt `json:"*alterableFields"`
}

// SessionSJsonCfg config section
type SessionSJsonCfg struct {
	Enabled             *bool                      `json:"enabled"`
	ListenBiJSON        *string                    `json:"listenBiJSON"`
	ListenBiGob         *string                    `json:"listenBiGob"`
	SessionIndexes      *[]string                  `json:"sessionIndexes"`
	ClientProtocol      *float64                   `json:"clientProtocol"`
	StoreInterval       *string                    `json:"storeInterval"`
	ChannelSyncInterval *string                    `json:"channelSyncInterval"`
	ChannelSyncTimeout  *string                    `json:"channelSyncTimeout"`
	TerminateAttempts   *int                       `json:"terminateAttempts"`
	TTLRequestFields    *[]*FcTemplateJsonCfg      `json:"ttlRequestFields"`
	Stir                *STIRJsonCfg               `json:"stir"`
	Conns               map[string][]*DynamicConns `json:"conns,omitempty"`
	Opts                *SessionsOptsJson          `json:"opts"`
}

func diffSessionsOptsJsonCfg(d *SessionsOptsJson, v1, v2 *SessionsOpts) *SessionsOptsJson {
	if d == nil {
		d = new(SessionsOptsJson)
	}
	if !DynamicBoolOptEqual(v1.Accounts, v2.Accounts) {
		d.Accounts = BoolToIfaceDynamicOpts(v2.Accounts)
	}
	if !DynamicBoolOptEqual(v1.Rates, v2.Rates) {
		d.Rates = BoolToIfaceDynamicOpts(v2.Rates)
	}
	if !DynamicBoolOptEqual(v1.Attributes, v2.Attributes) {
		d.Attributes = BoolToIfaceDynamicOpts(v2.Attributes)
	}
	if !DynamicBoolOptEqual(v1.Chargers, v2.Chargers) {
		d.Chargers = BoolToIfaceDynamicOpts(v2.Chargers)
	}
	if !DynamicBoolOptEqual(v1.Resources, v2.Resources) {
		d.Resources = BoolToIfaceDynamicOpts(v2.Resources)
	}
	if !DynamicBoolOptEqual(v1.IPs, v2.IPs) {
		d.IPs = BoolToIfaceDynamicOpts(v2.IPs)
	}
	if !DynamicBoolOptEqual(v1.Routes, v2.Routes) {
		d.Routes = BoolToIfaceDynamicOpts(v2.Routes)
	}
	if !DynamicBoolOptEqual(v1.Stats, v2.Stats) {
		d.Stats = BoolToIfaceDynamicOpts(v2.Stats)
	}
	if !DynamicBoolOptEqual(v1.Thresholds, v2.Thresholds) {
		d.Thresholds = BoolToIfaceDynamicOpts(v2.Thresholds)
	}
	if !DynamicBoolOptEqual(v1.Authorize, v2.Authorize) {
		d.Authorize = BoolToIfaceDynamicOpts(v2.Authorize)
	}
	if !DynamicBoolOptEqual(v1.Debit, v2.Debit) {
		d.Debit = BoolToIfaceDynamicOpts(v2.Debit)
	}
	if !DynamicBoolOptEqual(v1.Refund, v2.Refund) {
		d.Refund = BoolToIfaceDynamicOpts(v2.Refund)
	}
	if !DynamicBoolOptEqual(v1.Initiate, v2.Initiate) {
		d.Initiate = BoolToIfaceDynamicOpts(v2.Initiate)
	}
	if !DynamicBoolOptEqual(v1.Update, v2.Update) {
		d.Update = BoolToIfaceDynamicOpts(v2.Update)
	}
	if !DynamicBoolOptEqual(v1.Terminate, v2.Terminate) {
		d.Terminate = BoolToIfaceDynamicOpts(v2.Terminate)
	}
	if !DynamicBoolOptEqual(v1.Message, v2.Message) {
		d.Message = BoolToIfaceDynamicOpts(v2.Message)
	}
	if !DynamicBoolOptEqual(v1.AttributesDerivedReply, v2.AttributesDerivedReply) {
		d.AttributesDerivedReply = BoolToIfaceDynamicOpts(v2.AttributesDerivedReply)
	}
	if !DynamicBoolOptEqual(v1.BlockerError, v2.BlockerError) {
		d.BlockerError = BoolToIfaceDynamicOpts(v2.BlockerError)
	}
	if !DynamicBoolOptEqual(v1.ResourcesAuthorize, v2.ResourcesAuthorize) {
		d.ResourcesAuthorize = BoolToIfaceDynamicOpts(v2.ResourcesAuthorize)
	}
	if !DynamicBoolOptEqual(v1.ResourcesAllocate, v2.ResourcesAllocate) {
		d.ResourcesAllocate = BoolToIfaceDynamicOpts(v2.ResourcesAllocate)
	}
	if !DynamicBoolOptEqual(v1.ResourcesRelease, v2.ResourcesRelease) {
		d.ResourcesRelease = BoolToIfaceDynamicOpts(v2.ResourcesRelease)
	}
	if !DynamicBoolOptEqual(v1.ResourcesDerivedReply, v2.ResourcesDerivedReply) {
		d.ResourcesDerivedReply = BoolToIfaceDynamicOpts(v2.ResourcesDerivedReply)
	}
	if !DynamicStringOptEqual(v1.ResourcesUsageID, v2.ResourcesUsageID) {
		d.ResourcesUsageID = DynamicStringToInterfaceOpts(v2.ResourcesUsageID)
	}
	if !DynamicIntOptEqual(v1.ResourcesUnits, v2.ResourcesUnits) {
		d.ResourcesUnits = IntToIfaceDynamicOpts(v2.ResourcesUnits)
	}
	if !DynamicBoolOptEqual(v1.IPsAuthorize, v2.IPsAuthorize) {
		d.IPsAuthorize = BoolToIfaceDynamicOpts(v2.IPsAuthorize)
	}
	if !DynamicBoolOptEqual(v1.IPsAllocate, v2.IPsAllocate) {
		d.IPsAllocate = BoolToIfaceDynamicOpts(v2.IPsAllocate)
	}
	if !DynamicBoolOptEqual(v1.IPsRelease, v2.IPsRelease) {
		d.IPsRelease = BoolToIfaceDynamicOpts(v2.IPsRelease)
	}
	if !DynamicBoolOptEqual(v1.RoutesDerivedReply, v2.RoutesDerivedReply) {
		d.RoutesDerivedReply = BoolToIfaceDynamicOpts(v2.RoutesDerivedReply)
	}
	if !DynamicBoolOptEqual(v1.StatsDerivedReply, v2.StatsDerivedReply) {
		d.StatsDerivedReply = BoolToIfaceDynamicOpts(v2.StatsDerivedReply)
	}
	if !DynamicBoolOptEqual(v1.ThresholdsDerivedReply, v2.ThresholdsDerivedReply) {
		d.ThresholdsDerivedReply = BoolToIfaceDynamicOpts(v2.ThresholdsDerivedReply)
	}
	if !DynamicBoolOptEqual(v1.MaxUsage, v2.MaxUsage) {
		d.MaxUsage = BoolToIfaceDynamicOpts(v2.MaxUsage)
	}
	if !DynamicDecimalOptEqual(v1.InterimConsumed, v2.InterimConsumed) {
		d.InterimConsumed = DecimalToIfaceDynamicOpts(v2.InterimConsumed)
	}
	if !DynamicDecimalOptEqual(v1.InterimUsage, v2.InterimUsage) {
		d.InterimUsage = DecimalToIfaceDynamicOpts(v2.InterimUsage)
	}
	if !DynamicDecimalOptEqual(v1.TotalUsage, v2.TotalUsage) {
		d.TotalUsage = DecimalToIfaceDynamicOpts(v2.TotalUsage)
	}
	if !DynamicDecimalOptEqual(v1.Usage, v2.Usage) {
		d.Usage = DecimalToIfaceDynamicOpts(v2.Usage)
	}
	if !DynamicBoolOptEqual(v1.ForceUsage, v2.ForceUsage) {
		d.ForceUsage = BoolToIfaceDynamicOpts(v2.ForceUsage)
	}
	if !DynamicDurationOptEqual(v1.TTL, v2.TTL) {
		d.TTL = DurationToIfaceDynamicOpts(v2.TTL)
	}
	if !DynamicBoolOptEqual(v1.Chargeable, v2.Chargeable) {
		d.Chargeable = BoolToIfaceDynamicOpts(v2.Chargeable)
	}
	if !DynamicDurationPointerOptEqual(v1.TTLLastUsage, v2.TTLLastUsage) {
		d.TTLLastUsage = DurationPointerToIfaceDynamicOpts(v2.TTLLastUsage)
	}
	if !DynamicDurationPointerOptEqual(v1.TTLLastUsed, v2.TTLLastUsed) {
		d.TTLLastUsed = DurationPointerToIfaceDynamicOpts(v2.TTLLastUsed)
	}
	if !DynamicDurationOptEqual(v1.TTLMaxDelay, v2.TTLMaxDelay) {
		d.TTLMaxDelay = DurationToIfaceDynamicOpts(v2.TTLMaxDelay)
	}
	if !DynamicDurationPointerOptEqual(v1.TTLUsage, v2.TTLUsage) {
		d.TTLUsage = DurationPointerToIfaceDynamicOpts(v2.TTLUsage)
	}
	if !DynamicStringOptEqual(v1.CGRid, v2.CGRid) {
		d.CGRid = DynamicStringToInterfaceOpts(v2.CGRid)
	}
	if !DynamicStringOptEqual(v1.OriginID, v2.OriginID) {
		d.OriginID = DynamicStringToInterfaceOpts(v2.OriginID)
	}
	if !DynamicStringOptEqual(v1.HostID, v2.HostID) {
		d.HostID = DynamicStringToInterfaceOpts(v2.HostID)
	}
	if !DynamicDurationOptEqual(v1.AutoChargeInterval, v2.AutoChargeInterval) {
		d.AutoChargeInterval = DurationToIfaceDynamicOpts(v2.AutoChargeInterval)
	}
	if !DynamicBoolOptEqual(v1.AccountsForceUsage, v2.AccountsForceUsage) {
		d.AccountsForceUsage = BoolToIfaceDynamicOpts(v2.AccountsForceUsage)
	}
	if !DynamicBoolOptEqual(v1.AccountsAuthorize, v2.AccountsAuthorize) {
		d.AccountsAuthorize = BoolToIfaceDynamicOpts(v2.AccountsAuthorize)
	}
	if !DynamicBoolOptEqual(v1.AccountsDebit, v2.AccountsDebit) {
		d.AccountsDebit = BoolToIfaceDynamicOpts(v2.AccountsDebit)
	}
	if !DynamicBoolOptEqual(v1.AccountsRefund, v2.AccountsRefund) {
		d.AccountsRefund = BoolToIfaceDynamicOpts(v2.AccountsRefund)
	}
	if !DynamicBoolOptEqual(v1.Session, v2.Session) {
		d.Session = BoolToIfaceDynamicOpts(v2.Session)
	}
	if !DynamicDecimalOptEqual(v1.AutoChargeUsage, v2.AutoChargeUsage) {
		d.AutoChargeUsage = DecimalToIfaceDynamicOpts(v2.AutoChargeUsage)
	}
	if !DynamicDecimalOptEqual(v1.AutoChargeMinGranted, v2.AutoChargeMinGranted) {
		d.AutoChargeMinGranted = DecimalToIfaceDynamicOpts(v2.AutoChargeMinGranted)
	}
	if !DynamicBoolOptEqual(v1.EEs, v2.EEs) {
		d.EEs = BoolToIfaceDynamicOpts(v2.EEs)
	}
	if !DynamicStringOptEqual(v1.EEsIDs, v2.EEsIDs) {
		d.EEsIDs = DynamicStringToInterfaceOpts(v2.EEsIDs)
	}
	if !DynamicBoolOptEqual(v1.UR, v2.UR) {
		d.UR = BoolToIfaceDynamicOpts(v2.UR)
	}
	if !DynamicStringSliceOptEqual(v1.AlterableFields, v2.AlterableFields) {
		d.AlterableFields = v2.AlterableFields
	}
	return d
}

func diffSessionSJsonCfg(d *SessionSJsonCfg, v1, v2 *SessionSCfg) *SessionSJsonCfg {
	if d == nil {
		d = new(SessionSJsonCfg)
	}
	if v1.Enabled != v2.Enabled {
		d.Enabled = utils.BoolPointer(v2.Enabled)
	}
	if v1.ListenBiJSON != v2.ListenBiJSON {
		d.ListenBiJSON = utils.StringPointer(v2.ListenBiJSON)
	}
	if v1.ListenBiGob != v2.ListenBiGob {
		d.ListenBiGob = utils.StringPointer(v2.ListenBiGob)
	}
	if !v1.SessionIndexes.Equals(v2.SessionIndexes) {
		d.SessionIndexes = utils.SliceStringPointer(v2.SessionIndexes.AsSlice())
	}
	if v1.ClientProtocol != v2.ClientProtocol {
		d.ClientProtocol = utils.Float64Pointer(v2.ClientProtocol)
	}
	if v1.StoreInterval != v2.StoreInterval {
		d.StoreInterval = utils.StringPointer(v2.StoreInterval.String())
	}
	if v1.ChannelSyncInterval != v2.ChannelSyncInterval {
		d.ChannelSyncInterval = utils.StringPointer(v2.ChannelSyncInterval.String())
	}
	if v1.ChannelSyncTimeout != v2.ChannelSyncTimeout {
		d.ChannelSyncTimeout = utils.StringPointer(v2.ChannelSyncTimeout.String())
	}
	if v1.TerminateAttempts != v2.TerminateAttempts {
		d.TerminateAttempts = utils.IntPointer(v2.TerminateAttempts)
	}
	var ttlReqFlds []*FcTemplateJsonCfg
	if d.TTLRequestFields != nil {
		ttlReqFlds = *d.TTLRequestFields
	}
	ttlReqFlds = diffFcTemplateJsonCfg(ttlReqFlds, v1.TTLRequestFields, v2.TTLRequestFields)
	if ttlReqFlds != nil {
		d.TTLRequestFields = &ttlReqFlds
	}
	d.Stir = diffSTIRJsonCfg(d.Stir, v1.STIRCfg, v2.STIRCfg)
	if !ConnsMapEqual(v1.Conns, v2.Conns) {
		d.Conns = StripConns(v2.Conns)
	}
	d.Opts = diffSessionsOptsJsonCfg(d.Opts, v1.Opts, v2.Opts)
	return d
}
