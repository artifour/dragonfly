package session

import (
	"slices"

	"github.com/df-mc/dragonfly/server/entity"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// handleHidden applies the server visibility policy before an entity is first shown.
// The connection policy must be safe for concurrent reads.
func (s *Session) handleHidden(handle *world.EntityHandle) bool {
	if handle == nil || handle == s.ent {
		return false
	}
	s.entityMutex.RLock()
	_, hidden := s.hiddenEntities[handle.UUID()]
	s.entityMutex.RUnlock()
	if hidden {
		return true
	}
	policy, ok := s.conn.(interface {
		EntityHidden(*world.EntityHandle, *world.EntityHandle) bool
	})
	return ok && policy.EntityHidden(s.ent, handle)
}

func (s *Session) handleSpirit(handle *world.EntityHandle) bool {
	policy, ok := s.conn.(interface {
		EntitySpirit(*world.EntityHandle) bool
	})
	return ok && policy.EntitySpirit(handle)
}

// RefreshSpiritObserver updates spirits in the observer's player list and loaded chunks.
func RefreshSpiritObserver(tx *world.Tx, observer world.Entity) {
	s, ok := sessions.Lookup(observer.H().UUID())
	if !ok || s.ent != observer.H() {
		return
	}

	sessions.mu.Lock()
	for _, other := range sessions.s {
		if other == s || !s.handleSpirit(other.ent) {
			continue
		}
		if s.handleHidden(other.ent) {
			s.removeListEntry(other.ent.UUID())
		} else {
			sessions.sendSessionTo(other, s)
		}
	}
	sessions.mu.Unlock()

	for e := range tx.Players() {
		if e.H() == observer.H() || !s.handleSpirit(e.H()) || !slices.Contains(tx.Viewers(e.Position()), world.Viewer(s)) {
			continue
		}
		if s.entityHidden(e) {
			s.HideEntity(e)
		} else {
			s.ViewEntity(e)
			s.ViewEntityState(e)
			s.ViewEntityItems(e)
			s.ViewEntityArmour(e)
		}
	}
}

func (s *Session) removeListEntry(id uuid.UUID) {
	s.writePacket(&packet.PlayerList{
		Entries: []protocol.PlayerListEntry{{
			ActionType: protocol.PlayerListActionRemove,
			UUID:       id,
		}},
	})
}

func (s *Session) identityHidden(id uuid.UUID) bool {
	if s.ent != nil && id == s.ent.UUID() {
		return false
	}
	s.entityMutex.RLock()
	var handles []*world.EntityHandle
	for handle := range s.entityRuntimeIDs {
		if handle.UUID() == id {
			handles = append(handles, handle)
		}
	}
	s.entityMutex.RUnlock()
	for _, handle := range handles {
		if s.handleHidden(handle) {
			return true
		}
	}
	return false
}

func (s *Session) runtimeHidden(id uint64) bool {
	s.entityMutex.RLock()
	handle := s.entities[id]
	s.entityMutex.RUnlock()
	return s.handleHidden(handle)
}

// MovementSpeedFactor applies the current movement policy without changing the base speed.
func (s *Session) MovementSpeedFactor(
	handle *world.EntityHandle,
	clientMultiplier float64,
	crouching bool,
	sprinting bool,
) float64 {
	if policy, ok := s.conn.(interface {
		MovementSpeedFactor(*world.EntityHandle, float64, bool, bool) float64
	}); ok {
		return policy.MovementSpeedFactor(handle, clientMultiplier, crouching, sprinting)
	}
	return 1
}

// RefreshEntityVisibility runs in the world transaction immediately after the policy changes.
// All sessions receive the player list update. Only viewers of the current chunk receive the entity.
func RefreshEntityVisibility(tx *world.Tx, e world.Entity) {
	sessions.mu.Lock()
	observers := slices.Clone(sessions.s)
	sessions.mu.Unlock()

	viewers := make(map[*Session]bool)
	for _, viewer := range tx.Viewers(e.Position()) {
		if observer, ok := viewer.(*Session); ok {
			viewers[observer] = true
		}
	}

	for _, observer := range observers {
		if observer.ent == e.H() {
			continue
		}
		if observer.entityHidden(e) {
			observer.HideEntity(e)
			if c, ok := e.(Controllable); ok {
				observer.removeListEntry(c.UUID())
			}
			continue
		}

		// The runtime ID may be missing if the player connected while hidden.
		if c, ok := e.(Controllable); ok {
			if source, connected := sessions.Lookup(c.UUID()); connected {
				observer.entityMutex.Lock()
				runtimeID, exists := observer.entityRuntimeIDs[e.H()]
				if !exists {
					observer.currentEntityRuntimeID++
					runtimeID = observer.currentEntityRuntimeID
					observer.entityRuntimeIDs[e.H()] = runtimeID
					observer.entities[runtimeID] = e.H()
				}
				observer.entityMutex.Unlock()
				observer.writePacket(&packet.PlayerList{
					Entries: []protocol.PlayerListEntry{{
						ActionType:     protocol.PlayerListActionAdd,
						UUID:           c.UUID(),
						EntityUniqueID: int64(runtimeID),
						Username:       c.Name(),
						XUID:           source.conn.IdentityData().XUID,
						PlayFabID:      source.conn.IdentityData().PlayFabID,
						BuildPlatform:  int32(protocol.DeviceUnknown),
						Skin:           skinToProtocol(c.Skin()),
					}},
				})
			}
		}
		if viewers[observer] {
			observer.ViewEntity(e)
			observer.ViewEntityState(e)
			observer.ViewEntityItems(e)
			observer.ViewEntityArmour(e)
		}
	}

	// Remove references that have already been sent in client metadata.
	for related := range tx.Entities() {
		var value any = related
		if ent, ok := related.(*entity.Ent); ok {
			value = ent.Behaviour()
		}
		owner, ok := value.(owned)
		if !ok || owner.Owner() != e.H() {
			continue
		}
		for _, viewer := range tx.Viewers(related.Position()) {
			if observer, ok := viewer.(*Session); ok {
				observer.ViewEntityState(related)
			}
		}
	}
}

// visibilityPacket filters the shared packet queue, including entity references in other packets.
// Removal packets are allowed so previously shown entities can disappear.
func (s *Session) visibilityPacket(pk packet.Packet) packet.Packet {
	var ids []uint64
	switch p := pk.(type) {
	case *packet.AddPlayer:
		if s.identityHidden(p.UUID) {
			return nil
		}
		ids = []uint64{p.EntityRuntimeID}
	case *packet.AddActor:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.AddItemActor:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.MoveActorAbsolute:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.MovePlayer:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.SetActorMotion:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.SetActorData:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.MobEquipment:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.MobArmourEquipment:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.Animate:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.ActorEvent:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.AnimateEntity:
		ids = p.EntityRuntimeIDs
	case *packet.Emote:
		ids = []uint64{p.EntityRuntimeID}
	case *packet.TakeItemActor:
		ids = []uint64{p.ItemEntityRuntimeID, p.TakerEntityRuntimeID}
	case *packet.UpdatePlayerGameType:
		ids = []uint64{uint64(p.PlayerUniqueID)}
	case *packet.PlayerSkin:
		if s.identityHidden(p.UUID) {
			return nil
		}
	case *packet.PlayerList:
		copy := *p
		copy.Entries = make([]protocol.PlayerListEntry, 0, len(p.Entries))
		for _, entry := range p.Entries {
			if entry.ActionType == protocol.PlayerListActionRemove || !s.identityHidden(entry.UUID) {
				copy.Entries = append(copy.Entries, entry)
			}
		}
		if len(copy.Entries) == 0 {
			return nil
		}
		return &copy
	}
	for _, id := range ids {
		if s.runtimeHidden(id) {
			return nil
		}
	}
	return pk
}
