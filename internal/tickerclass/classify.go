package tickerclass

import "strings"

type Type int

const (
	Unknown Type = iota
	OperatingCompany
	ETFOrFund
)

func (t Type) String() string {
	switch t {
	case OperatingCompany:
		return "operating_company"
	case ETFOrFund:
		return "etf_or_fund"
	default:
		return "unknown"
	}
}

var knownETFs = map[string]bool{
	"QQQ": true, "VOO": true, "VTI": true, "SPY": true,
	"IWM": true, "DIA": true, "SOXX": true, "SMH": true,
	"XLK": true, "XLF": true, "XLE": true, "XLY": true,
	"XLP": true, "XLI": true, "XLV": true, "XLU": true,
	"XLB": true, "XLC": true, "GLD": true, "SLV": true,
	"TLT": true, "HYG": true, "LQD": true, "ARKK": true,
	"SCHD": true, "JEPI": true, "QQQM": true, "VUG": true,
	"VGT": true, "VYM": true, "VXUS": true, "BND": true,
	"AGG": true, "SPYG": true, "SPYV": true, "IVV": true,
	"VB": true, "VO": true, "VV": true,
	"VEA": true, "VNQ": true, "VCIT": true, "VCSH": true,
	"VT": true, "VWO": true, "BNDX": true, "EMB": true,
	"IEFA": true, "IJR": true, "IJS": true, "IJH": true,
	"MDY": true, "EFA": true, "EEM": true,
	"TLH": true, "MUB": true, "XBI": true, "IBB": true,
	"KRE": true, "KBE": true, "OIH": true, "XHB": true,
	"XME": true, "XOP": true, "XRT": true,
	"FXI": true, "EWZ": true, "EWJ": true, "GDX": true,
	"GDXJ": true, "NUGT": true, "DUST": true, "TQQQ": true,
	"SQQQ": true, "UVXY": true, "SVXY": true, "VXX": true,
}

var knownOperatingCompanies = map[string]bool{
	"SPCX": true,
}

func Classify(ticker string) Type {
	t := strings.ToUpper(strings.TrimSpace(ticker))
	if t == "" {
		return Unknown
	}
	if knownOperatingCompanies[t] {
		return OperatingCompany
	}
	if knownETFs[t] {
		return ETFOrFund
	}
	return OperatingCompany
}

func IsKnownETF(ticker string) bool {
	return Classify(ticker) == ETFOrFund
}
