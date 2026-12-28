//go:build call
// +build call

// Copyright ITsysCOM GmbH
// SPDX-License-Identifier: AGPL-3.0-or-later

package general_tests

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path"
	"testing"
	"time"

	voiceblender "github.com/VoiceBlender/voiceblender-go"
	"github.com/cgrates/birpc"
	"github.com/cgrates/birpc/jsonrpc"
	"github.com/cgrates/cgrates/config"
	"github.com/cgrates/cgrates/engine"
	"github.com/cgrates/cgrates/loaders"
	"github.com/cgrates/cgrates/sessions"
	"github.com/cgrates/cgrates/utils"
)

var (
	tutorialCallsCfg *config.CGRConfig
	tutorialCallsRpc *birpc.Client

	fsConfig           = flag.String("fsConfig", "/usr/share/cgrates/tutorial_tests/fs_evsock", "FreeSwitch tutorial folder")
	ariConf            = flag.String("ariConf", "/usr/share/cgrates/tutorial_tests/asterisk_ari", "Asterisk tutorial folder")
	voiceblenderAPIURL = flag.String("vbAPIURL", "http://127.0.0.1:8080/v1", "VoiceBlender REST API base URL")
	vbClient           *voiceblender.Client
	vbCmd              *exec.Cmd
	optConf            string
)

var sTestsCalls = []func(t *testing.T){
	testCallInitCfg,
	testCallResetDataDb,
	testCallStartFS,
	testCallRestartFS,
	testCallStartEngine,
	testCallRpcConn,
	testCallLoadTariffPlanFromFolder,
	testCallInitVoiceBlender,
	testCallCall1001To1002,
	testCallCall1002To1001,
	testCallCall1001To1003,
	testCallNoActiveSessions,
	testCallCheckBalance,
	testCallStopVoiceBlender,
	testCallStopCgrEngine,
	testCallFS,
}

func TestFreeswitchCalls(t *testing.T) {
	optConf = utils.Freeswitch
	for _, stest := range sTestsCalls {
		t.Run("", stest)
	}
}

func TestAsteriskCalls(t *testing.T) {
	optConf = utils.Asterisk
	for _, stest := range sTestsCalls {
		t.Run("", stest)
	}
}

func testCallInitCfg(t *testing.T) {
	var err error
	switch optConf {
	case utils.Freeswitch:
		tutorialCallsCfg, err = config.NewCGRConfigFromPath(context.Background(),
			path.Join(*fsConfig, "cgrates", "etc", "cgrates"))
		if err != nil {
			t.Error(err)
		}
	case utils.Asterisk:
		tutorialCallsCfg, err = config.NewCGRConfigFromPath(context.Background(),
			path.Join(*ariConf, "cgrates", "etc", "cgrates"))
		if err != nil {
			t.Error(err)
		}
	default:
		t.Error("Invalid option")
	}

	tutorialCallsCfg.DataFolderPath = *utils.DataDir // Share DataFolderPath through config towards StoreDb for Flush()
}

func testCallResetDataDb(t *testing.T) {
	if err := engine.InitDB(tutorialCallsCfg); err != nil {
		t.Fatal(err)
	}
}

func testCallStartFS(t *testing.T) {
	switch optConf {
	case utils.Freeswitch:
		engine.KillProcName(utils.Freeswitch, 5000)
		if err := engine.CallScript(path.Join(*fsConfig, "freeswitch", "etc", "init.d", "freeswitch"), "start", 3000); err != nil {
			t.Fatal(err)
		}
	case utils.Asterisk:
		engine.KillProcName(utils.Asterisk, 5000)
		if err := engine.CallScript(path.Join(*ariConf, "asterisk", "etc", "init.d", "asterisk"), "start", 3000); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("Invalid option")
	}
}

func testCallRestartFS(t *testing.T) {
	switch optConf {
	case utils.Freeswitch:
		engine.KillProcName(utils.Freeswitch, 5000)
		if err := engine.CallScript(path.Join(*fsConfig, "freeswitch", "etc", "init.d", "freeswitch"), "restart", 3000); err != nil {
			t.Fatal(err)
		}
	case utils.Asterisk:
		engine.KillProcName(utils.Asterisk, 5000)
		if err := engine.CallScript(path.Join(*ariConf, "asterisk", "etc", "init.d", "asterisk"), "restart", 3000); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("Invalid option")
	}
}

func testCallStartEngine(t *testing.T) {
	engine.KillProcName("cgr-engine", *utils.WaitRater)
	switch optConf {
	case utils.Freeswitch:
		if err := engine.CallScript(path.Join(*fsConfig, "cgrates", "etc", "init.d", "cgrates"), "start", 100); err != nil {
			t.Fatal(err)
		}
	case utils.Asterisk:
		if err := engine.CallScript(path.Join(*ariConf, "cgrates", "etc", "init.d", "cgrates"), "start", 100); err != nil {
			t.Fatal(err)
		}
	default:
		t.Error("invalid option")
	}
}

