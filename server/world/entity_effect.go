package world

import "github.com/go-gl/mathgl/mgl64"

// EntityParticle сохраняет источник частицы без подавления соседних эффектов мира.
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
