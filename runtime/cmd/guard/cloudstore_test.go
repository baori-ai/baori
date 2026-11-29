package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	"github.com/baori-ai/baori/runtime/internal/store/postgres/cloudsql"
)

const issuedSignIn = "fake-cloud-sql-sign-in"

// keyTargetSetting names the setting a cloud driver gives the guard naming its cloud.
const keyTargetSetting = "BAORI_TARGET"

// fakeConnection is a Cloud SQL instance connection name that names no instance.
const fakeConnection = "a:b:c"

// cloudServing is a guard on a cloud install whose image declared no store, reading the given settings.
func cloudServing(t *testing.T, settings map[string]string) serving {
	t.Helper()
	inProject(t, "storage/\n")
	s := servingOn("storage/baori.db")
	s.env = func(key string) string { return settings[key] }
	return s
}

// @obligation AC-45
// @obligation AC-55
func TestAC45ACloudInstallOpensItsStoreOnTheWholeDatabaseURLAndNeverSaysTheURL(t *testing.T) {
	address := (&url.URL{
		Scheme: postgres.Name, User: url.UserPassword("baori", "fake-password"), Host: "127.0.0.1:1", Path: "/postgres",
		RawQuery: "sslmode=disable&connect_timeout=1",
	}).String()
	for _, target := range []string{keyedwire.TargetAzure, keyedwire.TargetDigitalOcean, targetGoogle} {
		s := cloudServing(t, map[string]string{keyTargetSetting: target, postgres.DatabaseURLSetting: address})
		_, err := openStore(t.Context(), s, nil)
		if !errors.Is(err, postgres.ErrUnreachable) || !strings.Contains(err.Error(), cloudDatabase) ||
			strings.Contains(err.Error(), "fake-password") {
			t.Errorf("on %s the store gave %v", target, err)
		}
	}
}

func TestACloudInstallWithNoDatabaseSettingIsRefusedNamingTheSettingToSet(t *testing.T) {
	for _, settings := range []map[string]string{
		{keyTargetSetting: keyedwire.TargetAzure},
		{
			keyTargetSetting: keyedwire.TargetAzure, cloudsql.ConnectionSetting: fakeConnection,
			cloudsql.UserSetting: "baori@a.iam",
		},
		{keyTargetSetting: targetGoogle, cloudsql.ConnectionSetting: fakeConnection},
	} {
		_, err := openStore(t.Context(), cloudServing(t, settings), nil)
		if err == nil || !strings.Contains(err.Error(), "set "+postgres.DatabaseURLSetting) {
			t.Errorf("the settings %v gave %v", settings, err)
		}
	}
}

// @obligation AC-50
func TestAC50OnGoogleCloudTheStoreSignsInOverTheSocketWithAMetadataTokenOnlyInThatMode(t *testing.T) {
	var asked atomic.Int32
	metadata := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Header.Get("Metadata-Flavor") != "Google" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Metadata-Flavor", "Google")
		_, _ = io.WriteString(w, `{"access_token":"`+issuedSignIn+`","expires_in":3600}`)
	}))
	t.Cleanup(metadata.Close)
	host := strings.TrimPrefix(metadata.URL, "http://")
	s := cloudServing(t, map[string]string{
		keyTargetSetting: targetGoogle, cloudsql.ConnectionSetting: "acme:europe-west1:none",
		cloudsql.UserSetting: "baori@acme.iam", cloudsql.MetadataHostSetting: host,
	})
	_, err := openStore(t.Context(), s, nil)
	if !errors.Is(err, postgres.ErrUnreachable) || strings.Contains(err.Error(), issuedSignIn) || asked.Load() == 0 {
		t.Fatalf("the Cloud SQL store gave %v after %d token asks", err, asked.Load())
	}
	asked.Store(0)
	withURL := cloudServing(t, map[string]string{
		keyTargetSetting: targetGoogle, cloudsql.MetadataHostSetting: host,
		postgres.DatabaseURLSetting: "postgres://baori@127.0.0.1:1/postgres?sslmode=disable&connect_timeout=1",
	})
	if _, err := openStore(t.Context(), withURL, nil); err == nil || asked.Load() != 0 {
		t.Fatalf("a store on a whole url asked the metadata server %d times (%v)", asked.Load(), err)
	}
}

func TestAMetadataHostOutsideThisMachineStopsTheGoogleStore(t *testing.T) {
	s := cloudServing(t, map[string]string{
		keyTargetSetting: targetGoogle, cloudsql.ConnectionSetting: fakeConnection, cloudsql.UserSetting: "baori@a.iam",
		cloudsql.MetadataHostSetting: "metadata.example.test",
	})
	if _, err := openStore(t.Context(), s, nil); !errors.Is(err, cloudsql.ErrMetadataHost) {
		t.Fatalf("an outside metadata host gave %v", err)
	}
}

func TestACloudStoreWithAPoolSettingItCannotReadStopsNamingTheSetting(t *testing.T) {
	s := cloudServing(t, map[string]string{
		keyTargetSetting: keyedwire.TargetAzure, postgres.DatabaseURLSetting: "postgres://baori@127.0.0.1:1/postgres",
		postgres.MaxOpenConnsSetting: "many",
	})
	_, err := openStore(t.Context(), s, nil)
	if err == nil || !strings.Contains(err.Error(), postgres.MaxOpenConnsSetting) {
		t.Fatalf("an unreadable pool setting gave %v", err)
	}
}

// @obligation AC-55
func TestAC55ACloudInstallWhoseDatabaseCACannotBeReadRefusesToStartNamingTheSetting(t *testing.T) {
	address := (&url.URL{
		Scheme: postgres.Name, User: url.UserPassword("baori", "fake-password"), Host: "127.0.0.1:1", Path: "/postgres",
		RawQuery: "sslmode=require&connect_timeout=1",
	}).String()
	s := cloudServing(t, map[string]string{
		keyTargetSetting: keyedwire.TargetDigitalOcean, postgres.DatabaseURLSetting: address,
		postgres.DatabaseCASetting: "not a certificate",
	})
	_, err := openStore(t.Context(), s, nil)
	if !errors.Is(err, postgres.ErrDatabaseCA) || !strings.Contains(err.Error(), postgres.DatabaseCASetting) ||
		strings.Contains(err.Error(), "fake-password") {
		t.Fatalf("an unreadable CA gave %v", err)
	}
}
