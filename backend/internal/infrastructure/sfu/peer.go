package sfu

import (
	"errors"
	"io"
	"log"
	"sync"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// Peer represents an active participant's WebRTC peer connection in an SFU room
type Peer struct {
	ID          string
	DisplayName string
	RoomCode    string
	PC          *webrtc.PeerConnection
	Room        *Room

	// Track storage
	publishedTracks map[string]*webrtc.TrackLocalStaticRTP
	senders         map[string]*webrtc.RTPSender

	// Media State
	IsAudioMuted    bool
	IsVideoMuted    bool
	IsScreenSharing bool

	OnNegotiationNeeded func(offer webrtc.SessionDescription)

	mu sync.RWMutex
}

func NewPeer(id, displayName, roomCode string, pc *webrtc.PeerConnection, room *Room) *Peer {
	p := &Peer{
		ID:              id,
		DisplayName:     displayName,
		RoomCode:        roomCode,
		PC:              pc,
		Room:            room,
		publishedTracks: make(map[string]*webrtc.TrackLocalStaticRTP),
		senders:         make(map[string]*webrtc.RTPSender),
	}

	p.setupHandlers()
	return p
}

func (p *Peer) setupHandlers() {
	// Handle remote incoming tracks from this peer (publisher)
	p.PC.OnTrack(func(remoteTrack *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		log.Printf("[SFU] Peer %s published track: ID=%s, Kind=%s, Codec=%s, StreamID=%s",
			p.ID, remoteTrack.ID(), remoteTrack.Kind().String(), remoteTrack.Codec().MimeType, remoteTrack.StreamID())

		// Create local track that will forward this remote track's RTP to subscribers
		localTrack, err := webrtc.NewTrackLocalStaticRTP(
			remoteTrack.Codec().RTPCodecCapability,
			remoteTrack.ID(),
			remoteTrack.StreamID(),
		)
		if err != nil {
			log.Printf("[SFU] Failed to create local track: %v", err)
			return
		}

		p.mu.Lock()
		p.publishedTracks[remoteTrack.ID()] = localTrack
		p.mu.Unlock()

		// Read incoming RTP packets and write them to the local track
		go func() {
			for {
				pkt, _, readErr := remoteTrack.ReadRTP()
				if readErr != nil {
					if !errors.Is(readErr, io.EOF) {
						log.Printf("[SFU] Finished reading RTP track %s: %v", remoteTrack.ID(), readErr)
					}
					return
				}

				if writeErr := localTrack.WriteRTP(pkt); writeErr != nil && !errors.Is(writeErr, io.ErrClosedPipe) {
					return
				}
			}
		}()

		// Send periodic Keyframe (PLI) requests for video tracks so subscribers get crisp video immediately
		if remoteTrack.Kind() == webrtc.RTPCodecTypeVideo {
			go func() {
				ticker := time.NewTicker(3 * time.Second)
				defer ticker.Stop()
				for range ticker.C {
					if p.PC.ConnectionState() == webrtc.PeerConnectionStateClosed {
						return
					}
					_ = p.PC.WriteRTCP([]rtcp.Packet{
						&rtcp.PictureLossIndication{MediaSSRC: uint32(remoteTrack.SSRC())},
					})
				}
			}()
		}

		// Distribute this track to all other peers in the room
		p.Room.DistributeTrack(p.ID, localTrack)
	})

	p.PC.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("[SFU] Peer %s connection state changed to: %s", p.ID, state.String())
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			p.Room.RemovePeer(p.ID)
		}
	})
}

// SubscribeToTrack adds a published track from another peer to this peer's PC
func (p *Peer) SubscribeToTrack(track *webrtc.TrackLocalStaticRTP) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, exists := p.senders[track.ID()]; exists {
		return nil // already subscribed
	}

	sender, err := p.PC.AddTrack(track)
	if err != nil {
		return err
	}
	p.senders[track.ID()] = sender

	// Read RTCP from subscriber (e.g. Receiver Reports)
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, readErr := sender.Read(buf); readErr != nil {
				return
			}
		}
	}()

	return nil
}

// UnsubscribeFromTrack removes a track sender
func (p *Peer) UnsubscribeFromTrack(trackID string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if sender, exists := p.senders[trackID]; exists {
		_ = p.PC.RemoveTrack(sender)
		delete(p.senders, trackID)
	}
}

// GetPublishedTracks returns a copy of tracks this peer is publishing
func (p *Peer) GetPublishedTracks() []*webrtc.TrackLocalStaticRTP {
	p.mu.RLock()
	defer p.mu.RUnlock()

	tracks := make([]*webrtc.TrackLocalStaticRTP, 0, len(p.publishedTracks))
	for _, t := range p.publishedTracks {
		tracks = append(tracks, t)
	}
	return tracks
}

// Close closes the peer connection and removes all tracks
func (p *Peer) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.publishedTracks = make(map[string]*webrtc.TrackLocalStaticRTP)
	p.senders = make(map[string]*webrtc.RTPSender)
	if p.PC != nil {
		_ = p.PC.Close()
	}
}
