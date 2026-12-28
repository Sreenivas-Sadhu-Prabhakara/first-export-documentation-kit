package exportkit

import (
	"fmt"
	"strings"
)

// The drafts. Four documents, all computed from the one shipment record, which
// is the whole point: a quantity, a weight or a total cannot differ between
// the invoice and the packing list, because there is only one of each number.
//
// Two of the four are documents you issue — the commercial invoice and the
// packing list — and the tool prints them ready to use. The other two are not
// documents at all: the certificate-of-origin request is the set of answers the
// issuing body's form asks for, and the declaration sheet is the set of
// particulars your customs broker will ask you for. Neither is a form you can
// file. Gathering the answers before you are asked is the work; the tool does
// that part and says plainly that the filing is somebody else's.

// Pair is one labelled field on a document.
type Pair struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
}

// Block is a group of fields with a heading, as a document lays them out.
type Block struct {
	Heading string `json:"heading"`
	Pairs   []Pair `json:"pairs"`
}

// Column is one column of a table, and whether it is a figure.
type Column struct {
	Label   string `json:"label"`
	Numeric bool   `json:"numeric"`
}

// Table is a table on a document, with an optional totals row.
type Table struct {
	Heading string     `json:"heading"`
	Columns []Column   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Totals  []string   `json:"totals,omitempty"`
}

