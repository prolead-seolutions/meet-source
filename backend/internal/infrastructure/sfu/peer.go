package sfu

import (
	"context"
	"errors"
	"io"
	"log"
	"strings"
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
	IsListener      bool

	OnNegotiationNeeded func(offer webrtc.SessionDescription)

	HandshakeComplete  bool
	needsRenegotiation bool
	renegMu            sync.Mutex

	// Fix #9: context for stopping goroutines cleanly
	ctx    context.Context
	cancel context.CancelFunc

	mu sync.RWMutex
}

func NewPeer(id, displayName, roomCode string, pc *webrtc.PeerConnection, room *Room) *Peer {
	ctx, cancel := context.WithCancel(context.Background())
	p := &Peer{
		ID:              id,
		DisplayName:     displayName,
		RoomCode:        roomCode,
		PC:              pc,
		Room:            room,
		publishedTracks: make(map[string]*webrtc.TrackLocalStaticRTP),
		senders:         make(map[string]*webrtc.RTPSender),
		ctx:             ctx,
		cancel:          cancel,
	}

	p.setupHandlers()
	return p
}

// TrackKey builds a unique identifier for a published track, preserving simulcast RID layers when present.
func TrackKey(trackID, rid string) string {
	if rid != "" {
		return trackID + ":" + rid
	}
	return trackID
}

