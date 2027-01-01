package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// ownerCase is one deploy of the environment production, made as one owner and asked for as another.
type ownerCase struct {
	name          string
	made, asked   []string
	code, recover string
}

func ownerCases() []ownerCase {
	return []ownerCase{
		{"another application, no flag", []string{appFlag, otherApp}, nil, CodeOtherOwner, appFlag},
		{"another application and name", []string{appFlag, otherApp}, []string{appFlag, "shop"}, CodeOtherOwner, appFlag},
		{"another project", []string{ownerFlag, "other"}, nil, CodeOtherOwner, appFlag},
		{"no owner", nil, nil, CodeUnclaimed, "--claim-environment"},
	}
}

// unownedState takes the owner's tags out of the state, as a deploy before owners left it.
func unownedState(t *testing.T, b *bench) {
	t.Helper()
	_, state := records(t, b)
	plain := regexp.MustCompile(`"baori:(owner|project)": ?"[^"]*",?`).ReplaceAllString(state, "")
	plain = regexp.MustCompile(`,(\s*})`).ReplaceAllString(plain, "$1")
	b.file(t, "state.json", []byte(plain))
}

// TestAC48ADeployOntoAnotherOwnersEnvironmentIsRefusedBeforeAnyWriteAndNamesTheFlag proves each refusal leaves the
// state and the containers as they were, and that its recovery names the flag to give.
//
// @obligation AC-48
func TestAC48ADeployOntoAnotherOwnersEnvironmentIsRefusedBeforeAnyWriteAndNamesTheFlag(t *testing.T) {
	for _, c := range ownerCases() {
		t.Run("AC-48 "+c.name, func(t *testing.T) {
			b := newBench(t)
			made := append([]string{ownerFlag, ownProject}, c.made...)
			if result, code, _ := b.run(t, b.args(made...)); code != 0 {
				t.Fatalf("the first deploy gave %d %+v", code, result)
			}
			if c.code == CodeUnclaimed {
				unownedState(t, b)
			}
			_, state := records(t, b)
			calls := len(b.seen())
			c.refused(t, b)
			c.refused(t, b, "--remove")
			if _, now := records(t, b); now != state || len(b.seen()) != calls {
				t.Errorf("a refused deploy changed the server: %v, state %s, was %s", b.seen()[calls:], now, state)
			}
		})
	}
}

func (c ownerCase) refused(t *testing.T, b *bench, step ...string) {
	t.Helper()
	asked := append(append([]string{ownerFlag, ownProject}, c.asked...), step...)
	result, code, _ := b.run(t, b.args(asked...))
	if code != exitRefused || result.Code != c.code || !strings.Contains(result.Recover, c.recover) {
		t.Errorf("%v gave %d %+v, want %s naming %s", asked, code, result, c.code, c.recover)
	}
}

// @obligation AC-48
func TestAC48AnAttachedEnvironmentKeepsItsIDWhateverIsPassedLater(t *testing.T) {
	b := newBench(t)
	mine := func(more ...string) []string { return b.args(append([]string{ownerFlag, ownProject}, more...)...) }
	run := func(args []string) {
		t.Helper()
		if result, code, _ := b.run(t, args); code != 0 {
			t.Fatalf("AC-48 %v gave %d %+v", args, code, result)
		}
	}
	run(mine())
	unownedState(t, b)
	before, _ := records(t, b)
	run(mine(claimFlag))
	run(mine())
	run(mine(appFlag, otherApp))
	after, state := records(t, b)
	for id := range before {
		if _, held := after[id]; !held || len(after) != len(before) {
			t.Fatalf("AC-48 the state holds %s, want the ids of %v", state, before)
		}
	}
	if !strings.Contains(state, `"`+ownProject+`"`) || strings.Contains(state, `"`+otherApp+`"`) || len(b.seen()) != 2 {
		t.Fatalf("AC-48 the state is %s after %v, want it claimed for acme-app with nothing started again", state, b.seen())
	}
}

// ownedFake is a cloud whose environment has another owner; it fails the test when anything is written.
type ownedFake struct {
	awsFake
	t *testing.T
}

func (*ownedFake) CheckOwner(context.Context, drivers.Location, drivers.Environment) error {
	return fmt.Errorf("%w: baori-acme-production-0a1b2c3d belongs to "+otherApp, drivers.ErrOtherOwner)
}

func (o *ownedFake) CreateLocation(context.Context, drivers.Location) (drivers.LocationRef, error) {
	o.t.Error("AC-48 a refused deploy made the location")
	return drivers.LocationRef{}, nil
}

// An agent image deploy pushes an image before it installs, so its first steps check the owner too.
//
// @obligation AC-48
func TestAC48NoStepOfACloudDeployWritesOntoAnotherOwnersEnvironment(t *testing.T) {
	b := newBench(t)
	b.deps.Targets["aws"] = func(Options) (drivers.Driver, error) { return &ownedFake{t: t}, nil }
	b.env[baseKeyOf("aws")] = "123456789012.dkr.ecr.eu-west-3.amazonaws.com/acme/agent"
	for _, step := range [][]string{nil, {printPinFlag}, {"--push", "acme/agent:local"}} {
		result, code, _ := b.run(t, append(awsArgs(), step...))
		if code != exitRefused || result.Code != CodeOtherOwner || !strings.Contains(result.Recover, appFlag) ||
			!strings.Contains(result.Message, "belongs to "+otherApp) {
			t.Errorf("AC-48 %v gave %d %+v, want %s", step, code, result, CodeOtherOwner)
		}
	}
}

// @obligation AC-48
func TestAC48AnApplicationNameNoCloudTakesIsRefusedAtTheFlags(t *testing.T) {
	b := newBench(t)
	for _, args := range [][]string{
		{appFlag, "Desk"}, {appFlag, "-desk"}, {appFlag, strings.Repeat("a", 64)}, {appFlag, otherApp, claimFlag},
	} {
		result, code, _ := b.run(t, b.args(args...))
		if code != exitRefused || result.Code != CodeBadFlag || result.Step != StepFlags || len(b.seen()) != 0 {
			t.Errorf("AC-48 %v gave %d %+v, want a refused flag", args, code, result)
		}
	}
}
