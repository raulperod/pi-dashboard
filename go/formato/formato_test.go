package formato

import (
	"encoding/json"
	"testing"
)

func TestPunto(t *testing.T) {
	const texto = `[1798000440,2.1,null,1332208,1401200,52.3]`
	var p Punto
	if err := json.Unmarshal([]byte(texto), &p); err != nil {
		t.Fatal(err)
	}
	if p.CPUMax != nil || *p.RAMKB != 1332208 {
		t.Errorf("%+v", p)
	}
	if b, err := json.Marshal(p); err != nil || string(b) != texto {
		t.Errorf("da %s, %v", b, err)
	}
	if json.Unmarshal([]byte(`[1,2]`), &p) == nil {
		t.Error("un punto incompleto debe dar error")
	}
}
