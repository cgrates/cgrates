//go:build integration
// +build integration

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/utils"
)

func TestHTTPAgentOnlyOpts(t *testing.T) {
	t.Skip("With *opts only produces empty request")

	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaRedis, utils.MetaMySQL, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	var logBuf bytes.Buffer

	ng := engine.TestEngine{
		ConfigJSON: `{
            "sessions": {
                "enabled": true
            },
            "httpAgent": [
                {
                    "id": "httpss",
                    "url": "/httpss",
                    "conns": {
                        "*sessions": [
                            {
                                "connIDs": ["*localhost"]
                            }
                        ]
                    },
                    "requestPayload": "*url",
                    "replyPayload": "*text",
                    "requestProcessors": [
                        {
                            "id": "SessionTerminate",
                            "filters": [
                                "*string:~*req.requestType:Terminate"
                            ],
                            "tenant": "cgrates.org",
                            "flags": ["*sessions"],
                            "requestFields": [
                                {
                                    "tag": "OptSession",
                                    "path": "*opts.*session",
                                    "type": "*constant",
                                    "value": "true"
                                },
                                {
                                    "tag": "OptTerminate",
                                    "path": "*opts.*terminate",
                                    "type": "*constant",
                                    "value": "true"
                                },
                                {
                                    "tag": "OptUsageRecord",
                                    "path": "*opts.*ur",
                                    "type": "*constant",
                                    "value": "true"
                                }
                            ],
                            "replyFields": [
                                {
                                    "tag": "Error",
                                    "filters": [
                                        "*notempty:~*cgrep.Error:"
                                    ],
                                    "path": "*rep.Error",
                                    "type": "*variable",
                                    "value": "~*cgrep.Error",
                                    "blocker": true
                                }
                            ]
                        }
                    ]
                }
            ]
        }`,
		DBCfg:     engine.InternalDBCfg,
		Encoding:  *utils.Encoding,
		LogBuffer: &logBuf,
	}

	_, cfg := ng.Run(t)

	reqURL := "http://localhost:2080" +
		cfg.HTTPAgentCfg()[0].URL +
		"?requestType=Terminate"

	rply, err := http.Get(reqURL)
	if err != nil {
		t.Fatal(err)
	}
	defer rply.Body.Close()

	if rply.StatusCode != http.StatusOK {
		t.Errorf("expected status %d, received %d",
			http.StatusOK, rply.StatusCode)
	}

	time.Sleep(100 * time.Millisecond)

	if strings.Contains(logBuf.String(), "MANDATORY_IE_MISSING: [Event]") {
		t.Error("SessionS received a nil Event although APIOpts were populated")
	}
}

func TestHTTPAgentEmptyEvent(t *testing.T) {
	switch *utils.DBType {
	case utils.MetaInternal:
	case utils.MetaRedis, utils.MetaMySQL, utils.MetaMongo, utils.MetaPostgres:
		t.SkipNow()
	default:
		t.Fatal("unsupported dbtype value")
	}

	var logBuf bytes.Buffer

	ng := engine.TestEngine{
		ConfigJSON: `{
            "sessions": {
                "enabled": true
            },
            "httpAgent": [
                {
                    "id": "httpss",
                    "url": "/httpss",
                    "conns": {
                        "*sessions": [{"connIDs": ["*localhost"]}]
                    },
                    "requestPayload": "*url",
                    "replyPayload": "*text",
                    "requestProcessors": [
                        {
                            "id": "EmptyEvent",
                            "filters": ["*string:~*req.requestType:Empty"],
                            "tenant": "cgrates.org",
                            "flags": ["*sessions"],
                            "requestFields": [],
                            "replyFields": []
                        }
                    ]
                }
            ]
        }`,
		DBCfg:     engine.InternalDBCfg,
		Encoding:  *utils.Encoding,
		LogBuffer: &logBuf,
	}

	_, cfg := ng.Run(t)

	reqURL := "http://localhost:2080" +
		cfg.HTTPAgentCfg()[0].URL +
		"?requestType=Empty"

	rply, err := http.Get(reqURL)
	if err != nil {
		t.Fatal(err)
	}
	defer rply.Body.Close()

	if rply.StatusCode != http.StatusOK {
		t.Errorf("expected status %d, received %d",
			http.StatusOK, rply.StatusCode)
	}

	time.Sleep(200 * time.Millisecond)

	if !strings.Contains(logBuf.String(), "MANDATORY_IE_MISSING: [Event]") {
		t.Error("expected a MANDATORY_IE_MISSING: [Event] error in the engine log")
	}
}