// Draft is one generated document.
type Draft struct {
	Code     string `json:"code"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	// Issue is true for a document you print and use, false for a data sheet
	// that is an input to somebody else's form.
	Issue        bool     `json:"issue"`
	Stamp        string   `json:"stamp"` // "DRAFT" while any check is a problem
	Problems     []string `json:"problems"`
	Blocks       []Block  `json:"blocks"`
	Tables       []Table  `json:"tables"`
	Declarations []string `json:"declarations"`
	Notes        []string `json:"notes"`
}

// BuildDrafts produces every document for a shipment. Where a check found a
// problem, every draft is stamped DRAFT and carries the problems on its face,
// so a half-finished document cannot be printed and sent by mistake.
func BuildDrafts(s Shipment, exporter Party, regs Registrations, p Params, checks []Check) []Draft {
	p.Normalise()
	s = s.WithRegistrations(regs)

	stamp, problems := "", []string{}
	for _, c := range checks {
		if c.Severity == Problem {
			problems = append(problems, c.Where+": "+c.Message)
		}
	}
	if len(problems) > 0 {
		stamp = "DRAFT"
	}

	drafts := []Draft{
		commercialInvoice(s, exporter, regs),
		packingList(s, exporter),
		originRequest(s, exporter, regs),
		declarationSheet(s, exporter, regs, p),
	}
	for i := range drafts {
		drafts[i].Stamp = stamp
		drafts[i].Problems = problems
	}
	return drafts
}

// ---------- shared pieces ----------

// exporterBlock is the exporter's own side, printed on everything.
func exporterBlock(exporter Party, regs Registrations, market Market) Block {
	pairs := []Pair{{Label: "Exporter", Value: orDash(exporter.Block())}}
	if market == India {
		pairs = append(pairs,
			Pair{Label: "IEC", Value: orDash(regs.IEC)},
			Pair{Label: "GSTIN", Value: orDash(regs.GSTIN)},
		)
		if regs.ADCode != "" {
			pairs = append(pairs, Pair{Label: "AD code", Value: regs.ADCode})
		}
		if regs.RCMCNumber != "" {
			pairs = append(pairs, Pair{Label: "RCMC", Value: strings.TrimSpace(regs.RCMCNumber + " " + regs.RCMCCouncil)})
		}
		if regs.UdyamNumber != "" {
			pairs = append(pairs, Pair{Label: "Udyam registration", Value: regs.UdyamNumber})
		}
	} else {
		pairs = append(pairs, Pair{Label: "TIN", Value: orDash(regs.TIN)})
		if regs.CPRSRef != "" {
			pairs = append(pairs, Pair{Label: "Bureau of Customs client profile", Value: regs.CPRSRef})
		}
		if regs.PEZARef != "" {
			pairs = append(pairs, Pair{Label: "PEZA registration", Value: regs.PEZARef})
		}
		if regs.BusinessName != "" {
			pairs = append(pairs, Pair{Label: "Registered business name", Value: regs.BusinessName})
		}
	}
	return Block{Heading: "Exporter", Pairs: pairs}
}

// referenceBlock is the set of numbers every document on the shipment quotes.
func referenceBlock(s Shipment) Block {
	pairs := []Pair{
		{Label: "Invoice number", Value: orDash(s.InvoiceNo)},
		{Label: "Invoice date", Value: orDash(s.InvoiceDate.Long())},
	}
	if s.OrderRef != "" || !s.OrderDate.Zero() {
		pairs = append(pairs, Pair{Label: "Buyer's order", Value: strings.TrimSpace(s.OrderRef + " " + s.OrderDate.Long())})
	}
	if s.LCNumber != "" {
		value := s.LCNumber
		if !s.LCDate.Zero() {
			value += " dated " + s.LCDate.Long()
		}
		if !s.LCExpiry.Zero() {
			value += ", expiring " + s.LCExpiry.Long()
		}
		pairs = append(pairs, Pair{Label: "Documentary credit", Value: value})
	}
	return Block{Heading: "References", Pairs: pairs}
}

// transportBlock is how the goods travel, as the documents state it.
func transportBlock(s Shipment) Block {
	pairs := []Pair{{Label: "Mode of transport", Value: s.Mode.Label()}}
	if s.PlaceOfReceipt != "" {
		pairs = append(pairs, Pair{Label: "Place of receipt by carrier", Value: s.PlaceOfReceipt})
	}
	pairs = append(pairs,
		Pair{Label: loadingLabel(s.Mode), Value: orDash(s.PortOfLoading)},
		Pair{Label: dischargeLabel(s.Mode), Value: orDash(s.PortOfDischarge)},
	)
	if s.FinalDestination != "" {
		pairs = append(pairs, Pair{Label: "Final destination", Value: s.FinalDestination})
	}
	pairs = append(pairs, Pair{Label: "Country of final destination", Value: orDash(s.Destination())})
	if s.CarrierRef != "" {
		pairs = append(pairs, Pair{Label: carrierLabel(s.Mode), Value: s.CarrierRef})
	}
	if !s.ShipBy.Zero() {
		pairs = append(pairs, Pair{Label: "Shipment on or before", Value: s.ShipBy.Long()})
	}
	return Block{Heading: "Transport", Pairs: pairs}
}

func loadingLabel(m Mode) string {
	switch m {
	case ByAir:
		return "Airport of departure"
	case ByCourier, ByPost:
		return "Despatched from"
	}
	return "Port of loading"
}

func dischargeLabel(m Mode) string {
	switch m {
	case ByAir:
		return "Airport of destination"
	case ByCourier, ByPost:
		return "Delivered to"
	}
	return "Port of discharge"
}

func carrierLabel(m Mode) string {
	switch m {
	case ByAir:
		return "Flight"
	case ByCourier:
		return "Consignment number"
	case ByPost:
		return "Postal receipt"
	}
	return "Vessel and voyage"
}

// termsBlock is the commercial terms.
func termsBlock(s Shipment) Block {
	term := s.Term()
	delivery := term.Code
	if s.IncotermPlace != "" {
		delivery += " " + s.IncotermPlace
	}
	payment := s.PaymentTerm.Label()
	if s.PaymentDays > 0 && (s.PaymentTerm == DocsAgainstAcc || s.PaymentTerm == OpenAccount) {
		payment += fmt.Sprintf(", %d days", s.PaymentDays)
	}
	return Block{Heading: "Terms", Pairs: []Pair{
		{Label: "Delivery term", Value: delivery, Hint: term.Name + " — " + term.PlacePrompt},
		{Label: "Terms of payment", Value: payment},
		{Label: "Currency", Value: s.Cur().Code + " — " + s.Cur().Major},
		{Label: "Country of origin of goods", Value: orDash(s.Origin.Country)},
	}}
}

// bankBlock tells the buyer where to send the money.
func bankBlock(regs Registrations) Block {
	pairs := []Pair{{Label: "Beneficiary bank", Value: orDash(regs.BankName)}}
	if regs.BankAddress != "" {
		pairs = append(pairs, Pair{Label: "Bank address", Value: regs.BankAddress})
	}
	pairs = append(pairs, Pair{Label: "Account number", Value: orDash(regs.BankAccount)},
		Pair{Label: "SWIFT / BIC", Value: orDash(regs.BankSwift)})
	if regs.BankIFSC != "" {
		pairs = append(pairs, Pair{Label: "IFSC", Value: regs.BankIFSC})
	}
	return Block{Heading: "Remittance", Pairs: pairs}
}

// ---------- the commercial invoice ----------

func commercialInvoice(s Shipment, exporter Party, regs Registrations) Draft {
	cur := s.Cur()
	d := Draft{
		Code:     "commercial-invoice",
		Title:    "Commercial invoice",
		Subtitle: "Issued by you. Print it on your letterhead, sign it, and send a copy with the goods.",
		Issue:    true,
	}
	if s.Attributes.Sample {
		d.Title = "Commercial invoice — sample shipment"
	}

	d.Blocks = []Block{
		exporterBlock(exporter, regs, s.Market),
		referenceBlock(s),
		{Heading: "Buyer", Pairs: []Pair{{Label: "Invoice to", Value: orDash(s.Buyer.Block())}}},
		{Heading: "Consignee", Pairs: []Pair{
			{Label: "Consigned to", Value: orDash(s.ConsigneeOrBuyer().Block()),
				Hint: consigneeHint(s)},
			{Label: "Notify party", Value: orDash(s.NotifyTo.Block())},
		}},
		transportBlock(s),
		termsBlock(s),
	}
	if s.PaymentTerm != AdvancePayment {
		d.Blocks = append(d.Blocks, bankBlock(regs))
	}

	table := Table{
		Heading: "Goods",
		Columns: []Column{
			{Label: "No."}, {Label: "Description"}, {Label: "HS code"},
			{Label: "Quantity", Numeric: true}, {Label: "Unit"},
			{Label: "Rate " + cur.Code, Numeric: true}, {Label: "Amount " + cur.Code, Numeric: true},
		},
	}
	for _, line := range s.Lines {
		description := line.Description
		if line.Material != "" {
			description += " (" + line.Material + ")"
		}
		table.Rows = append(table.Rows, []string{
			itoa(line.No),
			description,
			orDash(line.HSCode),
			FormatDecimal(line.Quantity, QtyPlaces, false),
			orDash(line.Unit),
			FormatDecimal(line.UnitPrice, cur.Exp, cur.Indian()),
			FormatDecimal(line.Amount(), cur.Exp, cur.Indian()),
		})
	}
	table.Totals = []string{"", "Value of goods", "", "", "", "", FormatDecimal(s.GoodsValue(), cur.Exp, cur.Indian())}
	d.Tables = append(d.Tables, table)

	// The build-up from the goods to what the buyer is asked to pay. Each
	// charge is shown with the term that puts it there, because an exporter
	// who cannot say why freight is on their invoice will be asked.
	build := Table{
		Heading: "How the invoice value is arrived at",
		Columns: []Column{{Label: "Element"}, {Label: "Under " + s.Term().Code}, {Label: cur.Code, Numeric: true}},
	}
	build.Rows = append(build.Rows, []string{"Value of goods, ex works", "always", FormatDecimal(s.GoodsValue(), cur.Exp, cur.Indian())})
	if s.Charges.Discount > 0 {
		build.Rows = append(build.Rows, []string{"Less discount", "agreed with the buyer", "-" + FormatDecimal(s.Charges.Discount, cur.Exp, cur.Indian())})
	}
	if s.Charges.Other > 0 {
		build.Rows = append(build.Rows, []string{orDash(s.Charges.OtherWhat), "as agreed", FormatDecimal(s.Charges.Other, cur.Exp, cur.Indian())})
	}
	if s.Term().SellerPaysFreight() {
		build.Rows = append(build.Rows, []string{"Freight to " + orDash(s.IncotermPlace), "the seller's cost under " + s.Term().Code, FormatDecimal(s.Charges.Freight, cur.Exp, cur.Indian())})
	}
	if s.Term().SellerInsures() {
		build.Rows = append(build.Rows, []string{"Insurance", "the seller's obligation under " + s.Term().Code, FormatDecimal(s.Charges.Insurance, cur.Exp, cur.Indian())})
	}
	build.Totals = []string{"Total " + s.Term().Code + " " + s.IncotermPlace, "", FormatDecimal(s.InvoiceTotal(), cur.Exp, cur.Indian())}
	d.Tables = append(d.Tables, build)

	d.Blocks = append(d.Blocks, Block{Heading: "Totals", Pairs: []Pair{
		{Label: "Total invoice value", Value: cur.Amount(s.InvoiceTotal())},
		{Label: "In words", Value: AmountWords(s.InvoiceTotal(), cur)},
		{Label: "Value at the point of export (" + cur.Code + ")", Value: cur.Amount(s.FOBValue()),
			Hint: "the invoice value less the onward freight and insurance you added; this is the figure the export declaration asks for"},
		{Label: "Total packages", Value: fmt.Sprintf("%d cartons", s.TotalCartons())},
		{Label: "Net weight", Value: kg(s.TotalNetGrams())},
		{Label: "Gross weight", Value: kg(s.TotalGrossGrams())},
	}})

	if s.MarksAndNumbers != "" {
		d.Blocks = append(d.Blocks, Block{Heading: "Marks and numbers", Pairs: []Pair{{Label: "Shipping marks", Value: s.MarksAndNumbers}}})
	}

	// Declarations. The GST endorsement is the one piece of prescribed wording
	// in this tool, and it is prescribed by rule 46 of the CGST Rules, 2017.
	if s.Market == India && strings.TrimSpace(regs.GSTIN) != "" {
		if regs.UnderLUT {
			d.Declarations = append(d.Declarations,
				"SUPPLY MEANT FOR EXPORT UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX")
		} else {
			d.Declarations = append(d.Declarations,
				"SUPPLY MEANT FOR EXPORT ON PAYMENT OF INTEGRATED TAX")
		}
	}
	if s.Origin.Country != "" {
		d.Declarations = append(d.Declarations, "We declare that the goods are of "+s.Origin.Country+" origin.")
	}
	d.Declarations = append(d.Declarations,
		"We declare that this invoice shows the actual price of the goods described, that the particulars are true and correct, and that there is no other invoice for this shipment.")
	if s.Attributes.Sample {
		d.Declarations = append(d.Declarations,
			"SAMPLE — NO COMMERCIAL VALUE. The value stated is declared for customs purposes only.")
	}
	if s.Attributes.Handloom {
		d.Declarations = append(d.Declarations, "The goods are handmade. (State this only if you can stand behind it.)")
	}

	d.Notes = append(d.Notes,
		"Sign it and stamp it. An unsigned invoice is refused under most documentary credits and by some customs authorities.",
		"Where a documentary credit is involved, the description of the goods on the invoice has to correspond with the description in the credit. Not mean the same — correspond. Copy the credit's wording.")
	if s.Market == India && strings.TrimSpace(regs.GSTIN) == "" {
		d.Notes = append(d.Notes, "No GSTIN was entered, so no GST endorsement is printed. If you are registered under GST, enter the GSTIN: the endorsement is prescribed by rule 46 of the CGST Rules, 2017 and the refund runs off it.")
	}
	if s.Market == Philippines {
		d.Notes = append(d.Notes, "The Bureau of Internal Revenue requires sales to be invoiced on your registered invoices. Transcribe this onto your registered invoice rather than sending this sheet as the invoice itself — "+CheckRules+".")
	}
	return d
}

func consigneeHint(s Shipment) string {
	if s.Consignee.Blank() {
		return "the buyer, since no separate consignee was given"
	}
	if s.PaymentTerm.BankExamines() {
		return "under a credit or a collection, who the goods are consigned to decides who can collect them — follow the credit, not habit"
	}
	return ""
}

// ---------- the packing list ----------

func packingList(s Shipment, exporter Party) Draft {
	d := Draft{
		Code:     "packing-list",
		Title:    "Packing list",
		Subtitle: "Issued by you. One copy with the goods, one in a carton-marked envelope, one with the bank documents.",
		Issue:    true,
		Blocks: []Block{
			{Heading: "Exporter", Pairs: []Pair{{Label: "Exporter", Value: orDash(exporter.Block())}}},
			referenceBlock(s),
			{Heading: "Consignee", Pairs: []Pair{{Label: "Consigned to", Value: orDash(s.ConsigneeOrBuyer().Block())}}},
			transportBlock(s),
		},
	}

	table := Table{
		Heading: "Cartons",
		Columns: []Column{
			{Label: "Carton numbers"}, {Label: "Cartons", Numeric: true}, {Label: "Line"},
			{Label: "Description"}, {Label: "Per carton", Numeric: true}, {Label: "Quantity", Numeric: true},
			{Label: "Net kg", Numeric: true}, {Label: "Gross kg", Numeric: true},
			{Label: "Size cm"}, {Label: "CBM", Numeric: true},
		},
	}
	for _, pkg := range s.Packages {
		description := "—"
		if line, ok := s.Line(pkg.LineNo); ok {
			description = line.Description
		}
		table.Rows = append(table.Rows, []string{
			pkg.Label(),
			itoa(pkg.Count()),
			itoa(pkg.LineNo),
			description,
			FormatDecimal(pkg.QtyEach, QtyPlaces, false),
			FormatDecimal(pkg.TotalQty(), QtyPlaces, false),
			kgPlain(pkg.TotalNetGrams()),
			kgPlain(pkg.TotalGrossGrams()),
			sizeCM(pkg),
			cbm(pkg.TotalVolumeCubicMM()),
		})
	}
	table.Totals = []string{
		"Total", itoa(s.TotalCartons()), "", "", "", "",
		kgPlain(s.TotalNetGrams()), kgPlain(s.TotalGrossGrams()), "", cbm(s.TotalVolumeCubicMM()),
	}
	d.Tables = append(d.Tables, table)

	// The reconciliation. It is on the face of the packing list on purpose: if
	// it does not balance, the person printing it sees why before anybody else
	// does.
	recon := Table{
		Heading: "Invoiced against packed",
		Columns: []Column{{Label: "Line"}, {Label: "Description"}, {Label: "Invoiced", Numeric: true}, {Label: "Packed", Numeric: true}, {Label: "Agrees"}},
	}
	for _, line := range s.Lines {
		packed := s.PackedQty(line.No)
		agrees := "yes"
		if packed != line.Quantity {
			agrees = "NO"
		}
		recon.Rows = append(recon.Rows, []string{
			itoa(line.No), line.Description,
			FormatDecimal(line.Quantity, QtyPlaces, false) + " " + line.Unit,
			FormatDecimal(packed, QtyPlaces, false) + " " + line.Unit,
			agrees,
		})
	}
	d.Tables = append(d.Tables, recon)

	d.Blocks = append(d.Blocks, Block{Heading: "Summary", Pairs: []Pair{
		{Label: "Total cartons", Value: itoa(s.TotalCartons())},
		{Label: "Total net weight", Value: kg(s.TotalNetGrams())},
		{Label: "Total gross weight", Value: kg(s.TotalGrossGrams())},
		{Label: "Total volume", Value: cbm(s.TotalVolumeCubicMM()) + " CBM"},
		{Label: "Shipping marks", Value: orDash(s.MarksAndNumbers),
			Hint: "the marks stencilled on the cartons; they go on the bill of lading too and they have to match"},
	}})

	d.Notes = append(d.Notes,
		"Mark every carton with the shipping marks and its own number out of the total — 1/12, 2/12 — so a short landing can be identified without opening anything.")
	if s.Attributes.WoodPackaging {
		d.Notes = append(d.Notes, "Solid wood packaging is marked on this shipment: the IPPC mark goes on the wood itself under ISPM 15, and a carton that is not marked can be refused on arrival.")
	}
	return d
}

// ---------- the certificate-of-origin request ----------

func originRequest(s Shipment, exporter Party, regs Registrations) Draft {
	kind := "non-preferential"
	if s.Origin.Preferential {
		kind = "preferential"
	}
	d := Draft{
		Code:     "origin-request",
		Title:    "Certificate of origin — application data sheet (" + kind + ")",
		Subtitle: "Not a certificate. These are the answers the issuing body's form asks for, gathered from what you have already typed. The certificate is issued by them, not by you.",
	}

	body := s.Origin.IssuingBody
	if body == "" {
		if s.Market == India {
			body = "an agency authorised to certify origin — for handicrafts, the Export Promotion Council for Handicrafts (EPCH); for handlooms, the Handloom Export Promotion Council (HEPC); or an authorised chamber of commerce. " + CheckRules + "."
		} else {
			body = "the body the destination or the agreement requires — a chamber of commerce for a non-preferential certificate, and for a preferential one the body named in the agreement. " + CheckRules + "."
		}
	}

	d.Blocks = []Block{
		{Heading: "Applying to", Pairs: []Pair{{Label: "Issuing body", Value: body}}},
		exporterBlock(exporter, regs, s.Market),
		{Heading: "Consignee", Pairs: []Pair{{Label: "Goods consigned to", Value: orDash(s.ConsigneeOrBuyer().Block())}}},
		{Heading: "Means of transport and route", Pairs: []Pair{
			{Label: "Departure", Value: orDash(s.PortOfLoading)},
			{Label: "Mode", Value: s.Mode.Label()},
			{Label: carrierLabel(s.Mode), Value: orDash(s.CarrierRef)},
			{Label: "Port of discharge", Value: orDash(s.PortOfDischarge)},
			{Label: "Country of destination", Value: orDash(s.Destination())},
		}},
		{Heading: "Origin", Pairs: []Pair{
			{Label: "Country of origin", Value: orDash(s.Origin.Country)},
			{Label: "Region, state or province", Value: orDash(s.Origin.Region)},
			{Label: "Trade agreement", Value: orDash(s.Origin.Agreement), Hint: originAgreementHint(s)},
			{Label: "Origin criterion claimed", Value: orDash(s.Origin.Criterion),
				Hint: "has to be stated in the agreement's own words; the issuing body will tell you which criterion your goods meet"},
		}},
		{Heading: "Invoice", Pairs: []Pair{
			{Label: "Invoice number and date", Value: strings.TrimSpace(orDash(s.InvoiceNo) + " / " + s.InvoiceDate.Long())},
			{Label: "Invoice value", Value: s.Cur().Amount(s.InvoiceTotal())},
		}},
	}

	table := Table{
		Heading: "Goods, as the form asks for them",
		Columns: []Column{
			{Label: "Item"}, {Label: "Marks and numbers"}, {Label: "Number and kind of packages"},
			{Label: "Description of goods"}, {Label: "HS code"},
			{Label: "Quantity", Numeric: true}, {Label: "Gross kg", Numeric: true},
		},
	}
	for _, line := range s.Lines {
		cartons, gross := 0, int64(0)
		for _, pkg := range s.Packages {
			if pkg.LineNo == line.No {
				cartons += pkg.Count()
				gross += pkg.TotalGrossGrams()
			}
		}
		description := line.Description
		if line.Material != "" {
			description += "; material: " + line.Material
		}
		if line.OriginState != "" {
			description += "; made in " + line.OriginState
		}
		table.Rows = append(table.Rows, []string{
			itoa(line.No),
			orDash(s.MarksAndNumbers),
			fmt.Sprintf("%d cartons", cartons),
			description,
			orDash(line.HSCode),
			FormatDecimal(line.Quantity, QtyPlaces, false) + " " + line.Unit,
			kgPlain(gross),
		})
	}
	d.Tables = append(d.Tables, table)

	d.Declarations = append(d.Declarations,
		"We declare that the particulars given are correct, that the goods described were produced in "+orDash(s.Origin.Country)+", and that they comply with the origin requirements applicable to them.")

	d.Notes = append(d.Notes,
		"Attach: the commercial invoice, the packing list, and whatever evidence of origin the issuing body asks for — purchase bills for the raw material, a manufacturing statement, or a declaration from the artisan or cooperative who made the goods.",
		"The fee, the turnaround and the number of copies are the issuing body's, and they differ between bodies — "+CheckRules+".")
	if s.Origin.Preferential {
		d.Notes = append(d.Notes,
			"A preferential certificate is only worth having if the claim holds. If the goods do not meet the agreement's origin criterion, the buyer's customs will recover the duty from the buyer, who will come back to you. Ask the issuing body to confirm the criterion before you promise the buyer a preference.")
	} else {
		d.Notes = append(d.Notes,
			"A non-preferential certificate states where the goods were made and claims no duty concession. Ask the buyer whether their customs actually needs one before you pay for it.")
	}
	if s.Market == India && strings.TrimSpace(regs.RCMCNumber) == "" {
		d.Notes = append(d.Notes, "No RCMC was entered. Where a certificate is to come from an export promotion council, membership of that council is usually how you get it — the RCMC & Export-Council Compass in this catalogue maps a product line to its council.")
	}
	return d
}

func originAgreementHint(s Shipment) string {
	if s.Origin.Preferential {
		return "the agreement under which the preference is claimed; the buyer knows which one applies on their side"
	}
	return "leave blank for a non-preferential certificate"
}

// ---------- the customs declaration data sheet ----------

func declarationSheet(s Shipment, exporter Party, regs Registrations, p Params) Draft {
	home := s.Home()
	cur := s.Cur()

	title := "Shipping bill — data sheet for your customs broker"
	subtitle := "Not a shipping bill. Your broker files it electronically with Customs; these are the particulars they will ask you for, and they are your declaration even though somebody else types them."
	if s.Market == Philippines {
		title = "Export declaration — data sheet for your broker or forwarder"
		subtitle = "Not an export declaration. It is lodged with the Bureau of Customs by your broker or forwarder; these are the particulars they will ask you for, and the declaration is yours."
	}
	switch {
	case s.Market == India && s.Mode == ByPost:
		title = "Postal bill of export — data sheet for the Foreign Post Office"
	case s.Market == India && s.Mode == ByCourier:
		title = "Courier shipping bill — data sheet for your courier"
		subtitle = "Not a shipping bill. The authorised courier files it in your name; what they file is your declaration, so check it before they do."
	}

	d := Draft{Code: "declaration-sheet", Title: title, Subtitle: subtitle}

	d.Blocks = []Block{
		exporterBlock(exporter, regs, s.Market),
		{Heading: "Buyer and consignee", Pairs: []Pair{
			{Label: "Buyer", Value: orDash(s.Buyer.Block())},
			{Label: "Consignee", Value: orDash(s.ConsigneeOrBuyer().Block())},
		}},
		referenceBlock(s),
		transportBlock(s),
		{Heading: "Value", Pairs: []Pair{
			{Label: "Delivery term", Value: s.Term().Code + " " + s.IncotermPlace},
			{Label: "Invoice currency", Value: cur.Code},
			{Label: "Total invoice value", Value: cur.Amount(s.InvoiceTotal())},
			{Label: "Freight", Value: chargeOrNil(s.Charges.Freight, cur, s.Term().SellerPaysFreight())},
			{Label: "Insurance", Value: chargeOrNil(s.Charges.Insurance, cur, s.Term().SellerInsures())},
			{Label: "Value at the point of export", Value: cur.Amount(s.FOBValue()),
				Hint: "the invoice value less the onward freight and insurance the delivery term made yours"},
			{Label: "Exchange rate", Value: rateOrDash(s.ExchangeRate, home, cur),
				Hint: "the rate the authority publishes for the period, not today's market rate — " + CheckRules},
			{Label: "Value in " + home.Code, Value: homeValue(s, home)},
			{Label: "Terms of payment", Value: s.PaymentTerm.Label()},
			{Label: "Period for realisation of the proceeds", Value: realisationLine(s, p)},
		}},
	}

	table := Table{
		Heading: "Items",
		Columns: []Column{
			{Label: "Item"}, {Label: "Description"}, {Label: hsLabel(s.Market)},
			{Label: "Quantity", Numeric: true}, {Label: "Unit"},
			{Label: "Rate " + cur.Code, Numeric: true}, {Label: "Value " + cur.Code, Numeric: true},
			{Label: "Net kg", Numeric: true}, {Label: "Made in"},
		},
	}
	for _, line := range s.Lines {
		var net int64
		for _, pkg := range s.Packages {
			if pkg.LineNo == line.No {
				net += pkg.TotalNetGrams()
			}
		}
		table.Rows = append(table.Rows, []string{
			itoa(line.No), line.Description, orDash(line.HSCode),
			FormatDecimal(line.Quantity, QtyPlaces, false), orDash(line.Unit),
			FormatDecimal(line.UnitPrice, cur.Exp, cur.Indian()),
			FormatDecimal(line.Amount(), cur.Exp, cur.Indian()),
			kgPlain(net), orDash(firstNonEmpty(line.OriginState, s.Origin.Region, s.Origin.Country)),
		})
	}
	table.Totals = []string{"", "", "", "", "", "Total", FormatDecimal(s.GoodsValue(), cur.Exp, cur.Indian()), kgPlain(s.TotalNetGrams()), ""}
	d.Tables = append(d.Tables, table)

	packing := Block{Heading: "Packing", Pairs: []Pair{
		{Label: "Number and kind of packages", Value: fmt.Sprintf("%d cartons", s.TotalCartons())},
		{Label: "Net weight", Value: kg(s.TotalNetGrams())},
		{Label: "Gross weight", Value: kg(s.TotalGrossGrams())},
		{Label: "Volume", Value: cbm(s.TotalVolumeCubicMM()) + " CBM"},
		{Label: "Shipping marks", Value: orDash(s.MarksAndNumbers)},
	}}
	d.Blocks = append(d.Blocks, packing)

	if s.Market == India {
		d.Blocks = append(d.Blocks, Block{Heading: "GST and schemes", Pairs: []Pair{
			{Label: "Export under", Value: lutLine(regs)},
			{Label: "Letter of Undertaking valid to", Value: orDash(p.LUTValidTo.Long()), Hint: CheckRules},
			{Label: "GSTIN", Value: orDash(regs.GSTIN)},
			{Label: "Scheme claimed", Value: "decide with your broker before the bill is filed",
				Hint: "duty drawback, RoDTEP, or none — it is declared on the shipping bill and cannot be added afterwards without an amendment. This tool holds no rate: " + CheckRules},
			{Label: "AD code of the bank, at this port", Value: orDash(regs.ADCode)},
			{Label: "Bank account for the proceeds", Value: orDash(regs.BankAccount)},
		}})
		d.Notes = append(d.Notes,
			RoDTEPValidity(s),
			"Check what your broker filed against this sheet before the goods are let out. A particular corrected after the bill is filed takes an amendment, and an amendment takes time and a fee.",
			"The shipping bill is what your GST refund, your scheme claim and your bank's reporting of the proceeds are all matched against. One wrong digit in the invoice number here will hold up all three.")
	} else {
		d.Blocks = append(d.Blocks, Block{Heading: "Philippine particulars", Pairs: []Pair{
			{Label: "Bureau of Customs client profile", Value: orDash(regs.CPRSRef)},
			{Label: "TIN", Value: orDash(regs.TIN)},
			{Label: "Ecozone locator", Value: yesNo(s.Attributes.EcozoneLocator)},
			{Label: "PEZA registration", Value: orDash(regs.PEZARef)},
			{Label: "Bank account for the proceeds", Value: orDash(regs.BankAccount)},
		}})
		d.Notes = append(d.Notes,
			"Check what your broker or forwarder lodged against this sheet. The declaration is in your name whoever typed it.",
			"Ask your bank, before the goods leave, how the proceeds are to be received and reported — "+CheckRules+".")
	}

	d.Notes = append(d.Notes,
		"Every figure here is computed from the invoice and the packing list, so it agrees with them. If the broker's screen shows something different, the difference is in what they typed.")
	return d
}

func hsLabel(m Market) string {
	if m == Philippines {
		return "AHTN / HS code"
	}
	return "ITC-HS code"
}

func lutLine(regs Registrations) string {
	if regs.UnderLUT {
		return "a Letter of Undertaking, without payment of integrated tax"
	}
	return "payment of integrated tax, with a refund claimed afterwards"
}

// RealisationMonths is the period that governs this shipment, picked by its
// date of shipment and its invoice currency, and whether it came from the 2026
// Regulations. A shipment with no date yet gets the 2026 figure.
func RealisationMonths(s Shipment, p Params) (months int, under2026 bool) {
	if !s.ShipBy.Zero() && s.ShipBy.Before(FEMA2026From) {
		return p.RealisationMonths, false
	}
	if s.Cur().Indian() {
		return p.RealisationMonths2026INR, true
	}
	return p.RealisationMonths2026, true
}

func realisationLine(s Shipment, p Params) string {
	if s.Market != India {
		return "as your bank requires — " + CheckRules
	}
	months, under2026 := RealisationMonths(s, p)
	// The due date sits right after the period it comes from, so it cannot be
	// read against the rupee period named later in the same line.
	due := ""
	if !s.ShipBy.Zero() {
		due = " (due by " + s.ShipBy.AddMonths(months).Long() + " on a shipment of " + s.ShipBy.Long() + ")"
	}
	var out string
	if under2026 {
		out = fmt.Sprintf("%d months from the date of shipment%s, under regulation 5 of the %s", months, due, FEMA2026Name)
		if s.Cur().Indian() {
			out += " — the period for an export invoiced in rupees"
		} else {
			out += fmt.Sprintf(" — %d months if the export is invoiced or settled in rupees", p.RealisationMonths2026INR)
		}
		if s.ShipBy.Zero() {
			out += "; for an export from " + FEMA2026From.Long()
		}
	} else {
		out = fmt.Sprintf("%d months from the date of export%s, as set in this tool for an export before %s (the %s, under which the period depended on the date of export) — confirm it with your bank", months, due, FEMA2026From.Long(), FEMA2015Name)
	}
	return out + ". " + CheckRules + " \u2014 the bank can extend the period, and the Reserve Bank has varied it before."
}

func chargeOrNil(amount int64, cur Currency, included bool) string {
	if !included {
		return "not in the invoice value under this term"
	}
	return cur.Amount(amount)
}

func rateOrDash(rate int64, home, cur Currency) string {
	if rate <= 0 {
		return "—"
	}
	return FormatDecimal(rate, RatePlaces, false) + " " + home.Code + " per " + cur.Code
}

func homeValue(s Shipment, home Currency) string {
	if s.ExchangeRate <= 0 {
		return "— (enter an exchange rate)"
	}
	return home.Amount(s.HomeFOBValue())
}

// ---------- small renderers ----------

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// kg renders grams as kilograms with three decimals, which is how a packing
// list states a weight.
func kg(grams int64) string { return kgPlain(grams) + " kg" }

func kgPlain(grams int64) string { return FormatDecimal(grams, 3, false) }

// cbm renders cubic millimetres as cubic metres with three decimals. A cubic
// metre is 10^9 cubic millimetres, so the figure is scaled down by 10^6 to
// leave three decimal places, rounded half away from zero.
func cbm(cubicMM int64) string {
	return FormatDecimal(mulDivRound(cubicMM, 1, 1_000_000), 3, false)
}

// sizeCM renders a carton's outside size in centimetres.
func sizeCM(p Package) string {
	if p.VolumeCubicMM() <= 0 {
		return "—"
	}
	return fmt.Sprintf("%s × %s × %s",
		FormatDecimal(p.LengthMM, 1, false), FormatDecimal(p.WidthMM, 1, false), FormatDecimal(p.HeightMM, 1, false))
}
