package exportkit

import "time"

// Every period, deadline and fee this tool uses lives in this file and in the
// Params struct below, and every one of them is editable inside the tool and
// labelled "check current rules" where the user sees it.
//
// This is not decoration. A sister tool in this catalogue once hardcoded the
// period inside which export proceeds have to be realised; the period was
// later changed and the tool went on confidently producing a due date that no
// longer existed. Nothing here asserts a current figure. The shipped numbers
// are starting points so that an empty form is not useless, the label next to
// each one says to confirm it, and the arithmetic follows the user's figure
// the moment they set one.
//
// There is no fee table anywhere in this tool. A certificate-of-origin fee is
// set by the issuing chamber or council, a courier's documentation charge by
// the courier, a fumigation charge by the treatment provider. No national
// figure exists, so the tool asks instead of guessing.

// CheckRules is the exact label shown beside every figure in this file. It is
// one constant so it cannot be worded differently in one corner of the
// interface than in another.
const CheckRules = "check current rules"

// ---------- India: realisation of export proceeds, and RoDTEP ----------
//
// Every dated legal figure the tool prints lives here, with its source and the
// day it took effect. README.md carries the same rows with the source URLs.

// FEMA2026From is the day the Foreign Exchange Management (Export and Import
// of Goods and Services) Regulations, 2026 (FEMA 23(R)/2026-RB) replaced the
// 2015 Regulations. An export on or after this day is governed by the 2026
// Regulations, an earlier one by the 2015 Regulations as they then stood.
// Source: RBI notification FEMA 23(R)/2026-RB, regulation 5, as amended on 22
// September 2026 and 2 November 2026 (both effective 1 October 2026).
var FEMA2026From = NewDate(2026, time.October, 1)

// The two regulations, named once so the interface cannot word them two ways.
const (
	FEMA2026Name = "Foreign Exchange Management (Export and Import of Goods and Services) Regulations, 2026 (FEMA 23(R)/2026-RB)"
	FEMA2015Name = "Foreign Exchange Management (Export of Goods and Services) Regulations, 2015"
)

// Realisation periods under regulation 5 of the 2026 Regulations, from 1
// October 2026: nine months from shipment, twelve when the export is invoiced
// or settled in Indian rupees. The bank can extend either on request.
const (
	DefaultRealisationMonths2026    = 9
	DefaultRealisationMonths2026INR = 12
)

// RoDTEPLastLEO is the last Let Export Order date for which RoDTEP (and RoSCTL)
// was notified: DGFT Notification 41/2026-27 (Appendix 4R/4RE) extended the
// scheme to 31 December 2026, and CBIC Circular 55/2026-Customs of 10 December
// 2026 makes the Let Export Order date decide, not the filing or the sailing.
// No later extension had been found in a search on 29 December 2026.
var RoDTEPLastLEO = NewDate(2026, time.December, 31)

// Params are the figures the user can change. Every field is a period, a
// deadline or a lead time; the only amounts are ones the user types in.
type Params struct {
	// RealisationMonths is the realisation period for an export made BEFORE
	// 1 October 2026, under the 2015 Regulations as they stood on the date of
	// export. That period was varied more than once in 2025-26, so it is the
	// figure your bank confirms for your own shipment. Until 29 December 2026
	// this one setting applied to every shipment; a figure saved then is kept
	// and still applies, to the earlier exports it was set for.
	RealisationMonths int `json:"realisationMonths"`

	// RealisationMonths2026 and RealisationMonths2026INR are the periods for
	// an export on or after FEMA2026From: regulation 5 of the 2026
	// Regulations, nine months, or twelve when invoiced in rupees.
	RealisationMonths2026    int `json:"realisationMonths2026"`
	RealisationMonths2026INR int `json:"realisationMonths2026INR"`

	// LUTValidTo is the day the exporter's Letter of Undertaking in Form GST
	// RFD-11 runs to. An LUT is filed for a financial year, but the tool
	// asserts no end date of its own: the user types the date on the
	// acknowledgement they actually hold, and the invoice date is checked
	// against that.
	LUTValidTo Date `json:"lutValidTo"`

	// RCMCValidTo is the day the exporter's Registration-cum-Membership
	// Certificate runs to, as printed on the certificate.
	RCMCValidTo Date `json:"rcmcValidTo"`

	// IECUpdatedOn is the day the IEC was last updated. The DGFT requires an
	// IEC to be updated electronically every year, even when nothing has
	// changed, or it is deactivated. The window and the consequence are the
	// DGFT's to state; the tool records the date and the window below.
	IECUpdatedOn Date `json:"iecUpdatedOn"`

	// IECUpdateFromMonth and IECUpdateToMonth bound the annual IEC update
	// window, as month numbers. April to June is what the DGFT has used.
	IECUpdateFromMonth int `json:"iecUpdateFromMonth"`
	IECUpdateToMonth   int `json:"iecUpdateToMonth"`

	// LeadDays is how many days before the shipment each document has to be
	// started, keyed by requirement code. Every one of these is a convention
	// — no authority in either market publishes a service standard this tool
	// could quote — and the real answer depends on the office, the queue and
	// the month. The defaults exist only so the "start by" column is not
	// blank; override them with what your own offices take.
	LeadDays map[string]int `json:"leadDays"`

	// PresentationDays is how many days after the date of shipment a
	// documentary credit allows the documents to be presented to the bank.
	// The credit itself states this, and where it is silent the UCP 600
	// default of twenty-one calendar days applies, never later than the
	// expiry of the credit. Read your own credit.
	PresentationDays int `json:"presentationDays"`
}

