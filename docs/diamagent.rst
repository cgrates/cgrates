.. _Diameter: https://tools.ietf.org/html/rfc6733

.. _DiameterAgent:

DiameterAgent
=============

**DiameterAgent** translates between Diameter_ and **CGRateS**, sending *RPC* requests towards **CGRateS/SessionS** component and returning replies from it to the *DiameterClient*.

Implements Diameter_ protocol in a standard agnostic manner, giving users the ability to implement own interfaces by defining simple *processor templates* within the :ref:`JSON configuration <configuration>`  files.

Used mostly in modern mobile networks (LTE/xG).


Configuration
-------------

The **DiameterAgent** is configured within *diameter_agent* section from :ref:`JSON configuration <configuration>`.


Sample config
^^^^^^^^^^^^^

With explanations in the comments:

::

 "diameter_agent": {
	"enabled": false,					// enables the diameter agent: <true|false>
  "listeners": [
	   {
	   "address": "127.0.0.1:3868",					// address where to listen for diameter requests <x.y.z.y/x1.y1.z1.y1:1234>
	   "network": "tcp",						// transport type for diameter <tcp|sctp>
	   }
	],
	"dictionaries_path": "/usr/share/cgrates/diameter/dict/",	// path towards directory
										//   holding additional dictionaries to load
	"dictionaries_append_defaults": true,         // if true, dictionaries from the provided path will be appended to the default dictionaries from the go-diameter library
	"sessions_conns": ["*internal"],	// connection towards SessionS
	"origin_host": "CGR-DA",			// diameter Origin-Host AVP used in replies
	"origin_realm": "cgrates.org",		// diameter Origin-Realm AVP used in replies
	"vendor_id": 0,						// diameter Vendor-Id AVP used in replies
	"product_name": "CGRateS",			// diameter Product-Name AVP used in replies
	"synced_conn_requests": false,		// process one request at the time per connection
	"asr_template": "*asr",				// enable AbortSession message being sent to client
	"rar_template": "",						// template used to build the Re-Auth-Request
	"slr_template": "",						// default SLR template 
	"snr_template": "",						// template used to build the Spending-Status-Notification-Request
	"str_template": "",						// default STR template 
	"request_processors": [		// decision logic for message processing
		{
			"id": "SMSes",		// id is used for debug in logs (ie: using *log flag)
			"filters": [		// list of filters to be applied on message for this processor to run
				"*string:~*vars.*cmd:CCR",
				"*string:~*req.CC-Request-Type:4",
				"*string:~*req.Service-Context-Id:LPP"
			],
			"flags": ["*event", "*accounts", "*cdrs"],	// influence processing logic within CGRateS workflow
			"request_fields":[							// data exchanged between Diameter and CGRateS
				{
					"tag": "ToR",			// tag is used in debug, 
					"path": "*cgreq.ToR",	// path is the field on CGRateS side
					"type": "*constant",	// type defines the method to provide the value
					"value": "*sms"}		
				{
					"tag": "OriginID",			// OriginID will identify uniquely 
					"path": "*cgreq.OriginID",	// the session on CGRateS side
					"type": "*variable",		// it's value will be taken from Diameter AVP:
					"mandatory": true,			// Multiple-Services-Credit-Control.Service-Identifier
					"value": "~*req.Multiple-Services-Credit-Control.Service-Identifier"
				},
				{
					"tag": "OriginHost",		// OriginHost combined with OriginID 
					"path": "*cgreq.OriginHost",// is used by CGRateS to build the CGRID
					"mandatory": true,
					"type": "*variable",		// have the value out of special variable: *vars
					"value": "*vars.OriginHost"
				},
				{
					"tag": "RequestType",			// RequestType instructs SessionS 
					"path": "*cgreq.RequestType",	//  about charging type to apply for the event
					"type": "*constant",
					"value": "*prepaid"
				},
				{
					"tag": "Category",			// Category serves for ataching Account
					"path": "*cgreq.Category",	//   and RatingProfile to the request
					"type": "*constant",
					"value": "sms"
				},
				{
					"tag": "Account",			// Account is required by charging
					"path": "*cgreq.Account",
					"type": "*variable",		// value is taken dynamically from a group AVP
					"mandatory": true,			//   where Subscription-Id-Type is 0
					"value": "~*req.Subscription-Id.Subscription-Id-Data<~Subscription-Id-Type(0)>" 
				},
				{
					"tag": "Destination",			// Destination is used for charging
					"path": "*cgreq.Destination",	// value from Diameter will be mediated before sent to CGRateS
					"type": "*variable",
					"mandatory": true,
					"value": "~*req.Service-Information.SMS-Information.Recipient-Info.Recipient-Address.Address-Data:s/^\\+49(\\d+)/int${1}/:s/^0049(\\d+)/int${1}/:s/^49(\\d+)/int${1}/:s/^00(\\d+)/+${1}/:s/^[\\+]?(\\d+)/int${1}/:s/int(\\d+)/+49${1}/"
				},
				{
					"tag": "Destination",		// Second Destination will overwrite the first if filter matches
					"path": "*cgreq.Destination",
					"filters":[					// Only overwrite when filters are matching
						"*notprefix:~*req.Service-Information.SMS-Information.Recipient-Info.Recipient-Address.Address-Data:49",
						"*notprefix:~*req.Service-Information.SMS-Information.Recipient-Info.Recipient-Address.Address-Data:3312"
					],
					"type": "*variable", 
					"mandatory": true,
					"value": "~*req.Service-Information.SMS-Information.Recipient-Info.Recipient-Address.Address-Data:s/^[\\+]?(\\d+)/int${1}/:s/int(\\d+)/+00${1}/"
				},
				{
					"tag": "SetupTime",			// SetupTime is used by charging
					"path": "*cgreq.SetupTime",
					"type": "*variable",
					"value": "~*req.Event-Timestamp",
					"mandatory": true
				},
				{
					"tag": "AnswerTime",		// AnswerTime is used by charging
					"path": "*cgreq.AnswerTime",
					"type": "*variable",
					"mandatory": true,
					"value": "~*req.Event-Timestamp"
				},
				{
					"tag": "Usage",			// Usage is used by charging
					"path": "*cgreq.Usage",				
					"type": "*variable",
					"mandatory": true,
					"value": "~*req.Multiple-Services-Credit-Control.Requested-Service-Unit.CC-Service-Specific-Units"
				},
				{
					"tag": "Originator-SCCP-Address",			// Originator-SCCP-Address is an extra field which we want in CDR
					"path": "*cgreq.Originator-SCCP-Address",	// not used by CGRateS
					"type": "*variable", "mandatory": true,
					"value": "~*req.Service-Information.SMS-Information.Originator-SCCP-Address"
				},
			],
			"reply_fields":[			// fields which are sent back to DiameterClient
				{
					"tag": "CCATemplate",	// inject complete Template defined as *cca above
					"type": "*template",
					"value": "*cca"
				},
				{
					"tag": "ResultCode",  	// Change the ResultCode if the reply received from CGRateS contains a 0 MaxUsage
					"filters": ["*eq:~*cgrep.MaxUsage:0"],
					"path": "*rep.Result-Code", 
					"blocker": true,		// do not consider further fields if this one is processed
					"type": "*constant",
					"value": "4012"},
				{"tag": "ResultCode",		// Change the ResultCode AVP if there was an error received from CGRateS
					"filters": ["*notempty:~*cgrep.Error:"],
					"path": "*rep.Result-Code",
					"blocker": true,
					"type": "*constant",
					"value": "5030"}
			]
		}

	]
		},
		
	],
 },


