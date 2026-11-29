package player

// Spirit сообщает о состоянии персонажа, которое сохраняется после восстановления здоровья.
func (p *Player) Spirit() bool {
	return p.spirit
}

// SetSpirit меняет признак в данных игрока на владельце мира.
func (p *Player) SetSpirit(spirit bool) {
	p.spirit = spirit
}

// ReviveSpirit устанавливает здоровье до снятия ограничений духа.
func (p *Player) ReviveSpirit(health float64) {
	// Возобновляем цикл восстановления со следующего такта после обычного лечения.
	p.hunger.foodTick = 2
	p.addHealth(health - p.Health())
	p.SetSpirit(false)
}

// SetSpiritGrayscale применяет коррекцию только к клиенту этого персонажа.
func (p *Player) SetSpiritGrayscale(enabled bool) {
	p.session().SendSpiritGrayscale(enabled)
}