func testCallRpcConn(t *testing.T) {
	var err error
	for i := 0; i < 20; i++ {
		if tutorialCallsRpc, err = jsonrpc.Dial(utils.TCP, tutorialCallsCfg.ListenCfg().RPCJSONListen); err == nil {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal(err)
}

func testCallLoadTariffPlanFromFolder(t *testing.T) {
	var reply map[string]int
	args := &loaders.ArgsProcessFolder{
		Path: path.Join(*utils.DataDir, "tariffplans", "tutorial"),
		APIOpts: map[string]any{
			utils.MetaCache:       utils.MetaReload,
			utils.MetaStopOnError: true,
		},
	}
	if err := tutorialCallsRpc.Call(context.Background(), utils.LoaderSv1Run, args, &reply); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Duration(*utils.WaitRater) * time.Millisecond)
}

func testCallInitVoiceBlender(t *testing.T) {
	engine.KillProcName("voiceblender", 1000)

	vbPath, err := exec.LookPath("voiceblender")
	if err != nil {
		t.Fatal(err)
	}
	vbCmd = exec.Command(vbPath)
	vbCmd.Stdout = os.Stdout
	vbCmd.Stderr = os.Stderr
	if err := vbCmd.Start(); err != nil {
		t.Fatalf("starting voiceblender: %v", err)
	}

	u, err := url.Parse(*voiceblenderAPIURL)
	if err != nil {
		t.Fatal(err)
	}
	addr := u.Host
	if u.Port() == "" {
		addr = net.JoinHostPort(u.Hostname(), "80")
	}
	var ready bool
	for range 10 {
		conn, derr := net.DialTimeout(utils.TCP, addr, 200*time.Millisecond)
		if derr == nil {
			conn.Close()
			ready = true
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("voiceblender REST API %s not reachable", addr)
	}

	vbClient = voiceblender.New(voiceblender.WithBaseURL(*voiceblenderAPIURL))
}

func vbOriginate(t *testing.T, from, dst string, dur time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), dur+10*time.Second)
	defer cancel()
	stream, err := vbClient.Events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if _, err := vbClient.CreateLeg(ctx, voiceblender.CreateLegRequest{
		Type:        "sip",
		To:          fmt.Sprintf("sip:%s@127.0.0.1:5080", dst),
		From:        from,
		MaxDuration: int(dur.Seconds()),
	}); err != nil {
		t.Fatal(err)
	}
	for {
		ev, err := stream.Next(ctx)
		if err != nil {
			t.Fatal(err)
		}
		switch ev := ev.(type) {
		case *voiceblender.LegConnectedEvent:
			time.Sleep(time.Second)
			var aSs []*sessions.ExternalSession
			if err := tutorialCallsRpc.Call(ctx, utils.SessionSv1GetActiveSessions,
				&utils.SessionFilter{Filters: []string{"*string:~*req.Account:" + from}}, &aSs); err != nil {
				t.Fatal(err)
			}
			if len(aSs) != 1 || aSs[0].CGREvent.Event[utils.Destination] != dst {
				t.Errorf("expected one active session %s->%s, got: %s", from, dst, utils.ToJSON(aSs))
			}
		case *voiceblender.LegDisconnectedEvent:
			if int(ev.Cdr.DurationAnswered) != int(dur.Seconds()) {
				t.Errorf("expected the %s->%s call to last %v, got %vs", from, dst, dur, ev.Cdr.DurationAnswered)
			}
			return
		}
	}
}

func testCallCall1001To1002(t *testing.T) {
	time.Sleep(2 * time.Second)
	vbOriginate(t, "1001", "1002", 15*time.Second)
	time.Sleep(time.Second)
}

func testCallCall1002To1001(t *testing.T) {
	vbOriginate(t, "1002", "1001", 6*time.Second)
	time.Sleep(time.Second)
}

func testCallCall1001To1003(t *testing.T) {
	vbOriginate(t, "1001", "1003", 12*time.Second)
	time.Sleep(time.Second)
}

func testCallNoActiveSessions(t *testing.T) {
	var aSs []*sessions.ExternalSession
	if err := tutorialCallsRpc.Call(context.Background(), utils.SessionSv1GetActiveSessions,
		nil, &aSs); err == nil || err.Error() != utils.ErrNotFound.Error() {
		t.Errorf("expected no active sessions after the calls, got err: %v, sessions: %s", err, utils.ToJSON(aSs))
	}
}

func testCallCheckBalance(t *testing.T) {
	for acntID, expected := range map[string]float64{"1001": 9.985, "1002": 9.998} {
		var acc utils.Account
		if err := tutorialCallsRpc.Call(context.Background(), utils.AccountSv1GetAccount,
			&utils.TenantIDWithAPIOpts{TenantID: &utils.TenantID{Tenant: "cgrates.org", ID: acntID}},
			&acc); err != nil {
			t.Fatal(err)
		}
		units, _ := acc.Balances["MonetaryBalance"].Units.Float64()
		if units != expected {
			t.Errorf("expected account %s balance %v, got %v: %s", acntID, expected, units, utils.ToJSON(acc))
		}
	}
}

func testCallStopVoiceBlender(t *testing.T) {
	if vbCmd == nil || vbCmd.Process == nil {
		return
	}
	if err := vbCmd.Process.Kill(); err != nil {
		t.Error(err)
	}
	vbCmd.Wait()
}

func testCallStopCgrEngine(t *testing.T) {
	if err := engine.KillEngine(100); err != nil {
		t.Error(err)
	}
}

func testCallFS(t *testing.T) {
	switch optConf {
	case utils.Freeswitch:
		engine.ForceKillProcName(utils.Freeswitch, 1000)
	case utils.Asterisk:
		engine.ForceKillProcName(utils.Asterisk, 1000)
	default:
		t.Errorf("invalid option")
	}
}
