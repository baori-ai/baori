package driver_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/s3"
)

// @obligation AC-98
func TestAC98OnlyFourteenToThirtyDaysAreTakenAndNothingIsDeletedNorAnyExpiryRuleWritten(t *testing.T) {
	r := newStopRig(t, -1)
	d := r.harness.driver
	before := len(r.harness.recorder.sent)
	for days, want := range map[int]error{
		0: drivers.ErrFolderDays, 13: drivers.ErrFolderDays, 14: nil, 30: nil, 31: drivers.ErrFolderDays,
	} {
		got, err := d.KeepRunFolders(t.Context(), r.ref, days, person())
		if !errors.Is(err, want) || (want == nil && got.Set != days) {
			t.Errorf("AC-98 %d days gave %+v, %v, want %v", days, got, err, want)
		}
	}
	for _, one := range r.harness.recorder.sent[before:] {
		if one.method != http.MethodPost || one.path != "/2015-03-31/functions/"+r.ref.ID+"/invocations" {
			t.Errorf("AC-98 the setting sent %s %s, want one invoke of the guard alone", one.method, one.path)
		}
	}
	for _, rule := range s3.DefaultRules() {
		if rule.ExpireDays != 0 {
			t.Errorf("AC-98 the bucket's rule %s deletes after %d days", rule.ID, rule.ExpireDays)
		}
	}
}

// @obligation AC-98
func TestAC98EgretNeverShortensAndAGuardThatDoesNotAnswerIsAnError(t *testing.T) {
	r := newStopRig(t, -1)
	d := r.harness.driver
	egret := drivers.Asked{Kind: "egret", Key: "K-2", At: noon()}
	for _, step := range []struct {
		who  drivers.Asked
		days int
		want error
		so   bool
	}{
		{egret, 30, nil, false},
		{egret, 30, nil, true},
		{egret, 14, drivers.ErrShorter, false},
		{person(), 14, nil, false},
	} {
		got, err := d.KeepRunFolders(t.Context(), r.ref, step.days, step.who)
		if !errors.Is(err, step.want) || got.Already != step.so {
			t.Errorf("AC-98 %s asking %d days gave %+v, %v", step.who.Kind, step.days, got, err)
		}
	}
	r.fake.invoked = func([]byte) (int, any) { return http.StatusBadRequest, errorCode("InvalidRequestContentException") }
	if _, err := d.KeepRunFolders(t.Context(), r.ref, 30, person()); err == nil {
		t.Error("AC-98 a guard that refused was taken as done")
	}
	if _, err := d.KeepRunFolders(t.Context(), drivers.EnvironmentRef{}, 30, person()); err == nil {
		t.Error("AC-98 an environment with no name was set")
	}
}