Config params
^^^^^^^^^^^^^

Most of the parameters are explained in :ref:`JSON configuration <configuration>`, hence we mention here only the ones where additional info is necessary or there will be particular implementation for *DiameterAgent*.


network
	The network the *DiameterAgent* will bind to. CGRateS supports both **tcp** and **sctp** specified in Diameter_ standard.

asr_template
	The template (out of templates config section) used to build the AbortSession message. If not specified the ASR message is never sent out.

slr_template
	The template (out of templates config section) used to build an SLR request out of the event coming from diameter.

snr_template
	The template (out of templates config section) used to build an SNR request out of threshold event triggered.

str_template
	The template (out of templates config section) used to build an STR request out of the event coming from diameter.

templates
	Group fields based on their usability. Can be used in both processor templates as well as hardcoded within CGRateS functionality (ie *\*err* or *\*asr*). The IDs are unique, defining the same id in multiple configuration places/files will result into overwrite.

	**\*err**
		Is a hardcoded template used when *DiameterAgent* cannot parse the incoming message. Aside from logging the error via internal logger the message defined via *\*err* template will be sent out.

	**\*asr**
		Can be activated via *asr_template* config key to enable sending of *Diameter* *ASR* message to *DiameterClient*.

	**\*cca**
		Defined for convenience to follow the standard for the fields used in *Diameter* *CCA* messages.

	**\*slr**
		Default template used to process initial Sy *SLR* requests (see `Default templates`_).
 
	**\*snr**
		Default template used to build the Sy *SNR* request sent to the PCRF.
 
	**\*str**
		Default template used to process Sy *STR* requests.

