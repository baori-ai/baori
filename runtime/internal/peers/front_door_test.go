package peers

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// frontImage is the nginx image tag of desk's front door in the peers compose file.
var frontImage = regexp.MustCompile(`(?m)^  peers-desk-front:\n(?:    .*\n)*?    image: nginx:(\d+)\.(\d+)-alpine$`)

// The first nginx line on OpenSSL 3.5, the first OpenSSL with the hybrid ML-KEM key exchanges.
const firstPostQuantumNginxMinor = 29

// TestThePeersFrontDoorOffersWhatAGuardCallsAPeerWith guards the calls between agents compose proof: shop's guard
// calls desk's front door with transit.ForBaori, TLS 1.3 only and the suite's post-quantum key exchange only, so the
// front door must offer TLS 1.3 and exactly that group on an nginx whose OpenSSL has it. A front door on an older
// OpenSSL fails every handshake and parks the call; one whose group is set fails to start instead, loudly.
func TestThePeersFrontDoorOffersWhatAGuardCallsAPeerWith(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docker", "compose.peers.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	client, err := transit.ForBaori(s, nil)
	if err != nil || len(client.CurvePreferences) != 1 {
		t.Fatalf("a guard's peer setting is %+v: %v", client, err)
	}
	group := client.CurvePreferences[0].String()
	for _, line := range []string{"ssl_protocols TLSv1.3;", "ssl_ecdh_curve " + group + ";"} {
		if !strings.Contains(text, "        "+line+"\n") {
			t.Errorf("desk's front door does not set %q, so a guard's peer call never completes its handshake", line)
		}
	}
	version := frontImage.FindStringSubmatch(text)
	if version == nil {
		t.Fatal("desk's front door is not an nginx alpine image of a known version")
	}
	major, _ := strconv.Atoi(version[1])
	minor, _ := strconv.Atoi(version[2])
	if major == 1 && minor < firstPostQuantumNginxMinor {
		t.Fatalf("nginx %s.%s is built on an OpenSSL without %s; use 1.%d or later", version[1], version[2], group,
			firstPostQuantumNginxMinor)
	}
}
