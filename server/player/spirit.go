package player

// Spirit reports whether the player is a spirit, a state that persists after health is restored.
func (p *Player) Spirit() bool {
	return p.spirit
}

// SetSpirit updates the spirit flag in the player data from the world transaction.
func (p *Player) SetSpirit(spirit bool) {
	p.spirit = spirit
}

// ReviveSpirit sets the player health before lifting the spirit restrictions.
func (p *Player) ReviveSpirit(health float64) {
	// Resume the regeneration cycle on the tick after a regular heal.
	p.hunger.foodTick = 2
	p.addHealth(health - p.Health())
	p.SetSpirit(false)
}

// SetSpiritGrayscale applies the effect only to the player's own client.
func (p *Player) SetSpiritGrayscale(enabled bool) {
	p.session().SendSpiritGrayscale(enabled)
}
