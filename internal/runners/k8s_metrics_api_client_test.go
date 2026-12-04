package runners

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
)

func TestGatherFromNodesAllSucceed(t *testing.T) {
	pvcA := types.NamespacedName{Namespace: "ns", Name: "pvc-a"}
	pvcB := types.NamespacedName{Namespace: "ns", Name: "pvc-b"}

	fetch := func(_ context.Context, nodeName string) (map[types.NamespacedName]*VolumeStats, error) {
		switch nodeName {
		case "node-a":
			return map[types.NamespacedName]*VolumeStats{pvcA: {AvailableBytes: 1}}, nil
		case "node-b":
			return map[types.NamespacedName]*VolumeStats{pvcB: {AvailableBytes: 2}}, nil
		default:
			t.Errorf("unexpected node: %s", nodeName)
			return nil, nil
		}
	}

	got, err := gatherFromNodes(context.Background(), logr.Discard(), []string{"node-a", "node-b"}, time.Second, fetch)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[pvcA] == nil || got[pvcA].AvailableBytes != 1 || got[pvcB] == nil || got[pvcB].AvailableBytes != 2 {
		t.Errorf("expected both PVCs merged, got %+v", got)
	}
}

func TestGatherFromNodesOneFails(t *testing.T) {
	pvcA := types.NamespacedName{Namespace: "ns", Name: "pvc-a"}

	fetch := func(_ context.Context, nodeName string) (map[types.NamespacedName]*VolumeStats, error) {
		if nodeName == "node-bad" {
			return nil, errors.New("kubelet unreachable")
		}
		return map[types.NamespacedName]*VolumeStats{pvcA: {AvailableBytes: 1}}, nil
	}

	got, err := gatherFromNodes(context.Background(), logr.Discard(), []string{"node-good", "node-bad"}, time.Second, fetch)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[pvcA] == nil {
		t.Errorf("expected only the healthy node's data, got %+v", got)
	}
}

func TestGatherFromNodesAllFail(t *testing.T) {
	fetch := func(_ context.Context, nodeName string) (map[types.NamespacedName]*VolumeStats, error) {
		return nil, errors.New("kubelet unreachable")
	}

	if _, err := gatherFromNodes(context.Background(), logr.Discard(), []string{"node-a", "node-b"}, time.Second, fetch); err == nil {
		t.Fatal("expected an error when every node fails, got nil")
	}
}

func TestGatherFromNodesContextCancelled(t *testing.T) {
	fetch := func(_ context.Context, nodeName string) (map[types.NamespacedName]*VolumeStats, error) {
		return nil, errors.New("kubelet unreachable")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gatherFromNodes(ctx, logr.Discard(), []string{"node-a", "node-b"}, time.Second, fetch); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestGatherFromNodesAppliesRequestTimeout(t *testing.T) {
	const requestTimeout = 3 * time.Second
	fetch := func(ctx context.Context, nodeName string) (map[types.NamespacedName]*VolumeStats, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Errorf("node %s: expected a request deadline, got none", nodeName)
		} else if remaining := time.Until(deadline); remaining <= requestTimeout-time.Second || remaining > requestTimeout {
			t.Errorf("node %s: expected the deadline about %s away, got %s", nodeName, requestTimeout, remaining)
		}
		return nil, nil
	}

	_, err := gatherFromNodes(context.Background(), logr.Discard(), []string{"node-a"}, requestTimeout, fetch)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNewK8sMetricsApiClientAppliesRateLimit(t *testing.T) {
	testCases := []struct {
		name  string
		qps   float32
		burst int
	}{
		{name: "client-go defaults", qps: 0, burst: 0},
		{name: "custom", qps: 50, burst: 100},
		{name: "rate limiting disabled", qps: -1, burst: 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewK8sMetricsApiClient(logr.Discard(), tc.qps, tc.burst, 10*time.Second)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			config := &rest.Config{}
			client.(*k8sMetricsApiClient).applyRateLimit(config)
			if config.QPS != tc.qps || config.Burst != tc.burst {
				t.Errorf("expected QPS=%v Burst=%d, got QPS=%v Burst=%d", tc.qps, tc.burst, config.QPS, config.Burst)
			}
		})
	}
}

func TestNewK8sMetricsApiClientRejectsInvalidOptions(t *testing.T) {
	testCases := []struct {
		name           string
		qps            float32
		burst          int
		requestTimeout time.Duration
	}{
		{name: "negative burst", qps: 0, burst: -1, requestTimeout: 10 * time.Second},
		{name: "qps without burst", qps: 50, burst: 0, requestTimeout: 10 * time.Second},
		{name: "zero request timeout", qps: 0, burst: 0, requestTimeout: 0},
		{name: "negative request timeout", qps: 0, burst: 0, requestTimeout: -time.Second},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewK8sMetricsApiClient(logr.Discard(), tc.qps, tc.burst, tc.requestTimeout); err == nil {
				t.Fatal("expected an error, got nil")
			}
		})
	}
}
