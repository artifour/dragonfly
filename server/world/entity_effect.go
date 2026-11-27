package world

import "github.com/go-gl/mathgl/mgl64"

// EntitySound сохраняет источник звука для политики показа отдельных зрителей.
type EntitySound struct {
	Sound
	Source *EntityHandle
}

// EntityParticle сохраняет источник частицы без подавления соседних эффектов мира.
type EntityParticle struct {
	Particle
	Source *EntityHandle
}

func (tx *Tx) PlayEntitySound(e Entity, pos mgl64.Vec3, sound Sound) {
	tx.PlaySound(pos, EntitySound{
		Sound:  sound,
		Source: e.H(),
	})
}

func (tx *Tx) AddEntityParticle(e Entity, pos mgl64.Vec3, particle Particle) {
	tx.AddParticle(pos, EntityParticle{
		Particle: particle,
		Source:   e.H(),
	})
}
