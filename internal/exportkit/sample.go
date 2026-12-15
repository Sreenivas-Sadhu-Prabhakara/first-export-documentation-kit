package exportkit

import "time"

// A worked example, so that a first-time exporter opening the tool sees a
// filled-in shipment rather than an empty form and has something to take
// apart. It is loaded on request, never automatically, and it replaces
// nothing: it is added as a shipment with its own reference.
//
// The buyer, the exporter and the numbers are invented. They are plainly
// invented — nobody is going to mistake "Kalamkari Collective" for a real
// business — because a sample with plausible-looking registration numbers in
// it is a sample somebody will ship against.

// SampleExporter is the exporter side of the worked example.
func SampleExporter() (Party, Registrations) {
	return Party{
			Name:    "Kalamkari Collective (EXAMPLE — not a real business)",
			Address: "14 Weavers Lane, Pedana",
			City:    "Krishna District, Andhra Pradesh 521366",
			Country: "India",
			Contact: "+91 00000 00000 · orders@example.invalid",
		}, Registrations{
			IEC:         "AAAAA0000A",
			PAN:         "AAAAA0000A",
			GSTIN:       "37AAAAA0000A1Z5",
			ADCode:      "0000000-0000000",
			UnderLUT:    true,
			RCMCNumber:  "EXAMPLE/0000",
			RCMCCouncil: "Export Promotion Council for Handicrafts (EPCH)",
			BankName:    "Example Bank, Machilipatnam branch",
			BankAccount: "000000000000",
			BankSwift:   "EXAMINBBXXX",
			BankIFSC:    "EXAM0000001",
		}
}

// SampleShipment is a first craft export order: hand-block-printed cotton to a
// German buyer, sea freight, FOB, against a documentary credit — the shape of
// order that produces the most refused documents, because a bank is going to
// read every one of them.
func SampleShipment() Shipment {
	s := NewShipment(India)
	s.Ref = "EXAMPLE-001"
	s.Buyer = Party{
		Name:    "Nordwind Handel GmbH (EXAMPLE)",
		Address: "Beispielstraße 1",
		City:    "20095 Hamburg",
		Country: "Germany",
		TaxRef:  "DE000000000",
	}
	s.InvoiceNo = "KC/EXP/001"
	s.InvoiceDate = NewDate(2026, time.November, 18)
	s.OrderRef = "NWH-PO-4471"
	s.OrderDate = NewDate(2026, time.September, 30)
	s.LCNumber = "EXAMPLE-LC-77421"
	s.LCDate = NewDate(2026, time.October, 10)
	s.LCExpiry = NewDate(2026, time.December, 31)

	s.Mode = BySea
	s.IncotermCode = "FOB"
	s.IncotermPlace = "Chennai"
	s.PaymentTerm = CreditLC
	s.PortOfLoading = "Chennai (INMAA1)"
	s.PortOfDischarge = "Hamburg"
	s.DestinationCountry = "Germany"
	s.PlaceOfReceipt = "Pedana"
	s.CarrierRef = "to be advised by the line"
	s.ShipBy = NewDate(2026, time.December, 12)
	s.MarksAndNumbers = "NWH / HAMBURG / PO 4471 / C.NO 1-30 / MADE IN INDIA"

	s.Currency = "EUR"
	s.ExchangeRate = 920000 // 92.0000 INR per EUR — a figure to replace with the notified rate

	s.Lines = []Line{
		{No: 1, Description: "Hand-block-printed cotton bed cover, 90 x 108 inches", HSCode: "63041920",
			Quantity: 600_000, Unit: "PCS", UnitPrice: 1450, Material: "100% cotton, vegetable dyes", OriginState: "Andhra Pradesh"},
		{No: 2, Description: "Hand-block-printed cotton cushion cover, 16 x 16 inches", HSCode: "63049290",
			Quantity: 1200_000, Unit: "PCS", UnitPrice: 310, Material: "100% cotton, vegetable dyes", OriginState: "Andhra Pradesh"},
	}
	s.Packages = []Package{
		{FromCarton: 1, ToCarton: 20, LineNo: 1, QtyEach: 30_000, NetGrams: 13_500, GrossGrams: 14_800,
			LengthMM: 600, WidthMM: 400, HeightMM: 400, Marks: "BED COVERS"},
		{FromCarton: 21, ToCarton: 30, LineNo: 2, QtyEach: 120_000, NetGrams: 10_800, GrossGrams: 11_900,
			LengthMM: 600, WidthMM: 400, HeightMM: 350, Marks: "CUSHION COVERS"},
	}

	s.Origin = Origin{Country: "India", Region: "Andhra Pradesh", BuyerAsks: true}
	s.Attributes = Attributes{Handloom: true, PlantMaterial: false, WoodPackaging: false}
	s.BuyerRequires = []string{"Certificate of inspection by the buyer's nominated agency"}
	s.Notes = "Example shipment. Every number in it is invented; replace them before you use any of it."
	s.Normalise()
	return s
}

// SampleParams are the worked example's figures — the same defaults, with the
// Letter of Undertaking and the RCMC given dates so the validity checks have
// something to bite on.
func SampleParams() Params {
	p := DefaultParams()
	p.LUTValidTo = NewDate(2027, time.March, 31)
	p.RCMCValidTo = NewDate(2027, time.March, 31)
	p.IECUpdatedOn = NewDate(2026, time.May, 14)
	return p
}