func (p *Peer) setupHandlers() {
	// Handle remote incoming tracks from this peer (publisher)
	p.PC.OnTrack(func(remoteTrack *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		if p.IsListener {
			log.Printf("[SFU] Ignoring track %s from listener peer %s", remoteTrack.ID(), p.ID)
			return
		}
		trackKey := TrackKey(remoteTrack.ID(), remoteTrack.RID())
		log.Printf("[SFU] Peer %s published track: Key=%s, Kind=%s, Codec=%s, StreamID=%s",
			p.ID, trackKey, remoteTrack.Kind().String(), remoteTrack.Codec().MimeType, remoteTrack.StreamID())
		// Support simulcast RID routing (high: 'h', mid: 'm', low: 'l')
		rid := remoteTrack.RID()
		if rid != "" {
			log.Printf("[SFU] Simulcast layer detected for peer %s track %s: RID=%s", p.ID, remoteTrack.ID(), rid)
		}

		// Outbound stream ID: use publisher PeerID (or PeerID + "-screen")
		// This guarantees deterministic participant track assignment on clients.
		outboundStreamID := p.ID
		if strings.Contains(strings.ToLower(remoteTrack.StreamID()), "screen") || (p.IsScreenSharing && remoteTrack.Kind() == webrtc.RTPCodecTypeVideo && len(p.publishedTracks) > 0) {
			outboundStreamID = p.ID + "-screen"
		}

		// Create local track that will forward this remote track's RTP to subscribers
		localTrack, err := webrtc.NewTrackLocalStaticRTP(
			remoteTrack.Codec().RTPCodecCapability,
			trackKey,
			outboundStreamID,
		)
		if err != nil {
			log.Printf("[SFU] Failed to create local track: %v", err)
			return
		}

		p.mu.Lock()
		p.publishedTracks[trackKey] = localTrack
		p.mu.Unlock()

		if p.Room != nil {
			p.Room.SetTrackSSRC(trackKey, uint32(remoteTrack.SSRC()))
		}

		// Fix #9: Use a context tied to this track's lifetime so the PLI ticker
		// stops cleanly when the track ends (e.g. screen-share stop).
		trackCtx, trackCancel := context.WithCancel(p.ctx)

		// Read incoming RTP packets and write them to the local track
		go func() {
			defer func() {
				trackCancel() // signal PLI ticker to stop when RTP ends
				p.mu.Lock()
				delete(p.publishedTracks, trackKey)
				p.mu.Unlock()
				if p.Room != nil {
					p.Room.UndistributeTrack(p.ID, trackKey)
				}
			}()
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

		// Fix #9: PLI ticker stops when the track ends (via trackCtx)
		if remoteTrack.Kind() == webrtc.RTPCodecTypeVideo {
			go func() {
				ticker := time.NewTicker(3 * time.Second)
				defer ticker.Stop()
				for {
					select {
					case <-trackCtx.Done():
						return // Track ended — stop sending PLI
					case <-ticker.C:
						if p.PC.ConnectionState() == webrtc.PeerConnectionStateClosed {
							return
						}
						_ = p.PC.WriteRTCP([]rtcp.Packet{
							&rtcp.PictureLossIndication{MediaSSRC: uint32(remoteTrack.SSRC())},
						})
					}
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

	// RTCP feedback listener: forward PLI/FIR requests from subscriber to publisher. Gap #4.
	go func() {
		buf := make([]byte, 1500)
		for {
			n, _, readErr := sender.Read(buf)
			if readErr != nil {
				return
			}
			pkts, err := rtcp.Unmarshal(buf[:n])
			if err != nil {
				continue
			}
			for _, pkt := range pkts {
				switch rtcpPkt := pkt.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					if p.Room != nil {
						p.Room.RequestKeyframe(track.ID())
					}
				case *rtcp.ReceiverReport:
					// Dynamic congestion detection: log high packet loss and request keyframe if needed
					for _, report := range rtcpPkt.Reports {
						if report.FractionLost > 25 { // >10% packet loss
							log.Printf("[SFU Congestion] Subscriber peer %s experiencing high packet loss: %d/256", p.ID, report.FractionLost)
						}
					}
				}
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

// SetHandshakeComplete marks the peer as ready for subsequent renegotiation offers.
func (p *Peer) SetHandshakeComplete() {
	p.renegMu.Lock()
	defer p.renegMu.Unlock()
	p.HandshakeComplete = true
}

// IsHandshakeComplete returns true if initial offer/answer cycle is done.
func (p *Peer) IsHandshakeComplete() bool {
	p.renegMu.Lock()
	defer p.renegMu.Unlock()
	return p.HandshakeComplete
}

// NeedsRenegotiation returns true if renegotiation was deferred.
func (p *Peer) NeedsRenegotiation() bool {
	p.renegMu.Lock()
	defer p.renegMu.Unlock()
	return p.needsRenegotiation
}

// Renegotiate triggers an offer creation if the peer connection is stable.
// If the connection is currently busy (e.g. waiting for answer or rolling back),
// it flags needsRenegotiation so it will run immediately when the answer arrives.
func (p *Peer) Renegotiate() {
	p.renegMu.Lock()
	defer p.renegMu.Unlock()

	if p.PC == nil || p.PC.ConnectionState() == webrtc.PeerConnectionStateClosed {
		return
	}

	// Do not send renegotiation offers until the client has completed its initial handshake
	if !p.HandshakeComplete {
		p.needsRenegotiation = true
		return
	}

	if p.PC.SignalingState() != webrtc.SignalingStateStable {
		p.needsRenegotiation = true
		return
	}

	p.needsRenegotiation = false

	if p.OnNegotiationNeeded == nil {
		return
	}

	offer, err := p.PC.CreateOffer(nil)
	if err != nil {
		log.Printf("[SFU] Peer %s CreateOffer error: %v", p.ID, err)
		return
	}

	if err := p.PC.SetLocalDescription(offer); err != nil {
		log.Printf("[SFU] Peer %s SetLocalDescription error: %v", p.ID, err)
		return
	}

	p.OnNegotiationNeeded(offer)
}

// Close closes the peer connection and cancels all goroutines. Fix #9.
func (p *Peer) Close() {
	p.cancel() // Stop all goroutines using p.ctx

	p.mu.Lock()
	defer p.mu.Unlock()

	p.publishedTracks = make(map[string]*webrtc.TrackLocalStaticRTP)
	p.senders = make(map[string]*webrtc.RTPSender)
	if p.PC != nil {
		_ = p.PC.Close()
	}
}