request_processors
	List of processor profiles applied on request/replies. 

	Once a request processor will be matched (it's *filters* should match), the *request_fields* will be used to craft a request object and the flags will decide what sort of procesing logic will be applied to the crafted request. 

	After request processing, there will be a second part executed: reply. The reply object will be built based on the *reply_fields* section in the  
	request processor.

	Once the *reply_fields* are finished, the object converted and returned to the *DiameterClient*, unless *continue* flag is enabled in the processor, which makes the next request processor to be considered.


filters
	Will specify a list of filter rules which need to match in order for the processor to run (or field to be applied).

	For the dynamic content (prefixed with *~*) following special variables are available:

	**\*vars**
		Request related shared variables between processors, populated especially by core functions. The data put inthere is not automatically transfered into requests sent to CGRateS, unless instructed inside templates. 

		Following vars are automatically set by core: 

		* **OriginHost**: agent configured *origin_host*
		* **OriginRealm**: agent configured *origin_realm*
		* **ProductName**: agent configured *product_name*
		* **RemoteAddress**: the Address of the remote client
		* **RemoteHost**: the Origin-Host of the remote client
		* **RemoteRealm**: the Origin-Realm of the remote client
		* **\*app**: current request application name (out of diameter dictionary)
		* **\*appid**: current request application id (out of diameter dictionary)
		* **\*cmd**: current command short naming (out of diameter dictionary) plus *R" as suffix - ie: *CCR*
	
	**\*req**
		Diameter request as it comes from the *DiameterClient*. 

		Special selector format defined in case of groups *\*req.Path.To.Attribute[$groupIndex]* or *\*req.Absolute.Path.To.Attribute<~AnotherAttributeRelativePath($valueAnotherAttribute)>*. 

		Example 1: *~\*req.Multiple-Services-Credit-Control.Rating-Group<1>* translates to: value of the group attribute at path Multiple-Services-Credit-Control.Rating-Group which is located in the second group (groups start at index 0).
		Example 2: *~\*req.Multiple-Services-Credit-Control.Used-Service-Unit.CC-Input-Octets<~Rating-Group(1)>* which translates to: value of the group attribute at path: *Multiple-Services-Credit-Control.Used-Service-Unit.CC-Input-Octets* where Multiple-Services-Credit-Control.Used-Service-Unit.Rating-Group has value of "1".

	**\*rep**
		Diameter reply going to *DiameterClient*. 

	**\*cgreq**
		Request sent to CGRateS.

	**\*cgrep** 
		Reply coming from CGRateS.

	**\*diamreq**
		Diameter request generated by CGRateS (ie: *ASR*).

flags
	Found within processors, special tags enforcing the actions/verbs done on a request. There are two types of flags: **main** and **auxiliary**. 

	There can be any number of flags or combination of those specified in the list however the flags have priority one against another and only some simultaneous combinations of *main* flags are possible. 

	The **main** flags will select mostly the action taken on a request.

	The **auxiliary** flags only make sense in combination with **main** ones. 

	Implemented **main** flags are (in order of priority, and not working simultaneously unless specified):

	**\*log**
		Logs the Diameter request/reply. Can be used together with other *main* actions.

	**\*none**
		Disable transfering the request from *Diameter* to *CGRateS* side. Used mostly to pasively answer *Diameter* requests or troubleshoot (mostly in combination with *\*log* flag).

	**\*dryrun**
		Together with not transfering the request on CGRateS side will also log the *Diameter* request/reply, useful for troubleshooting.

	**\*auth**
		Sends the request for authorization on CGRateS.

		Auxiliary flags available: **\*attributes**, **\*thresholds**, **\*stats**, **\*resources**, **\*accounts**, **\*routes**, **\*routes_ignore_errors**, **\*routes_event_cost**, **\*routes_maxcost** which are used to influence the auth behavior on CGRateS side. More info on that can be found on the **SessionS** component's API behavior.

	**\*initiate**
		Initiates a session out of request on CGRateS side.

		Auxiliary flags available: **\*attributes**, **\*thresholds**, **\*stats**, **\*resources**, **\*accounts** which are used to influence the auth behavior on CGRateS side.

	**\*update**
		Updates a session with the request on CGRateS side.

		Auxiliary flags available: **\*attributes**, **\*accounts** which are used to influence the behavior on CGRateS side.

	**\*terminate**
		Terminates a session using the request on CGRateS side.

		Auxiliary flags available: **\*thresholds**, **\*stats**, **\*resources**, **\*accounts** which are used to influence the behavior on CGRateS side.

	**\*message**
		Process the request as individual message charging on CGRateS side.

		Auxiliary flags available: **\*attributes**, **\*thresholds**, **\*stats**, **\*resources**, **\*accounts**, **\*routes**, **\*routes_ignore_errors**, **\*routes_event_cost**, **\*routes_maxcost** which are used to influence the behavior on CGRateS side.


	**\*event**
		Process the request as generic event on CGRateS side.

		Auxiliary flags available: all flags supported by the "SessionSv1.ProcessEvent" generic API

	**\*cdrs**
		Build a CDR out of the request on CGRateS side. Can be used simultaneously with other flags (except **\*dryrun**)


path
	Defined within field, specifies the path where the value will be written. Possible values:

	**\*vars**
		Write the value in the special container, *\*vars*, available for the duration of the request.

	**\*cgreq**
		Write the value in the request object which will be sent to CGRateS side.

	**\*cgrep**
		Write the value in the reply returned by CGRateS.

	**\*rep**
		Write the value to reply going out on *Diameter* side.

	**\*diamreq**
		Write the value to request built by *DiameterAgent* to be sent out on *Diameter* side.

type
	Defined within field, specifies the logic type to be used when writing the value of the field. Possible values:

	**\*none**
		Pass

	**\*filler**
		Fills the values with an empty string

	**\*constant**
		Writes out a constant

	**\*variable**
		Writes out the variable value, overwriting previous one set

	**\*composed**
		Writes out the variable value, postpending to previous value set

	**\*group**
		Writes out the variable value, postpending to the list of variables with the same path

	**\*usage_difference**
		Calculates the usage difference between two arguments passed in the *value*. Requires 2 arguments: *$stopTime;$startTime*

	**\*cc_usage**
		Calculates the usage out of *CallControl* message. Requires 3 arguments: *$reqNumber;$usedCCTime;$debitInterval*

	**\*sum**
		Calculates the sum of all arguments passed within *value*. It supports summing up duration, time, float, int autodetecting them in this order.

	**\*difference**
		Calculates the difference between all arguments passed within *value*. Possible value types are (in this order): duration, time, float, int.

	**\*value_exponent**
		Calculates the exponent of a value. It requires two values: *$val;$exp*

	**\*template**
		Specifies a template of fields to be injected here. Value should be one of the template ids defined.

value
	The captured value. Possible prefixes for dynamic values are:

		**\*req**
			Take data from current request coming from diameter client.

		**\*vars**
			Take data from internal container labeled *\*vars*. This is valid for the duration of the request.

		**\*cgreq**
			Take data from the request being sent to :ref:`SessionS`. This is valid for one active request.

		**\*cgrep**
			Take data from the reply coming from :ref:`SessionS`. This is valid for one active reply.

		**\*diamreq**
			Take data from the diameter request being sent to the client (ie: *ASR*). This is valid for one active reply.

		**\*rep**
			Take data from the diameter reply being sent to the client.

mandatory
	Makes sure that the field cannot have empty value (errors otherwise).

tag
	Used for debug purposes in logs.

width
	Used to control the formatting, enforcing the final value to a specific number of characters.

strip
	Used when the value is higher than *width* allows it, specifying the strip strategy. Possible values are:

	**\*right**
		Strip the suffix.

	**\*xright**
		Strip the suffix, postpending one *x* character to mark the stripping.

	**\*left**
		Strip the prefix.

	**\*xleft**
		Strip the prefix, prepending one *x* character to mark the stripping.

padding
	Used to control the formatting. Applied when the data is smaller than the *width*. Possible values are:

	**\*right**
		Suffix with spaces.

	**\*left**
		Prefix with spaces.

	**\*zeroleft**
		Prefix with *0* chars.


Spending limit reporting over Sy
--------------------------------
 
The **DiameterAgent** can act as the OCS side of the *Sy* interface (spending limit reporting towards a PCRF). It:
 
* receives **SLR** (Spending-Limit-Request) and **STR** (Session-Termination-Request) messages and answers them with **SLA** and **STA**;
* generates **SNR** (Spending-Status-Notification-Request) messages towards the PCRF when the spending status of a subscriber changes;
* receives the **SNA** answers to the SNR messages.
 
How it works
^^^^^^^^^^^^
 
1. The PCRF sends an **initial SLR** (``SL-Request-Type`` *0*). The agent creates a *Sy session* in **SessionS** (``RequestType`` ``*sy``) and, for every *policy counter status* defined in the request, a dedicated profile in **ThresholdS**. The profiles are bound to the account (``Subscription-Id``).
2. Whenever the balances of the account change (from charging, top-ups, etc.), **RALs** publishes the account summary to **ThresholdS**. When the filters of one of the session's thresholds match, the ``*sy_publish`` action is executed and **SessionS** asks the agent to send an **SNR** to the PCRF, carrying the name of the triggered policy counter status in ``Policy-Counter-Status``.
3. The PCRF answers the SNR with an **SNA**.
4. An **intermediate SLR** (``SL-Request-Type`` *1*) replaces the thresholds of the session with the ones defined in the new request.
5. An **STR** terminates the session and removes all its thresholds.
 
The Sy session is independent from the charging sessions (e.g. Gy/Ro) of the same account: the balances are only observed, never debited by Sy messages.
 
Configuration
^^^^^^^^^^^^^
 
The following components must be enabled and connected:
 
.. code-block:: json
 
   "general": {
     "node_id": "SyBox"
   },
   "schedulers": {
     "enabled": true,
     "thresholds_conns": ["*internal"]
   },
   "apiers": {
     "enabled": true,
     "scheduler_conns": ["*internal"]
   },
   "thresholds": {
     "enabled": true,
     "apiers_conns": ["*internal"]
   },
   "rals": {
     "enabled": true,
     "thresholds_conns": ["*internal"]
   },
   "sessions": {
     "enabled": true,
     "apiers_conns": ["*internal"],
     "thresholds_conns": ["*birpc_internal"],
     "chargers_conns": ["*internal"],
     "rals_conns": ["*internal"],
     "backup_interval": "5s"
   },
   "diameter_agent": {
     "enabled": true,
     "sessions_conns": ["*birpc_internal"],
     "slr_template": "*slr",
     "snr_template": "*snr",
     "str_template": "*str"
   }
 
ThresholdS connectivity
"""""""""""""""""""""""
 
The bidirectional connection between **SessionS** and **ThresholdS** can be either internal or custom.
 
Internal connection:
 
.. code-block:: json
 
   "sessions": {
     "enabled": true,
     "thresholds_conns": ["*birpc_internal"]
   },
 
Custom connection:
 
.. code-block:: json
 
   "rpc_conns": {
     "*bijson_localhost_thresholds": {
       "conns": [
         {
           "address": "127.0.0.1:2014",
           "transport": "*birpc_json"
         }
       ]
     }
   },
 
   "sessions": {
     "enabled": true,
     "thresholds_conns": ["*bijson_localhost_thresholds"]
   },
 
Default templates
^^^^^^^^^^^^^^^^^
 
Sy requests can be handled in two ways:
 
* with the default templates (**\*slr**, **\*snr**, **\*str**) configured via *slr_template*, *snr_template* and *str_template*, which require no *request_processors* entry at all;
* with dedicated *request_processors*, which give full control over the fields exchanged with CGRateS (described in the following sections).
 
The default templates, defined in the *templates* section, are:
 
.. code-block:: json
 
   "*slr": [
     {"tag": "OriginID", "path": "*cgreq.OriginID", "type": "*variable",
       "value": "~*req.Session-Id", "mandatory": true},
     {"tag": "OriginHost", "path": "*cgreq.OriginHost", "type": "*variable",
       "value": "~*req.Origin-Host", "mandatory": true},
     {"tag": "OriginRealm", "path": "*cgreq.OriginRealm", "type": "*variable",
       "value": "~*req.Origin-Realm", "mandatory": true},
     {"tag": "DestinationRealm", "path": "*cgreq.DestinationRealm", "type": "*variable",
       "value": "~*req.Destination-Realm", "mandatory": true},
     {"tag": "DestinationHost", "path": "*cgreq.DestinationHost", "type": "*variable",
       "value": "~*req.Destination-Host", "mandatory": true},
     {"tag": "AuthApplicationId", "path": "*cgreq.AuthApplicationId", "type": "*variable",
       "value": "~*vars.*appid", "mandatory": true},
     {"tag": "Account", "path": "*cgreq.Account", "type": "*variable",
       "value": "~*req.Subscription-Id.Subscription-Id-Data[~Subscription-Id-Type(0)]"},
     {"tag": "RequestType", "path": "*cgreq.RequestType", "type": "*constant",
       "value": "*sy"},
     {"tag": "BalanceIDPolicyFilterNormal", "path": "*opts.*syPolicyFilters.THD_NORMAL",
       "type": "*group", "new_branch": true, "mandatory": true,
       "value": "*gt:~*asm.BalanceSummaries.balance_data.Value:0"},
     {"tag": "BalanceIDPolicyFilterNormal", "path": "*opts.*syPolicyFilters.THD_NORMAL",
       "type": "*group", "mandatory": true,
       "value": "*lt:~*asm.BalanceSummaries.balance_data.Initial:~*asm.BalanceSummaries.balance_data.Value"},
     {"tag": "BalanceIDPolicyFilterThrottle", "path": "*opts.*syPolicyFilters.THD_THROTTLE",
       "type": "*group", "new_branch": true, "mandatory": true,
       "value": "*lte:~*asm.BalanceSummaries.balance_data.Value:0"},
     {"tag": "BalanceIDPolicyFilterThrottle", "path": "*opts.*syPolicyFilters.THD_THROTTLE",
       "type": "*group", "mandatory": true,
       "value": "*gt:~*asm.BalanceSummaries.balance_data.Initial:~*asm.BalanceSummaries.balance_data.Value"}
   ],
   "*snr": [
     {"tag": "SessionId", "path": "*diamreq.Session-Id", "type": "*variable",
       "value": "~*req.OriginID", "mandatory": true},
     {"tag": "OriginHost", "path": "*diamreq.Origin-Host", "type": "*variable",
       "value": "~*req.OriginHost", "mandatory": true},
     {"tag": "OriginRealm", "path": "*diamreq.Origin-Realm", "type": "*variable",
       "value": "~*req.OriginRealm", "mandatory": true},
     {"tag": "DestinationRealm", "path": "*diamreq.Destination-Realm", "type": "*variable",
       "value": "~*req.DestinationRealm", "mandatory": true},
     {"tag": "DestinationHost", "path": "*diamreq.Destination-Host", "type": "*variable",
       "value": "~*req.DestinationHost", "mandatory": true},
     {"tag": "AuthApplicationId", "path": "*diamreq.Auth-Application-Id", "type": "*variable",
       "value": "~*vars.*appid", "mandatory": true},
     {"tag": "Policy-Counter-Identifier",
       "path": "*diamreq.Policy-Counter-Status-Report.Policy-Counter-Identifier",
       "type": "*group", "new_branch": true, "value": "Monthly"},
     {"tag": "Policy-Counter-Status",
       "path": "*diamreq.Policy-Counter-Status-Report.Policy-Counter-Status",
       "type": "*group", "value": "~*opts.*syPolicyStatus"}
   ],
   "*str": [
     {"tag": "OriginID", "path": "*cgreq.OriginID", "type": "*variable",
       "value": "~*req.Session-Id", "mandatory": true},
     {"tag": "OriginHost", "path": "*cgreq.OriginHost", "type": "*variable",
       "value": "~*req.Origin-Host", "mandatory": true},
     {"tag": "OriginRealm", "path": "*cgreq.OriginRealm", "type": "*variable",
       "value": "~*req.Origin-Realm", "mandatory": true},
     {"tag": "RequestType", "path": "*cgreq.RequestType", "type": "*constant",
       "value": "*sy"}
   ],
 
With these defaults, an initial SLR creates two thresholds on the account's **balance_data** balance: **THD_NORMAL** (balance greater than 0) and **THD_THROTTLE** (balance less than or equal to 0).
 
Processing Sy requests
^^^^^^^^^^^^^^^^^^^^^^
 
Events received from the PCRF are processed through the configured ``request_processors``. Depending on the matching ``filters``, the request will be handled accordingly.
 
Processing Initial SLR Requests
"""""""""""""""""""""""""""""""
 
To process an initial **SLR** request, the processor must contain at least the following filters:
 
.. code-block:: json
 
   "filters": [
     "*string:~*vars.*cmd:SLR",
     "*string:~*req.SL-Request-Type:0"
   ],
 
The first filter checks whether the Diameter command is ``SLR``. The second one verifies that ``SL-Request-Type`` is ``0`` (initial request).
 
Since an initial SLR starts a new Sy session, the ``*initiate`` flag must also be enabled:
 
.. code-block:: json
 
   "flags": ["*log", "*initiate"],
 
Required request fields
~~~~~~~~~~~~~~~~~~~~~~~
 
Inside ``request_fields``, populate the fields required to build the CGRateS event used to initiate the session. The following fields are mandatory:
 
.. code-block:: json
 
   {
     "tag": "RemoteAddress",
     "path": "*opts.RemoteAddress", 
     "type": "*variable",
    "value": "~*vars.RemoteAddress",
     "mandatory": true
   },
   {
     "tag": "RemoteHost", 
     "path": "*opts.RemoteHost", 
     "type": "*variable",
    "value": "~*vars.RemoteHost",
     "mandatory": true
   },
   {
     "tag": "RemoteRealm",
     "path": "*opts.RemoteRealm",
     "type": "*variable",
    "value": "~*vars.RemoteRealm",
     "mandatory": true
   },
   {
     "tag": "OriginID",
     "path": "*cgreq.OriginID",
     "type": "*variable",
     "value": "~*req.Session-Id",
     "mandatory": true
   },
   {
     "tag": "OriginHost",
     "path": "*cgreq.OriginHost",
     "type": "*variable",
     "value": "~*req.Origin-Host",
     "mandatory": true
   },
   {
     "tag": "OriginRealm",
     "path": "*cgreq.OriginRealm",
     "type": "*variable",
     "value": "~*req.Origin-Realm",
     "mandatory": true
   },
   {
     "tag": "DestinationRealm",
     "path": "*cgreq.DestinationRealm",
     "type": "*variable",
     "value": "~*req.Destination-Realm",
     "mandatory": true
   },
   {
     "tag": "DestinationHost",
     "path": "*cgreq.DestinationHost",
     "type": "*variable",
     "value": "~*req.Destination-Host",
     "mandatory": true
   },
   {
     "tag": "AuthApplicationId",
     "path": "*cgreq.AuthApplicationId",
     "type": "*variable",
     "value": "~*req.Auth-Application-Id",
     "mandatory": true
   },
   {
     "tag": "Account",
     "path": "*cgreq.Account",
     "type": "*variable",
     "mandatory": true,
     "value": "~*req.Subscription-Id.Subscription-Id-Data[~Subscription-Id-Type(0)]"
   },
   {
     "tag": "RequestType",
     "path": "*cgreq.RequestType",
     "type": "*constant",
     "value": "*sy"
   },
 
.. important::
 
   ``RequestType`` must be set to ``*sy``. Otherwise, the event will not be treated as a Sy session.
 
   ``OriginID`` and ``OriginHost`` identify the Sy session and ``RemoteAddress``, ``RemoteHost`` and ``RemoteRealm`` options identify the Diameter peer connection used to send SNR messages. ``DestinationRealm``, ``DestinationHost`` and ``AuthApplicationId`` are stored with the session and are used by the ``*snr`` template to build the SNR.
 
Dynamic threshold generation
~~~~~~~~~~~~~~~~~~~~~~~~~~~~
 
One or more additional fields are required to generate the thresholds that trigger SNR messages towards the PCRF. These fields must:
 
- use the path ``*opts.*syPolicyFilters.<PolicyCounterStatus>``, where ``<PolicyCounterStatus>`` is the name of the policy counter status that will be reported in the SNR (e.g. ``THD_NORMAL``);
- use the type ``*group``;
- contain, as ``value``, a raw filter expression.
 
All fields sharing the same ``<PolicyCounterStatus>`` are combined (all the filters must match) into **one** threshold profile. The first field of every status should set ``"new_branch": true``.
 
Example, generating two thresholds out of one SLR:
 
.. code-block:: json
 
   {
     "tag": "BalanceValuePolicyFilterNORMAL",
     "path": "*opts.*syPolicyFilters.THD_NORMAL",
     "type": "*group",
     "value": "*gte:~*asm.BalanceSummaries.balance_data.Value:1024",
     "new_branch": true
   },
   {
     "tag": "BalanceValuePolicyFilterNORMAL",
     "path": "*opts.*syPolicyFilters.THD_NORMAL",
     "type": "*group",
     "value": "*lt:~*asm.BalanceSummaries.balance_data.Initial:~*asm.BalanceSummaries.balance_data.Value"
   },
   {
     "tag": "BalanceValuePolicyFilterTHROTTLE",
     "path": "*opts.*syPolicyFilters.THD_THROTTLE",
     "type": "*group",
     "value": "*lte:~*asm.BalanceSummaries.balance_data.Value:1023",
     "new_branch": true
   },
   {
     "tag": "BalanceValuePolicyFilterTHROTTLE",
     "path": "*opts.*syPolicyFilters.THD_THROTTLE",
     "type": "*group",
     "value": "*gt:~*asm.BalanceSummaries.balance_data.Initial:~*asm.BalanceSummaries.balance_data.Value"
   }
 
The filters are evaluated against the account summary (``*asm``) published by **RALs** on every balance change. For each balance, ``BalanceSummaries.<BalanceID>`` exposes:
 
- ``Value``: the balance value after the change;
- ``Initial``: the balance value before the change.
 
Comparing ``Initial`` with ``Value`` makes the direction of the change part of the condition:
 
- **THD_NORMAL** triggers when the balance ``balance_data`` is at least ``1024`` **and** it has just been credited (``Initial`` lower than ``Value``);
- **THD_THROTTLE** triggers when the balance ``balance_data`` is at most ``1023`` **and** it has just been debited (``Initial`` higher than ``Value``).
 
Without the direction filters, a threshold would also match unrelated balance updates while the balance stays on the same side of the limit.
 
For every status, the following threshold profile is created automatically:
 
.. list-table::
   :widths: 25 75
   :header-rows: 1
 
   * - Field
     - Value
   * - Tenant
     - tenant of the event
   * - ID
     - ``*sy_<OriginID>_<OriginHost>:<PolicyCounterStatus>`` (e.g. ``*sy_a1b2c3_Sy-CGR-DA:THD_NORMAL``)
   * - FilterIDs
     - the configured filters, plus ``*string:~*req.AccountID:<Account>``
   * - MaxHits
     - ``1``
   * - Async
     - ``true``
   * - ActionIDs
     - ``["*sy_publish"]``
 
The threshold profiles live as long as the Sy session: they are replaced by an intermediate SLR and removed by an STR.
 
Threshold lifecycle
~~~~~~~~~~~~~~~~~~~
 
Since ``MaxHits`` is ``1``, a threshold triggers once and cannot trigger again by itself. To keep the PCRF informed about every change of status, the thresholds of a session are linked to each other:
 
- when the session is created, all its thresholds are triggerable;
- when one threshold triggers (and its SNR is sent), all the **other** thresholds of the same session are reset and become triggerable again;
- the threshold that has just triggered stays untriggerable until another threshold of the session triggers.
 
As a result, the same status is never reported twice in a row, while a status can be reported again once any other status of the session has been reported. For example, with *THD_NORMAL* and *THD_THROTTLE*: after *THD_THROTTLE* triggers, *THD_THROTTLE* is blocked and *THD_NORMAL* is armed; when *THD_NORMAL* triggers later, *THD_NORMAL* is blocked and *THD_THROTTLE* is armed again.
 
Building the SLA response
~~~~~~~~~~~~~~~~~~~~~~~~~
 
The ``reply_fields`` section defines the SLA returned to the PCRF:
 
.. code-block:: json
 
   "reply_fields": [
     {
       "tag": "FailedAVP",
       "path": "*rep.Failed-AVP",
       "filters": ["*string:~*cgrep.Error:EXISTS"],
       "type": "*variable",
       "value": "~*req.SL-Request-Type"
     },
     {
       "tag": "ResultCode",
       "path": "*rep.Result-Code",
       "filters": ["*string:~*cgrep.Error:EXISTS"],
       "type": "*constant",
       "value": "5004",
       "blocker": true
     },
     {
       "tag": "Session-Id",
       "path": "*rep.Session-Id",
       "type": "*variable",
       "value": "~*req.Session-Id",
       "mandatory": true
     },
     {
       "tag": "Auth-Application-Id",
       "path": "*rep.Auth-Application-Id",
       "type": "*variable",
       "value": "~*req.Auth-Application-Id",
       "mandatory": true
     },
     {
       "tag": "Origin-Host",
       "path": "*rep.Origin-Host",
       "type": "*variable",
       "value": "~*req.Origin-Host",
       "mandatory": true
     },
     {
       "tag": "Origin-Realm",
       "path": "*rep.Origin-Realm",
       "type": "*variable",
       "value": "~*req.Origin-Realm",
       "mandatory": true
     },
     {
       "tag": "ResultCode",
       "path": "*rep.Result-Code",
       "type": "*constant",
       "value": "2001"
     },
     {
       "tag": "Policy-Counter-Identifier",
       "path": "*rep.Policy-Counter-Status-Report.Policy-Counter-Identifier",
       "type": "*group",
       "value": "Monthly",
       "new_branch": true
     },
     {
       "tag": "Policy-Counter-Status",
       "path": "*rep.Policy-Counter-Status-Report.Policy-Counter-Status",
       "type": "*group",
       "value": "30GB"
     },
     {
       "tag": "Pending-Policy-Counter-Information-Status",
       "path": "*rep.Policy-Counter-Status-Report.Pending-Policy-Counter-Information.Policy-Counter-Status",
       "type": "*group",
       "value": "30GB"
     },
     {
       "tag": "Pending-Policy-Counter-Information-Status-Change-Time",
       "path": "*rep.Policy-Counter-Status-Report.Pending-Policy-Counter-Information.Pending-Policy-Counter-Change-Time",
       "type": "*datetime",
       "value": "*now"
     }
   ]
 
Processing Intermediate SLR Requests
""""""""""""""""""""""""""""""""""""
 
Intermediate SLR requests use the same flow as initial requests, with two differences:
 
- ``SL-Request-Type`` must be ``1``;
- ``*update`` must be used instead of ``*initiate``.
 
.. code-block:: json
 
   "filters": [
     "*string:~*vars.*cmd:SLR",
     "*string:~*req.SL-Request-Type:1"
   ],
   "flags": ["*log", "*update"],
 
The request fields are the same as for the initial SLR (``RemoteAddress``, ``RemoteHost``, ``RemoteRealm``, ``OriginID``, ``OriginHost``, ``Account`` and ``RequestType`` are required), together with the new ``*opts.*syPolicyFilters.<PolicyCounterStatus>`` fields.
 
When the update is processed, **all** the thresholds previously created for the session are removed and replaced by the ones generated from the intermediate SLR. Statuses present in the initial SLR but missing from the intermediate one stop being monitored. For example, an initial SLR defining *THD_NORMAL* and *THD_THROTTLE*, followed by an intermediate SLR defining only *NEVER_THROTTLE*, leaves the session with the single *NEVER_THROTTLE* threshold.
 
Processing STR Requests
"""""""""""""""""""""""
 
To process STR requests, the following filters and flags are required:
 
.. code-block:: json
 
   "filters": [
     "*string:~*vars.*cmd:STR"
   ],
   "flags": ["*log", "*terminate"],
 
The ``*terminate`` flag instructs CGRateS to terminate the Sy session and remove all its thresholds.
 
Required request fields for STR
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~
 
.. code-block:: json
 
   "request_fields": [
     {
       "tag": "OriginID",
       "path": "*cgreq.OriginID",
       "type": "*variable",
       "value": "~*req.Session-Id",
       "mandatory": true
     },
     {
       "tag": "OriginHost",
       "path": "*cgreq.OriginHost",
       "type": "*variable",
       "value": "~*req.Origin-Host",
       "mandatory": true
     },
     {
       "tag": "OriginRealm",
       "path": "*cgreq.OriginRealm",
       "type": "*variable",
       "value": "~*req.Origin-Realm",
       "mandatory": true
     },
     {
       "tag": "RequestType",
       "path": "*cgreq.RequestType",
       "type": "*constant",
       "value": "*sy"
     }
   ],
 
Building the STA response
~~~~~~~~~~~~~~~~~~~~~~~~~
 
.. code-block:: json
 
   "reply_fields": [
     {
       "tag": "Session-Id",
       "path": "*rep.Session-Id",
       "type": "*variable",
       "value": "~*req.Session-Id"
     },
     {
       "tag": "Origin-Host",
       "path": "*rep.Origin-Host",
       "type": "*variable",
       "value": "~*req.Origin-Host"
     },
     {
       "tag": "Origin-Realm",
       "path": "*rep.Origin-Realm",
       "type": "*variable",
       "value": "~*req.Origin-Realm"
     },
     {
       "tag": "ResultCode",
       "path": "*rep.Result-Code",
       "type": "*constant",
       "value": "2001"
     }
   ]
 
SNR generation
^^^^^^^^^^^^^^
 
When a threshold of a Sy session is triggered, CGRateS generates an SNR request and sends it to the PCRF using the peer connection information stored with the Sy session populated by the SLR.
Connection selection uses the following fields, in order:
- ``RemoteAddress``: CGRateS first attempts to retrieve the connection identified by this remote host.
- ``RemoteHost`` and ``RemoteRealm``: when ``RemoteAddress`` is not found, these fields are used to identify the connection from the available Diameter connection list.

The connection selection fields are independent of the ``OriginHost`` and ``OriginRealm`` AVPs included in the SNR message.
The message is built through request processors or with the template referenced by ``snr_template`` (``*snr`` by default):
 
.. code-block:: json
 
   "*snr": [
     {
       "tag": "SessionId",
       "path": "*diamreq.Session-Id",
       "type": "*variable",
       "value": "~*req.OriginID",
       "mandatory": true
     },
     {
       "tag": "OriginHost",
       "path": "*diamreq.Origin-Host",
       "type": "*variable",
       "value": "~*req.DestinationHost",
       "mandatory": true
     },
     {
       "tag": "OriginRealm",
       "path": "*diamreq.Origin-Realm",
       "type": "*variable",
       "value": "~*req.DestinationRealm",
       "mandatory": true
     },
     {
       "tag": "DestinationRealm",
       "path": "*diamreq.Destination-Realm",
       "type": "*variable",
       "value": "~*req.OriginRealm",
       "mandatory": true
     },
     {
       "tag": "DestinationHost",
       "path": "*diamreq.Destination-Host",
       "type": "*variable",
       "value": "~*req.OriginHost",
       "mandatory": true
     },
     {
       "tag": "AuthApplicationId",
       "path": "*diamreq.Auth-Application-Id",
       "type": "*variable",
       "value": "~*vars.*appid",
       "mandatory": true
     },
     {
       "tag": "Policy-Counter-Identifier",
       "path": "*diamreq.Policy-Counter-Status-Report.Policy-Counter-Identifier",
       "type": "*group",
       "value": "Monthly",
       "new_branch": true
     },
     {
       "tag": "Policy-Counter-Status",
       "path": "*diamreq.Policy-Counter-Status-Report.Policy-Counter-Status",
       "type": "*group",
       "value": "~*opts.*syPolicyStatus"
     }
   ],
 
In this template:
 
- ``~*req`` refers to the CGRateS event stored with the Sy session, i.e. the fields defined by the ``request_fields`` (or by the ``*slr`` template) of the SLR. This is why ``OriginID``, ``OriginHost``, ``OriginRealm``, ``DestinationRealm``, ``DestinationHost`` and ``AuthApplicationId`` must be populated when the session is initiated.
- ``~*opts.*syPolicyStatus`` is the name of the policy counter status of the threshold that triggered (the ``<PolicyCounterStatus>`` part of the ``*opts.*syPolicyFilters`` path, e.g. ``THD_THROTTLE``). The peer connection information is stored separately in ``~*opts.RemoteAddress``, ``~*opts.RemoteHost`` and ``~*opts.RemoteRealm``. These fields determine which Diameter connection is used to send the SNR and are populater internaly through ``~*vars``.
- ``*diamreq`` is the diameter request being built.
 
The template can be customized to control exactly which fields are sent to the PCRF (for example the ``Policy-Counter-Identifier``).
 
Building the SNR with a request processor
"""""""""""""""""""""""""""""""""""""""""
 
To generate the SNR without using the template, similarly to the rest of the requests, a *request_processor* matching the ``SNR`` command is required:
 
.. code-block:: json
 
   "filters": [
     "*string:~*vars.*cmd:SNR"
   ],
 
The fields of the SNR are then defined in ``request_fields``:
 
.. code-block:: json
 
   "request_fields": [
     {
       "tag": "SessionId",
       "path": "*diamreq.Session-Id",
       "type": "*variable",
       "value": "~*req.OriginID",
       "mandatory": true
     },
     {
       "tag": "OriginHost",
       "path": "*diamreq.Origin-Host",
       "type": "*variable",
       "value": "~*req.OriginHost",
       "mandatory": true
     },
     {
       "tag": "OriginRealm",
       "path": "*diamreq.Origin-Realm",
       "type": "*variable",
       "value": "~*req.OriginRealm",
       "mandatory": true
     },
     {
       "tag": "DestinationRealm",
       "path": "*diamreq.Destination-Realm",
       "type": "*variable",
       "value": "~*req.DestinationRealm",
       "mandatory": true
     },
     {
       "tag": "DestinationHost",
       "path": "*diamreq.Destination-Host",
       "type": "*variable",
       "value": "~*req.DestinationHost",
       "mandatory": true
     },
     {
       "tag": "AuthApplicationId",
       "path": "*diamreq.Auth-Application-Id",
       "type": "*variable",
       "value": "~*vars.*appid",
       "mandatory": true
     },
     {
       "tag": "Policy-Counter-Identifier",
       "path": "*diamreq.Policy-Counter-Status-Report.Policy-Counter-Identifier",
       "type": "*group",
       "value": "Monthly",
       "new_branch": true
     },
     {
       "tag": "Policy-Counter-Status",
       "path": "*diamreq.Policy-Counter-Status-Report.Policy-Counter-Status",
       "type": "*group",
       "value": "~*opts.*syPolicyStatus"
     }
   ]
 