package model

import "strings"

var entityMapping = map[string]string{
	"CV. KITCHEN SEDAAP MANDIRI BANDUNG": "KSM",
	"CV. KITCHEN SEDAAP MANDIRI JAKARTA": "KSM",
	"CV. KITCHEN SEDAAP MANDIRI PUSAT":   "KSM",
	"CV. MAHESA RIZKI LUMINTU BANDUNG":   "MRL",
	"CV. MAHESA RIZKI LUMINTU JAKARTA":   "MRL",
	"CV. MAHESA RIZKI LUMINTU PUSAT":     "MRL",
	"CV. MAJU NIAGA JAYA BANDUNG":        "MNJ",
	"CV. MAJU NIAGA JAYA JAKARTA":        "MNJ",
	"CV. MAJU NIAGA JAYA PUSAT":          "MNJ",
	"CV. MEKAR JAYA ABADI PUSAT":         "MJA",
	"CV. MEKAR JAYA ABADI BANDUNG":       "MJA",
	"CV. MEKAR JAYA ABADI JAKARTA":       "MJA",
	"CV. SOSIS SEDAAP BERKAH BANDUNG":    "SSB",
	"CV. SOSIS SEDAAP BERKAH JAKARTA":    "SSB",
	"CV. SOSIS SEDAAP BERKAH PUSAT":      "SSB",
}

type Order struct {
	Entitas    string
	NoSO       string
	TglSO      string
	NamaOutlet string
	Produk     string
	PackPerCTN string
	QtyKirim   string
	QtyCTN     string
}

func (o Order) GetEntityCode() string {
	cleanName := strings.Join(strings.Fields(o.Entitas), " ")
	if code, ok := entityMapping[cleanName]; ok {
		return code
	}
	return o.Entitas
}
