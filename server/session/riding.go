package session

import (
	"math"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl32"
	"github.com/go-gl/mathgl/mgl64"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// vehiclePrediction is accessed in the rider's world transaction.
type vehiclePrediction struct {
	vehicle  *world.EntityHandle
	tick     uint64
	position mgl64.Vec3
	pending  bool
}

func (s *Session) recordVehiclePrediction(vehicle *world.EntityHandle, input *packet.PlayerAuthInput) {
	id, ok := input.ClientPredictedVehicle.Value()
	if vehicle == nil || !input.InputData.Load(packet.InputFlagClientPredictedVehicle) ||
		!ok || id <= 0 || uint64(id) != s.handleRuntimeID(vehicle) || input.Tick == 0 {
		s.vehiclePrediction = vehiclePrediction{}
		return
	}

	previous := s.vehiclePrediction
	if previous.vehicle == vehicle && previous.tick >= input.Tick {
		return
	}

	position := vec32To64(input.Position)
	for _, axis := range position {
		if math.IsNaN(axis) || math.IsInf(axis, 0) {
			return
		}
	}
	s.vehiclePrediction = vehiclePrediction{
		vehicle:  vehicle,
		tick:     input.Tick,
		position: position,
		pending:  true,
	}
}

// CorrectVehiclePrediction corrects a client position that diverges from the server's vehicle position.
func (s *Session) CorrectVehiclePrediction(vehicle world.Entity, velocity mgl64.Vec3, onGround bool) {
	prediction := &s.vehiclePrediction
	if prediction.vehicle != vehicle.H() || !prediction.pending {
		return
	}
	prediction.pending = false

	pos := vehicle.Position().Add(entityOffset(vehicle))
	const tolerance = 0.2
	if pos.Sub(prediction.position).LenSqr() <= tolerance*tolerance {
		return
	}

	yaw, pitch := vehicle.Rotation().Elem()
	s.writePacket(&packet.CorrectPlayerMovePrediction{
		PredictionType: packet.PredictionTypeVehicle,
		Position:       vec64To32(pos),
		Delta:          vec64To32(velocity),
		Rotation:       mgl32.Vec2{float32(pitch), float32(yaw)},
		OnGround:       onGround,
		Tick:           prediction.tick,
	})
}

// ViewEntityRide updates the ride link once both entities are known to the session.
func (s *Session) ViewEntityRide(vehicle, rider *world.EntityHandle, mounted bool) {
	if !mounted && rider == s.ent {
		s.vehiclePrediction = vehiclePrediction{}
	}
	vehicleID, riderID, known := s.rideRuntimeIDs(vehicle, rider)
	if !known {
		return
	}

	link := protocol.EntityLink{
		RiddenEntityUniqueID: int64(vehicleID),
		RiderEntityUniqueID:  int64(riderID),
		Type:                 protocol.EntityLinkRemove,
		Immediate:            !mounted,
		RiderInitiated:       mounted && rider == s.ent,
	}
	if mounted {
		link.Type = protocol.EntityLinkRider
	}
	s.writePacket(&packet.SetActorLink{EntityLink: link})
}

func (s *Session) rideRuntimeIDs(vehicle, rider *world.EntityHandle) (uint64, uint64, bool) {
	if vehicle == nil || rider == nil || s.handleHidden(vehicle) || s.handleHidden(rider) {
		return 0, 0, false
	}
	s.entityMutex.RLock()
	vehicleID, vehicleKnown := s.entityRuntimeIDs[vehicle]
	riderID, riderKnown := s.entityRuntimeIDs[rider]
	_, riderShown := s.shownPlayers[rider]
	s.entityMutex.RUnlock()
	return vehicleID, riderID, vehicleKnown && riderKnown && (riderShown || rider == s.ent)
}

// Bedrock uses the seated player's eye position for the rider's network offset.
var seatedPlayerOffset = mgl64.Vec3{0, 1.22, 0}

// viewVehicleMovement sends the next vehicle position for client-side interpolation.
func (s *Session) viewVehicleMovement(vehicle world.Entity, rider *world.EntityHandle, pos mgl64.Vec3, rotation cube.Rotation, onGround bool) {
	if rider == s.ent && s.vehiclePrediction.vehicle == vehicle.H() {
		return
	}
	id := s.handleRuntimeID(vehicle.H())
	if id == 0 {
		return
	}

	pos = pos.Add(entityOffset(vehicle))
	yaw, pitch := rotation.Elem()
	s.writePacket(&packet.MoveActorDelta{
		EntityRuntimeID: id,
		PositionX:       protocol.Option(float32(pos.X())),
		PositionY:       protocol.Option(float32(pos.Y())),
		PositionZ:       protocol.Option(float32(pos.Z())),
		RotationX:       protocol.Option(float32(pitch)),
		RotationY:       protocol.Option(float32(yaw)),
		RotationYHead:   protocol.Option(float32(yaw)),
		OnGround:        onGround,
		Ticks:           1,
	})
}

func (s *Session) refreshRideLink(e world.Entity) {
	if vehicle, ok := e.(interface{ Rider() *world.EntityHandle }); ok {
		s.ViewEntityRide(e.H(), vehicle.Rider(), true)
	}
	if rider, ok := e.(interface{ Vehicle() *world.EntityHandle }); ok {
		s.ViewEntityRide(rider.Vehicle(), e.H(), true)
	}
}
