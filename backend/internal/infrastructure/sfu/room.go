package sfu

import (
	"log"
	"sync"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// Room coordinates peers and tracks in a single meeting room
type Room struct {
	Code            string
	API             *webrtc.API
	MaxParticipants int // Fix #13: enforce cap
	peers           map[string]*Peer
	trackPublishers map[string]string // Gap #4: trackID -> publisherPeerID
	trackSSRCs      map[string]uint32 // trackID -> publisher track SSRC for keyframe requests
	mu              sync.RWMutex

	OnPeerLeft func(peerID string)
}

func NewRoom(code string, api *webrtc.API) *Room {
	return &Room{
		Code:            code,
		API:             api,
		MaxParticipants: 50,
		peers:           make(map[string]*Peer),
		trackPublishers: make(map[string]string),
		trackSSRCs:      make(map[string]uint32),
	}
}

// ParticipantCount returns the current number of peers (thread-safe).
func (r *Room) ParticipantCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.peers)
}

// AddPeer registers a new peer into the room.
// Returns false if the room is at capacity. Fix #13.
func (r *Room) AddPeer(peer *Peer) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Fix #13: enforce participant cap
	if r.MaxParticipants > 0 && len(r.peers) >= r.MaxParticipants {
		log.Printf("[Room %s] Rejecting peer %s: room at capacity (%d)", r.Code, peer.ID, r.MaxParticipants)
		return false
	}

	r.peers[peer.ID] = peer
	return true
}

// SubscribePeerToExistingTracks attaches all currently published tracks to the new peer.
func (r *Room) SubscribePeerToExistingTracks(peer *Peer) int {
	r.mu.RLock()
	peersList := make([]*Peer, 0, len(r.peers))
	for _, p := range r.peers {
		if p.ID != peer.ID {
			peersList = append(peersList, p)
		}
	}
	r.mu.RUnlock()

	subscribedCount := 0
	for _, existingPeer := range peersList {
		tracks := existingPeer.GetPublishedTracks()
		for _, track := range tracks {
			if err := peer.SubscribeToTrack(track); err != nil {
				log.Printf("[Room %s] Error subscribing %s to track %s: %v", r.Code, peer.ID, track.ID(), err)
			} else {
				subscribedCount++
				r.RequestKeyframe(track.ID())
				// Follow-up keyframes to ensure the new peer's video decoder catches an IDR frame once connected
				go func(tid string) {
					time.Sleep(500 * time.Millisecond)
					r.RequestKeyframe(tid)
					time.Sleep(1000 * time.Millisecond)
					r.RequestKeyframe(tid)
				}(track.ID())
			}
		}
	}
	return subscribedCount
}

// DistributeTrack delivers a newly published track to all other peers in the room.
// Fix #6: snapshot subscriber list before releasing lock, then renegotiate without holding lock.
func (r *Room) DistributeTrack(publisherID string, track *webrtc.TrackLocalStaticRTP) {
	// Snapshot subscribers and record publisher under lock
	r.mu.Lock()
	r.trackPublishers[track.ID()] = publisherID
	subscribers := make([]*Peer, 0, len(r.peers))
	for id, peer := range r.peers {
		if id != publisherID {
			subscribers = append(subscribers, peer)
		}
	}
	r.mu.Unlock()

	// Operate on snapshot with no lock held — safe to call blocking CreateOffer
	for _, peer := range subscribers {
		if err := peer.SubscribeToTrack(track); err != nil {
			log.Printf("[Room] Failed to subscribe peer %s to track %s: %v", peer.ID, track.ID(), err)
			continue
		}

		// Trigger renegotiation (or defer if peer is currently busy)
		peer.Renegotiate()
	}
}

// UndistributeTrack removes an un-published or stopped track from all subscribers. Fix #5.
func (r *Room) UndistributeTrack(publisherID string, trackID string) {
	r.mu.Lock()
	delete(r.trackPublishers, trackID)
	delete(r.trackSSRCs, trackID)
	subscribers := make([]*Peer, 0, len(r.peers))
	for id, peer := range r.peers {
		if id != publisherID {
			subscribers = append(subscribers, peer)
		}
	}
	r.mu.Unlock()

	for _, peer := range subscribers {
		peer.UnsubscribeFromTrack(trackID)
		peer.Renegotiate()
	}
}

// GetPeer retrieves a peer by ID
func (r *Room) GetPeer(peerID string) (*Peer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.peers[peerID]
	return p, ok
}

// ListPeers returns a snapshot of all active peers in the room
func (r *Room) ListPeers() []*Peer {
	r.mu.RLock()
	defer r.mu.RUnlock()

	list := make([]*Peer, 0, len(r.peers))
	for _, p := range r.peers {
		list = append(list, p)
	}
	return list
}

// RemovePeer removes a peer from the room and cleans up.
// Fix #14: snapshot peers inside write-lock, then operate outside.
func (r *Room) RemovePeer(peerID string) {
	r.mu.Lock()
	peer, exists := r.peers[peerID]
	if !exists {
		r.mu.Unlock()
		return
	}
	delete(r.peers, peerID)

	// Snapshot remaining peers while holding write-lock
	remaining := make([]*Peer, 0, len(r.peers))
	for _, p := range r.peers {
		remaining = append(remaining, p)
	}
	r.mu.Unlock() // Release lock before any blocking operations

	// Get published tracks from departing peer (no lock needed; peer removed from map)
	tracks := peer.GetPublishedTracks()

	// Unsubscribe remaining peers from departed peer's tracks and renegotiate (Fix #5)
	for _, remainingPeer := range remaining {
		for _, t := range tracks {
			remainingPeer.UnsubscribeFromTrack(t.ID())
		}
		remainingPeer.Renegotiate()
	}

	r.mu.Lock()
	for _, t := range tracks {
		delete(r.trackPublishers, t.ID())
		delete(r.trackSSRCs, t.ID())
	}
	r.mu.Unlock()

	// Close peer safely after all lock operations done (Fix #14)
	peer.Close()

	if r.OnPeerLeft != nil {
		r.OnPeerLeft(peerID)
	}
}

// Close terminates all peers in the room
func (r *Room) Close() {
	r.mu.Lock()
	peers := make([]*Peer, 0, len(r.peers))
	for _, p := range r.peers {
		peers = append(peers, p)
	}
	r.peers = make(map[string]*Peer)
	r.mu.Unlock()

	// Close outside the lock (Fix #14)
	for _, p := range peers {
		p.Close()
	}
}

// SetTrackSSRC stores the SSRC of a published track so PLI packets can target it directly
func (r *Room) SetTrackSSRC(trackID string, ssrc uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trackSSRCs[trackID] = ssrc
}

// RequestKeyframe finds the publisher for trackID and dispatches an RTCP PLI packet with the track's real SSRC.
func (r *Room) RequestKeyframe(trackID string) {
	r.mu.RLock()
	pubID, exists := r.trackPublishers[trackID]
	ssrc := r.trackSSRCs[trackID]
	var pubPeer *Peer
	if exists {
		pubPeer = r.peers[pubID]
	}
	r.mu.RUnlock()

	if pubPeer != nil && pubPeer.PC != nil {
		packets := []rtcp.Packet{}
		if ssrc != 0 {
			packets = append(packets, &rtcp.PictureLossIndication{MediaSSRC: ssrc})
		}
		// Also send fallback MediaSSRC 0
		packets = append(packets, &rtcp.PictureLossIndication{MediaSSRC: 0})
		_ = pubPeer.PC.WriteRTCP(packets)
	}
}
