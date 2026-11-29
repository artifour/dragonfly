package player

import (
	"math"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// RideVehicle seats the player on a vehicle in the current world transaction.
func (p *Player) RideVehicle(vehicle world.Entity, seat, position mgl64.Vec3) {
	p.StopFlying()
	p.StopSneaking()
	p.StopSprinting()
	p.StopSwimming()
	p.StopGliding()
	p.vehicle, p.seat = vehicle.H(), seat
	p.setVehiclePosition(position)
	p.publishRide(vehicle, true)
}

func (p *Player) Vehicle() *world.EntityHandle { return p.vehicle }
func (p *Player) RidingSeat() mgl64.Vec3       { return p.seat }

// DetachVehicle clears the seat link and optionally moves the player to a dismount position.
func (p *Player) DetachVehicle(vehicle world.Entity, pos mgl64.Vec3, move bool) {
	if p.vehicle != vehicle.H() {
		return
	}
	p.vehicle, p.seat = nil, mgl64.Vec3{}
	p.publishRide(vehicle, false)
	if move {
		p.teleport(pos)
	}
	if h, ok := p.Handler().(interface{ HandleDismount(*Player) }); ok {
		h.HandleDismount(p)
	}
}

func (p *Player) publishRide(vehicle world.Entity, mounted bool) {
	p.updateState()
	for _, viewer := range p.tx.Viewers(vehicle.Position()) {
		if v, ok := viewer.(interface {
			ViewEntityRide(*world.EntityHandle, *world.EntityHandle, bool)
		}); ok {
			v.ViewEntityRide(vehicle.H(), p.H(), mounted)
		}
	}
}

func (p *Player) UpdateVehiclePosition(vehicle world.Entity, pos, velocity mgl64.Vec3, onGround bool) {
	previous := p.Position()
	p.setVehiclePosition(pos)
	if previous != pos {
		p.tx.UpdateEntityChunk(p)
	}
	p.session().CorrectVehiclePrediction(vehicle, velocity, onGround)
}

func (p *Player) setVehiclePosition(pos mgl64.Vec3) {
	p.data.Pos = pos
	p.data.Vel = mgl64.Vec3{}
	p.onGround = true
	p.ResetFallDistance()
}

// VehicleInput passes steering and view angles to the vehicle without applying the client position.
func (p *Player) VehicleInput(move mgl64.Vec2, view cube.Rotation, leave bool) bool {
	if p.vehicle == nil {
		return false
	}
	if leave {
		p.LeaveVehicle(true)
		return true
	}
	for _, v := range [...]float64{move[0], move[1], view[0], view[1]} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return true
		}
	}
	if vehicle, ok := p.vehicle.Entity(p.tx); ok {
		if v, ok := vehicle.(interface {
			Steer(*Player, mgl64.Vec2, cube.Rotation)
		}); ok {
			p.data.Rot = cube.Rotation{math.Mod(view[0], 360), min(90, max(-90, view[1]))}
			v.Steer(p, move, p.data.Rot)
		}
	}
	return true
}

func (p *Player) LeaveVehicle(move bool) {
	if p.vehicle == nil {
		return
	}
	if vehicle, ok := p.vehicle.Entity(p.tx); ok {
		if v, ok := vehicle.(interface{ Unseat(*Player, bool) }); ok {
			v.Unseat(p, move)
			return
		}
	}
	p.vehicle, p.seat = nil, mgl64.Vec3{}
}

func (p *Player) BeforeWorldRemove() {
	p.LeaveVehicle(false)
}
