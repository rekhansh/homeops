package remoteaccess

import (
	"context"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type fakeWGRunner struct {
	dumpOut string
}

func (f fakeWGRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	if name == "wg" && len(args) >= 3 && args[2] == "dump" {
		return []byte(f.dumpOut), nil
	}
	return []byte("interface: wg0"), nil
}

func TestWireGuardProviderIdentityAndPeers(t *testing.T) {
	ctx := context.Background()
	p := NewWireGuardProvider()
	p.lookPath = func(string) (string, error) { return "/usr/bin/wg", nil }
	p.runner = fakeWGRunner{
		dumpOut: "priv\tpubHost123\t51820\toff\npeerPubKeyAlpha\t\t1.2.3.4:51820\t10.10.0.2/32\t1700000000\t120\t240\toff\n",
	}
	_ = p.Configure(ctx, map[string]any{"interfaceName": "wg0", "endpoint": "10.10.0.1"}, nil)

	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy wireguard, got %+v", h)
	}
	id, err := p.NodeIdentity(ctx)
	if err != nil || !id.Online || id.IP != "10.10.0.1" {
		t.Fatalf("NodeIdentity() = (%+v, %v)", id, err)
	}
	peers, err := p.ListPeers(ctx)
	if err != nil || len(peers) != 1 || peers[0].IPs[0] != "10.10.0.2" || !peers[0].Online {
		t.Fatalf("ListPeers() = (%+v, %v)", peers, err)
	}
}
