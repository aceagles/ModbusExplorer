package mbcore

// Kind is the Modbus object type a read covers. Copied from modbustui's
// config.go (workbench feat/map-verify) for the interim copy (ADR 0004).
type Kind int

const (
	KindHolding Kind = iota
	KindInput
	KindCoil
	KindDiscrete
)

// Long is the GUI's name for the kind, matching App.Read's inputType.
func (k Kind) Long() string {
	return [...]string{"Holding Register", "Input Register", "Coil", "Discrete Input"}[k]
}

// ReadFC is the function code a read of this kind uses.
func (k Kind) ReadFC() int {
	return [...]int{3, 4, 1, 2}[k]
}

// IsBit reports a coil or discrete input.
func (k Kind) IsBit() bool { return k == KindCoil || k == KindDiscrete }

// MaxQty is the protocol limit for one read of this kind.
func (k Kind) MaxQty() int {
	if k.IsBit() {
		return 2000
	}
	return 125
}