// Default lead times, in days before the planned shipment date. Conventions,
// every one of them, and nothing more than a starting point.
const (
	DefaultRealisationMonths = 9
	DefaultPresentationDays  = 21
	DefaultIECFromMonth      = 4
	DefaultIECToMonth        = 6
)

// defaultLeadDays is the shipped lead time per document. A registration you do
// not yet hold is weeks, not days, which is why the registrations carry the
// long ones: a first-time exporter who discovers on the day of dispatch that
// they need an IEC has already missed the shipment.
var defaultLeadDays = map[string]int{
	"iec":              30,
	"ad-code":          14,
	"cprs":             14,
	"rcmc":             21,
	"lut":              14,
	"coo":              7,
	"coo-preferential": 10,
	"cites":            45,
	"phyto":            7,
	"fumigation":       5,
	"ispm15":           5,
	"inspection":       7,
	"insurance":        3,
	"denr":             21,
	"philfida":         21,
	"peza":             14,
}

// DefaultParams are the figures a fresh kit starts with.
func DefaultParams() Params {
	leads := make(map[string]int, len(defaultLeadDays))
	for code, days := range defaultLeadDays {
		leads[code] = days
	}
	return Params{
		RealisationMonths:        DefaultRealisationMonths,
		RealisationMonths2026:    DefaultRealisationMonths2026,
		RealisationMonths2026INR: DefaultRealisationMonths2026INR,
		IECUpdateFromMonth:       DefaultIECFromMonth,
		IECUpdateToMonth:         DefaultIECToMonth,
		LeadDays:                 leads,
		PresentationDays:         DefaultPresentationDays,
	}
}

// Normalise fills in anything missing and clamps anything absurd, so a
// hand-edited data file cannot produce a start date in the last decade.
func (p *Params) Normalise() {
	if p.RealisationMonths <= 0 || p.RealisationMonths > MaxMonths {
		p.RealisationMonths = DefaultRealisationMonths
	}
	if p.RealisationMonths2026 <= 0 || p.RealisationMonths2026 > MaxMonths {
		p.RealisationMonths2026 = DefaultRealisationMonths2026
	}
	if p.RealisationMonths2026INR <= 0 || p.RealisationMonths2026INR > MaxMonths {
		p.RealisationMonths2026INR = DefaultRealisationMonths2026INR
	}
	if p.PresentationDays < 0 || p.PresentationDays > MaxLeadDays {
		p.PresentationDays = DefaultPresentationDays
	}
	if p.IECUpdateFromMonth < 1 || p.IECUpdateFromMonth > 12 {
		p.IECUpdateFromMonth = DefaultIECFromMonth
	}
	if p.IECUpdateToMonth < 1 || p.IECUpdateToMonth > 12 {
		p.IECUpdateToMonth = DefaultIECToMonth
	}
	if p.LeadDays == nil {
		p.LeadDays = map[string]int{}
	}
	for code, days := range defaultLeadDays {
		if _, set := p.LeadDays[code]; !set {
			p.LeadDays[code] = days
		}
	}
	for code, days := range p.LeadDays {
		if days < 0 || days > MaxLeadDays {
			p.LeadDays[code] = defaultLeadDays[code]
		}
	}
}

// Lead is the lead time for a document code, falling back to the shipped
// default and then to a week.
func (p Params) Lead(code string) int {
	if days, ok := p.LeadDays[code]; ok {
		return days
	}
	if days, ok := defaultLeadDays[code]; ok {
		return days
	}
	return 7
}

// Sanity caps. They exist so a typo or a broken import cannot swallow the
// whole kit, not because any of them is a rule.
const (
	// MaxLeadDays caps a lead time at a year, already far beyond anything
	// plausible.
	MaxLeadDays = 365
	// MaxMonths caps a realisation period at ten years.
	MaxMonths = 120
	// MaxTextLen caps every free-text field, so a pasted document cannot
	// bloat the data file.
	MaxTextLen = 600
	// MaxLines caps the invoice lines on one shipment.
	MaxLines = 400
	// MaxPackages caps the carton runs on one shipment.
	MaxPackages = 2000
	// MaxShipments caps the kit. A small exporter has orders, not millions
	// of them.
	MaxShipments = 500
	// MaxQty caps a quantity at a billion units, scaled.
	MaxQty = 1_000_000_000 * 1000
	// MaxMinor caps an amount at a trillion minor units.
	MaxMinor = 1_000_000_000_000
)
