package sfu

import (
	"log"
	"sync"

	"github.com/pion/webrtc/v4"
)

// Room coordinates peers and tracks in a single meeting room
type Room struct {
	Code  string
	API   *webrtc.API
	peers map[string]*Peer
	mu    sync.RWMutex

	OnPeerLeft func(peerID string)
}

func NewRoom(code string, api *webrtc.API) *Room {
	return &Room{
		Code:  code,
		API:   api,
		peers: make(map[string]*Peer),
	}
}

// AddPeer registers a new peer into the room and subscribes them to existing tracks
func (r *Room) AddPeer(peer *Peer) {
	r.mu.Lock()
	r.peers[peer.ID] = peer
	peersList := make([]*Peer, 0, len(r.peers))
	for _, p := range r.peers {
		if p.ID != peer.ID {
			peersList = append(peersList, p)
		}
	}
	r.mu.Unlock()

	// Subscribe this new peer to all already published tracks from existing peers
	for _, existingPeer := range peersList {
		tracks := existingPeer.GetPublishedTracks()
		for _, track := range tracks {
			if err := peer.SubscribeToTrack(track); err != nil {
				log.Printf("[Room %s] Error subscribing %s to track %s: %v", r.Code, peer.ID, track.ID(), err)
			}
		}
	}
}

// DistributeTrack delivers a newly published track to all other peers in the room
func (r *Room) DistributeTrack(publisherID string, track *webrtc.TrackLocalStaticRTP) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for id, peer := range r.peers {
		if id == publisherID {
			continue // Do not send peer's own tracks back to themselves
		}

		if err := peer.SubscribeToTrack(track); err != nil {
			log.Printf("[Room %s] Failed to subscribe peer %s to track %s: %v", r.Code, id, track.ID(), err)
			continue
		}

		// Trigger renegotiation if callback is registered
		if peer.OnNegotiationNeeded != nil {
			offer, err := peer.PC.CreateOffer(nil)
			if err == nil {
				if err := peer.PC.SetLocalDescription(offer); err == nil {
					peer.OnNegotiationNeeded(offer)
				}
			}
		}
	}
}

// GetPeer retrieves a peer by ID
func (r *Room) GetPeer(peerID string) (*Peer, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.peers[peerID]
	return p, ok
}

// ListPeers returns a list of all active peers in the room
func (r *Room) ListPeers() []*Peer {
	r.mu.RLock()
	defer r.mu.RUnlock()

	list := make([]*Peer, 0, len(r.peers))
	for _, p := range r.peers {
		list = append(list, p)
	}
	return list
}

// RemovePeer removes a peer from the room and unsubscribes their tracks from others
func (r *Room) RemovePeer(peerID string) {
	r.mu.Lock()
	peer, exists := r.peers[peerID]
	if !exists {
		r.mu.Unlock()
		return
	}
	delete(r.peers, peerID)
	r.mu.Unlock()

	// Unsubscribe remaining peers from this peer's tracks
	tracks := peer.GetPublishedTracks()
	r.mu.RLock()
	for _, remainingPeer := range r.peers {
		for _, t := range tracks {
			remainingPeer.UnsubscribeFromTrack(t.ID())
		}
	}
	r.mu.RUnlock()

	peer.Close()

	if r.OnPeerLeft != nil {
		r.OnPeerLeft(peerID)
	}
}

// Close terminates all peers in the room
func (r *Room) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, p := range r.peers {
		p.Close()
	}
	r.peers = make(map[string]*Peer)
}
