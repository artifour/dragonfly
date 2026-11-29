package world

import "github.com/go-gl/mathgl/mgl64"

// EntityParticle stores the source of a particle so nearby world effects can be handled independently.
type EntityParticle struct {
	Particle
	Source *EntityHandle
}

func (tx *Tx) AddEntityParticle(e Entity, pos mgl64.Vec3, particle Particle) {
	tx.AddParticle(pos, EntityParticle{
		Particle: particle,
		Source:   e.H(),
	})
}
