package core

// Registros contiene los registros generales de 32 bits y el registro de
// estado del procesador. Por convencion ARM: R[13] es sp, R[14] es lr y
// R[15] es pc.
type Registros struct {
	R    [16]uint32
	CPSR uint32
}
