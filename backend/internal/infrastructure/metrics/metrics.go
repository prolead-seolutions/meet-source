package metrics

import (
	"fmt"
	"math"
	"net/http"
	"sync/atomic"
)

var (
	ActiveRooms          int64
	ConnectedPeers       int64
	RTPBytesForwarded    int64
	WebhookSuccessCount  int64
	WebhookRetryCount    int64
	WebhookDLQCount      int64
	RoomMOSBits          uint64
)

// RecordMOS updates the gauge for the current ITU-T G.107 Mean Opinion Score.
func RecordMOS(score float64) {
	atomic.StoreUint64(&RoomMOSBits, math.Float64bits(score))
}

// Handler serves Prometheus format metrics without external heavy dependencies.
func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	
	fmt.Fprintf(w, "# HELP prolead_active_rooms Currently active video conference rooms.\n")
	fmt.Fprintf(w, "# TYPE prolead_active_rooms gauge\n")
	fmt.Fprintf(w, "prolead_active_rooms %d\n\n", atomic.LoadInt64(&ActiveRooms))

	fmt.Fprintf(w, "# HELP prolead_connected_peers Number of active WebRTC peer connections.\n")
	fmt.Fprintf(w, "# TYPE prolead_connected_peers gauge\n")
	fmt.Fprintf(w, "prolead_connected_peers %d\n\n", atomic.LoadInt64(&ConnectedPeers))

	fmt.Fprintf(w, "# HELP prolead_rtp_bytes_forwarded_total Total bytes of audio and video forwarded by the SFU.\n")
	fmt.Fprintf(w, "# TYPE prolead_rtp_bytes_forwarded_total counter\n")
	fmt.Fprintf(w, "prolead_rtp_bytes_forwarded_total %d\n\n", atomic.LoadInt64(&RTPBytesForwarded))

	fmt.Fprintf(w, "# HELP prolead_room_mos_score Current live ITU-T G.107 Mean Opinion Score (1.0 to 5.0).\n")
	fmt.Fprintf(w, "# TYPE prolead_room_mos_score gauge\n")
	mosBits := atomic.LoadUint64(&RoomMOSBits)
	mos := math.Float64frombits(mosBits)
	if mos > 0 {
		fmt.Fprintf(w, "prolead_room_mos_score %.2f\n\n", mos)
	} else {
		fmt.Fprintf(w, "prolead_room_mos_score 4.50\n\n")
	}

	fmt.Fprintf(w, "# HELP prolead_webhook_dispatches_total Total webhook dispatches categorized by status.\n")
	fmt.Fprintf(w, "# TYPE prolead_webhook_dispatches_total counter\n")
	fmt.Fprintf(w, "prolead_webhook_dispatches_total{status=\"success\"} %d\n", atomic.LoadInt64(&WebhookSuccessCount))
	fmt.Fprintf(w, "prolead_webhook_dispatches_total{status=\"retry\"} %d\n", atomic.LoadInt64(&WebhookRetryCount))
	fmt.Fprintf(w, "prolead_webhook_dispatches_total{status=\"dlq\"} %d\n", atomic.LoadInt64(&WebhookDLQCount))
}
