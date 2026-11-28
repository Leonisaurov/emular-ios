package cpu
import "testing"
func TestTmpLdr(t *testing.T) {
 d:=(&Decodificador{}).Decodificar(0xE59D3008)
 t.Logf("op=%d rd=%d rn=%d off=%d valida=%v",d.Operacion,d.Rd,d.Rn,d.Desplazamiento,d.Valida)
}
