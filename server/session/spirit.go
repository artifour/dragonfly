package session

import (
	"slices"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// BroadcastSpiritChat доставляет реплику без обращения к миру получателя.
func BroadcastSpiritChat(message, muffled string) {
	sessions.mu.Lock()
	recipients := slices.Clone(sessions.s)
	sessions.mu.Unlock()

	for _, s := range recipients {
		if s.handleSpirit(s.ent) {
			s.SendMessage(message)
		} else {
			s.SendMessage(muffled)
		}
	}
}

func isSpirit(c Controllable) bool {
	spirit, ok := c.(interface{ Spirit() bool })
	return ok && spirit.Spirit()
}

// allowSpiritPacket оставляет движение, сетевое обслуживание, чат и ответы на формы.
func (s *Session) allowSpiritPacket(pk packet.Packet, tx *world.Tx, c Controllable) bool {
	switch p := pk.(type) {
	case *packet.ClientCacheBlobStatus, *packet.CommandRequest, *packet.ContainerClose,
		*packet.ModalFormResponse, *packet.PlayerAuthInput, *packet.RequestChunkRadius,
		*packet.Respawn, *packet.ServerBoundDiagnostics, *packet.ServerBoundLoadingScreen,
		*packet.SubChunkRequest, *packet.Text:
		return true
	case *packet.ItemStackRequest:
		handler := s.handlers[packet.IDItemStackRequest].(*ItemStackRequestHandler)
		for _, req := range p.Requests {
			handler.reject(req.RequestID, s, tx)
		}
	case *packet.InventoryTransaction:
		s.handlers[packet.IDInventoryTransaction].(*InventoryTransactionHandler).resendInventories(s)
	case *packet.MobEquipment, *packet.RequestAbility:
		s.ViewEntityItems(c)
		s.SendAbilities(c)
	}
	return false
}

// CloseDeathInterfaces закрывает контейнер и форму после перемещения временных предметов в дроп.
func (s *Session) CloseDeathInterfaces(tx *world.Tx) {
	if s == Nop {
		return
	}
	s.closeCurrentContainer(tx, false)
	s.invOpened = false
	forms := s.handlers[packet.IDModalFormResponse].(*ModalFormResponseHandler)
	forms.mu.Lock()
	clear(forms.forms)
	forms.mu.Unlock()
	s.CloseForm()
}

// SendSpiritGrayscale отправляет переопределения для всех биомов, включая границы смешивания.
func (s *Session) SendSpiritGrayscale(enabled bool) {
	if s == Nop {
		return
	}
	for _, biome := range world.Biomes() {
		for _, parameter := range []uint8{
			protocol.GraphicsOverrideParameterTypeHighlightsSaturation,
			protocol.GraphicsOverrideParameterTypeMidtonesSaturation,
			protocol.GraphicsOverrideParameterTypeShadowsSaturation,
		} {
			override := &packet.GraphicsOverrideParameter{
				BiomeIdentifier: "minecraft:" + biome.String(),
				ParameterType:   parameter,
				Reset:           !enabled,
			}
			if enabled {
				override.Vec3Value = protocol.Option(mgl32.Vec3{})
			}
			// Пакет получает только эта сессия, поэтому идентификатор игрока не требуется.
			s.writePacket(override)
		}
	}
}
