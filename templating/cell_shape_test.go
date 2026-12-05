package templating

import "testing"

func TestCellShapeSize(t *testing.T) {
	tests := []struct {
		name         string
		col          TableColumn
		wCol, hRow   float64
		wantW, wantH float64
	}{
		{"auto mengikuti tinggi baris", TableColumn{}, 20, 10, 8, 8},
		{"auto dibatasi lebar sel", TableColumn{}, 6, 10, 4, 4},
		{"lebar saja jadi persegi", TableColumn{CellShapeWidth: 6}, 20, 10, 6, 6},
		{"tinggi saja jadi persegi", TableColumn{CellShapeHeight: 7}, 20, 10, 7, 7},
		{"kotak panjang manual", TableColumn{CellShapeWidth: 10, CellShapeHeight: 4}, 20, 10, 10, 4},
		{"manual di-clamp ke sel", TableColumn{CellShapeWidth: 200, CellShapeHeight: 200}, 20, 10, 18, 8},
	}

	for _, tt := range tests {
		gotW, gotH := cellShapeSize(tt.col, tt.wCol, tt.hRow, 1)
		if gotW != tt.wantW || gotH != tt.wantH {
			t.Errorf("%s: got %vx%v, want %vx%v", tt.name, gotW, gotH, tt.wantW, tt.wantH)
		}
	}
}
