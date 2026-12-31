package cloud

import (
	"context"
	"runtime/metrics"
	"strconv"
	"time"
)

const (
	heapInterval = 5 * time.Second
	// In the first minute the heap is reported at every interval, later only at every sixth.
	lastStartupReport = 12
	regularReport     = 6
	heapMetric        = "/memory/classes/heap/objects:bytes"
)

// reportHeap tells the controller regularly how much memory the proxy uses.
func (c *Connection) reportHeap(ctx context.Context) {
	ticker := time.NewTicker(heapInterval)
	defer ticker.Stop()
	subject := c.NetworkID() + ".server." + ServerID() + ".heap-usage"
	for report := 0; ; report++ {
		// While disconnected, NATS would keep all reports and send them at once later.
		if (report <= lastStartupReport || report%regularReport == 0) && c.Connected() {
			if err := c.nats.Publish(subject, strconv.AppendUint(nil, usedHeap(), 10)); err != nil {
				c.log.V(1).Info("could not report the heap usage", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func usedHeap() uint64 {
	samples := []metrics.Sample{{Name: heapMetric}}
	metrics.Read(samples)
	return samples[0].Value.Uint64()
}
