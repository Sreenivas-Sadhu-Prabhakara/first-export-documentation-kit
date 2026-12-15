package exportkit

import (
	"fmt"
	"sort"
	"strings"
)

// The checks run before anything is printed. A first-time exporter's documents
// are refused for dull reasons — the packing list says 240 pieces and the
// invoice says 200, the carton numbers run 1 to 12 twice, freight has been
// added under FOB — and every one of those is arithmetic a tool can do. What
// the tool cannot check is whether the goods are what the invoice says they
// are, and it does not pretend to.

// Severity separates a document that will be refused from one that will raise
// a question.
type Severity string

const (
	// Problem: this will be refused, assessed differently, or held. The drafts
	// are stamped DRAFT while any problem stands.
	Problem Severity = "problem"
	// Caution: worth looking at before you print.
	Caution Severity = "caution"
)

// Check is one finding against the shipment.
type Check struct {
	Severity Severity `json:"severity"`
	Where    string   `json:"where"` // which document or which part it bites
	Message  string   `json:"message"`
}

// Checks runs every consistency check over the shipment. asOf is used only
// for validity dates; pass the zero date to skip those.
func Checks(s Shipment, regs Registrations, p Params, asOf Date) []Check {
	p.Normalise()
	var out []Check
	add := func(sev Severity, where, format string, args ...any) {
		out = append(out, Check{Severity: sev, Where: where, Message: fmt.Sprintf(format, args...)})
	}
	cur := s.Cur()

	// ---------- the invoice itself ----------

	if len(s.Lines) == 0 {
		add(Problem, "Commercial invoice", "There are no invoice lines. Add what you are selling before you print anything.")
	}
	if strings.TrimSpace(s.InvoiceNo) == "" {
		add(Problem, "Commercial invoice", "The invoice has no number. Every other document refers to it by number, and a credit is examined against it.")
	}
	if s.InvoiceDate.Zero() {
		add(Problem, "Commercial invoice", "The invoice has no date.")
	}
	if !s.InvoiceDate.Zero() && !s.OrderDate.Zero() && s.InvoiceDate.Before(s.OrderDate) {
		add(Problem, "Commercial invoice", "The invoice is dated %s, before the order of %s. One of the two dates is wrong.", s.InvoiceDate, s.OrderDate)
	}
	if s.Buyer.Blank() {
		add(Problem, "Commercial invoice", "There is no buyer. The invoice needs a name and an address to be made out to.")
	}
	if strings.TrimSpace(s.Destination()) == "" {
		add(Problem, "Commercial invoice", "No country of destination. It is on every document and it decides which of the buyer's import requirements apply.")
	}
	if strings.TrimSpace(s.IncotermPlace) == "" {
		add(Caution, "Commercial invoice", "The delivery term reads %s with no place named. %s means nothing on its own: it has to read \"%s, <%s>\".", s.Term().Code, s.Term().Code, s.Term().Code, s.Term().PlacePrompt)
	}
	if s.InvoiceTotal() <= 0 {
		add(Problem, "Commercial invoice", "The invoice total is nought. Customs on both sides needs a value, and a sample is declared at a realistic value, not at zero.")
	}
	if s.Charges.Discount > s.GoodsValue() {
		add(Problem, "Commercial invoice", "The discount is larger than the value of the goods.")
	}
	if s.Charges.Other > 0 && strings.TrimSpace(s.Charges.OtherWhat) == "" {
		add(Caution, "Commercial invoice", "There is an %s other charge with nothing saying what it is for. An unexplained charge on an invoice is a question from customs.", cur.Amount(s.Charges.Other))
	}

	for _, line := range s.Lines {
		at := fmt.Sprintf("Line %d", line.No)
		if strings.TrimSpace(line.Description) == "" {
			add(Problem, at, "No description. \"Handicrafts\" is not one either — customs classifies what it can read.")
		}
		if line.Quantity <= 0 {
			add(Problem, at, "The quantity is nought.")
		}
		if line.UnitPrice <= 0 && !s.Attributes.Sample {
			add(Problem, at, "The unit price is nought.")
		}
		if strings.TrimSpace(line.Unit) == "" {
			add(Caution, at, "No unit. A price of 12.00 is meaningless without saying twelve per what.")
		}
		switch n := len(line.HSCode); {
		case n == 0:
			add(Problem, at, "No HS code. The declaration cannot be filed without one and the buyer's duty rate is read off it.")
		case n < 6:
			add(Problem, at, "The HS code %q is %d digits. The first six are the international ones; a code shorter than that is not a classification.", line.HSCode, n)
		case n == 6:
			add(Caution, at, "The HS code %q is the six-digit international heading. The declaration asks for the full national code — eight digits in both markets — so ask your broker for the right line.", line.HSCode)
		case n > 10:
			add(Caution, at, "The HS code %q is %d digits, longer than any national code either market uses.", line.HSCode, n)
		}
		if s.Origin.Preferential && strings.TrimSpace(line.Material) == "" {
			add(Caution, at, "A preferential claim turns on what the goods are made of and where it came from. Record the material.")
		}
	}

	seen := map[string]int{}
	for _, line := range s.Lines {
		key := strings.ToLower(line.Description) + "|" + line.HSCode
		if seen[key] > 0 {
			add(Caution, fmt.Sprintf("Line %d", line.No), "The same description and HS code appear on line %d as well. Two lines the same confuse a packing list and a credit.", seen[key])
		}
		seen[key] = line.No
	}

	// ---------- the packing list against the invoice ----------

	out = append(out, packingChecks(s)...)

	// ---------- the delivery term against the charges ----------

	term := s.Term()
	if s.Charges.Freight > 0 && !term.SellerPaysFreight() {
		add(Problem, "Commercial invoice",
			"Freight of %s has been entered, but under %s the main carriage is the buyer's cost. It is not part of your invoice value, and including it inflates the value declared for export.",
			cur.Amount(s.Charges.Freight), term.Code)
	}
	if s.Charges.Freight <= 0 && term.SellerPaysFreight() {
		add(Problem, "Commercial invoice", "Under %s the freight is yours and belongs in the invoice value, but no freight has been entered.", term.Code)
	}
	if s.Charges.Insurance > 0 && !term.SellerInsures() {
		add(Caution, "Commercial invoice",
			"Insurance of %s has been entered, but under %s cover is not an obligation you owe the buyer. Insure your own risk by all means — just do not put the premium in the invoice value, because it will be declared as part of the export value.",
			cur.Amount(s.Charges.Insurance), term.Code)
	}
	if s.Charges.Insurance <= 0 && term.SellerInsures() {
		add(Problem, "Commercial invoice", "Under %s you owe the buyer insurance cover and the premium belongs in the invoice value, but no insurance has been entered.", term.Code)
	}
	if term.SeaOnly && (s.Mode == ByAir || s.Mode == ByCourier || s.Mode == ByPost) {
		add(Problem, "Commercial invoice",
			"%s is one of the four Incoterms written for sea and inland waterway carriage, and this shipment goes by %s. For a shipment that is not handed over at a ship's side, the equivalent term is the one intended for any mode — FCA, CPT or CIP.",
			term.Code, strings.ToLower(s.Mode.Label()))
	}
	if s.Mode == BySea && strings.TrimSpace(s.PortOfLoading) == "" {
		add(Caution, "Transport", "No port of loading. The bill of lading and the declaration both ask for it.")
	}

	// ---------- the money ----------

	if s.ExchangeRate <= 0 {
		add(Caution, "Customs declaration", "No exchange rate. The declaration states the value in %s as well as in %s, and the rate to use is the one the authority publishes for the period — %s.", s.Home().Code, cur.Code, CheckRules)
	}
	if cur.Code == s.Home().Code {
		add(Caution, "Commercial invoice", "The invoice is in %s, your own currency. Exporting in your own currency is allowed and sometimes sensible, but check it is what the buyer agreed and what the bank expects.", cur.Code)
	}

	// ---------- the exporter's own registrations ----------

	out = append(out, registrationChecks(s, regs, p, asOf)...)

	// ---------- origin ----------

	if s.Origin.Preferential {
		if strings.TrimSpace(s.Origin.Agreement) == "" {
			add(Problem, "Certificate of origin", "A preferential certificate is being claimed with no trade agreement named. The form, the criterion and the issuing body all come from the agreement.")
		}
		if strings.TrimSpace(s.Origin.Criterion) == "" {
			add(Problem, "Certificate of origin", "A preferential certificate is being claimed with no origin criterion. The criterion has to be stated in the agreement's own words — ask the issuing body which one your goods meet.")
		}
	}
	if (s.Origin.Preferential || s.Origin.BuyerAsks) && strings.TrimSpace(s.Origin.Country) == "" {
		add(Problem, "Certificate of origin", "No country of origin stated.")
	}
	if strings.TrimSpace(s.Origin.Country) != "" && strings.EqualFold(strings.TrimSpace(s.Origin.Country), strings.TrimSpace(s.Destination())) {
		add(Caution, "Certificate of origin", "The country of origin and the country of destination read the same. One of them is wrong.")
	}

	// ---------- things that cannot be fixed later ----------

	if s.Attributes.CITESListed && !s.Holds("cites") {
		add(Problem, "Before anything is packed", "The goods are marked as containing a CITES-listed species and no permit is ticked as in hand. This is the one on the list that cannot be fixed after the goods have left: a listed specimen without a permit is seized.")
	}
	if s.Attributes.Antique && s.Market == India && !s.Holds("antiquity") {
		add(Problem, "Before anything is packed", "The goods are marked as possibly antique and nothing is ticked against the antiquity requirement. Settle this with the Archaeological Survey of India before the goods are packed, not at the port.")
	}
	if s.Attributes.WoodPackaging && !s.Holds("ispm15") {
		add(Caution, "Packing", "Solid wood packaging is marked and the ISPM 15 treatment is not ticked. The mark has to be on the wood before the carton is sealed.")
	}
	if s.Attributes.Dangerous {
		add(Caution, "Packing", "Something in the pack has been marked dangerous — lacquer, solvent, an aerosol or a battery. Tell the forwarder before you book, not at the warehouse.")
	}

	// ---------- the credit ----------

	if s.PaymentTerm == CreditLC {
		if strings.TrimSpace(s.LCNumber) == "" {
			add(Caution, "Documentary credit", "Payment is by documentary credit and no credit number has been entered. Every document under a credit refers to it.")
		}
		if !s.LCExpiry.Zero() && !s.ShipBy.Zero() && s.LCExpiry.Before(s.ShipBy) {
			add(Problem, "Documentary credit", "The credit expires on %s, before the shipment date of %s. Ask for an amendment now.", s.LCExpiry, s.ShipBy)
		}
		if !s.LCExpiry.Zero() && !s.ShipBy.Zero() {
			latest := s.ShipBy.AddDays(p.PresentationDays)
			if s.LCExpiry.Before(latest) {
				add(Caution, "Documentary credit",
					"Shipping on %s leaves until %s to present the documents at %d days, but the credit expires on %s. The expiry is the harder of the two deadlines.",
					s.ShipBy, latest, p.PresentationDays, s.LCExpiry)
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity == Problem && out[j].Severity != Problem })
	return out
}

// packingChecks reconciles the carton runs against the invoice lines.
func packingChecks(s Shipment) []Check {
	var out []Check
	add := func(sev Severity, where, format string, args ...any) {
		out = append(out, Check{Severity: sev, Where: where, Message: fmt.Sprintf(format, args...)})
	}

	if len(s.Packages) == 0 {
		if len(s.Lines) > 0 {
			add(Problem, "Packing list", "Nothing is packed. Add the carton runs — which cartons hold which line, and what each weighs.")
		}
		return out
	}

	// Carton numbers must be a clean run. An overlap means two cartons carry
	// the same number, which is how a short-landed carton becomes an argument.
	type span struct {
		from, to int
		at       int
	}
	spans := make([]span, 0, len(s.Packages))
	for i, p := range s.Packages {
		if p.Count() <= 0 {
			add(Problem, "Packing list", "Carton run %d has no cartons in it.", i+1)
			continue
		}
		if p.FromCarton < 1 {
			add(Problem, "Packing list", "Carton run %d starts at carton %d. Cartons are numbered from one.", i+1, p.FromCarton)
		}
		spans = append(spans, span{p.FromCarton, p.ToCarton, i + 1})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].from < spans[j].from })
	for i := 1; i < len(spans); i++ {
		switch {
		case spans[i].from <= spans[i-1].to:
			add(Problem, "Packing list", "Carton runs %d and %d both number carton %d. No two cartons may carry the same number.", spans[i-1].at, spans[i].at, spans[i].from)
		case spans[i].from > spans[i-1].to+1:
			add(Caution, "Packing list", "Cartons %d to %d are not in any run. If they exist, add them; if the numbering simply skips, renumber, because customs counts the cartons it is given.", spans[i-1].to+1, spans[i].from-1)
		}
	}

	for i, p := range s.Packages {
		at := fmt.Sprintf("Carton run %d", i+1)
		if _, ok := s.Line(p.LineNo); !ok {
			add(Problem, at, "It is packed against line %d, and there is no line %d on the invoice.", p.LineNo, p.LineNo)
		}
		if p.QtyEach <= 0 {
			add(Problem, at, "Nothing is in the carton: the quantity per carton is nought.")
		}
		if p.GrossGrams > 0 && p.NetGrams > 0 && p.GrossGrams < p.NetGrams {
			add(Problem, at, "The gross weight is below the net weight. Gross is the net plus the packaging.")
		}
		if p.NetGrams <= 0 {
			add(Caution, at, "No net weight. The carrier charges on weight and the declaration asks for it.")
		}
		if p.GrossGrams <= 0 {
			add(Caution, at, "No gross weight.")
		}
		if p.VolumeCubicMM() <= 0 && (s.Mode == BySea || s.Mode == ByAir) {
			add(Caution, at, "No carton dimensions. Sea freight is charged on volume and air freight on volumetric weight, so a quote without them is a guess.")
		}
	}

	for _, line := range s.Lines {
		packed := s.PackedQty(line.No)
		if packed == line.Quantity {
			continue
		}
		at := fmt.Sprintf("Line %d", line.No)
		if packed == 0 {
			add(Problem, at, "Nothing is packed against it. The invoice sells %s %s and the packing list carries none.",
				FormatDecimal(line.Quantity, QtyPlaces, false), line.Unit)
			continue
		}
		add(Problem, at, "The invoice sells %s %s and the cartons hold %s. These two numbers have to agree: they are the first thing anybody compares.",
			FormatDecimal(line.Quantity, QtyPlaces, false), line.Unit, FormatDecimal(packed, QtyPlaces, false))
	}

	return out
}

// registrationChecks looks at the exporter's own numbers. It checks the shapes
// that have a published shape and says nothing about the rest: this tool has
// no way to tell whether a number is live, and a number that is correctly
// shaped is not therefore valid.
func registrationChecks(s Shipment, regs Registrations, p Params, asOf Date) []Check {
	var out []Check
	add := func(sev Severity, where, format string, args ...any) {
		out = append(out, Check{Severity: sev, Where: where, Message: fmt.Sprintf(format, args...)})
	}

	if s.Market == India {
		iec := strings.TrimSpace(regs.IEC)
		if iec == "" {
			add(Problem, "Registrations", "No IEC. Nothing is exported from India without one and the declaration is filed against it.")
		} else if len(iec) != 10 {
			add(Caution, "Registrations", "The IEC %q is %d characters. An IEC is ten characters and, since it was aligned with the PAN, it is the PAN itself.", iec, len(iec))
		}
		if pan := strings.TrimSpace(regs.PAN); pan != "" && iec != "" && !strings.EqualFold(pan, iec) {
			add(Caution, "Registrations", "The IEC and the PAN differ. The IEC has been the PAN since the two were aligned; if yours differ, check which is right before the declaration is filed against the wrong one.")
		}
		if gstin := strings.TrimSpace(regs.GSTIN); gstin != "" {
			if len(gstin) != 15 {
				add(Problem, "Registrations", "The GSTIN %q is %d characters. A GSTIN is fifteen.", gstin, len(gstin))
			} else if pan := strings.TrimSpace(regs.PAN); pan != "" && !strings.EqualFold(gstin[2:12], pan) {
				add(Problem, "Registrations", "Characters 3 to 12 of the GSTIN are the PAN, and they do not match the PAN entered.")
			}
		}
		if regs.UnderLUT {
			switch {
			case p.LUTValidTo.Zero():
				add(Caution, "Registrations", "You are exporting under a Letter of Undertaking and no validity date has been entered, so the invoice date cannot be checked against it. Put in the date on your own acknowledgement — %s.", CheckRules)
			case !s.InvoiceDate.Zero() && s.InvoiceDate.After(p.LUTValidTo):
				add(Problem, "Registrations", "The invoice is dated %s and the Letter of Undertaking entered runs only to %s. An export without payment of integrated tax outside the cover of an LUT is not the position you want to be in.", s.InvoiceDate, p.LUTValidTo)
			}
		}
		if strings.TrimSpace(regs.RCMCNumber) != "" && !p.RCMCValidTo.Zero() && !s.InvoiceDate.Zero() && s.InvoiceDate.After(p.RCMCValidTo) {
			add(Caution, "Registrations", "The RCMC entered ran to %s and the invoice is dated %s. A lapsed RCMC does not stop the shipment; it stops the benefits and, where a council certifies your origin, the certificate.", p.RCMCValidTo, s.InvoiceDate)
		}
		if !p.IECUpdatedOn.Zero() && !asOf.Zero() && p.IECUpdatedOn.AddMonths(12).Before(asOf) {
			add(Problem, "Registrations", "The IEC was last updated on %s, more than a year ago. An IEC that is not updated every year is deactivated, and the first you hear of it is a rejected declaration — %s.", p.IECUpdatedOn, CheckRules)
		}
	}

	if s.Market == Philippines {
		if strings.TrimSpace(regs.TIN) == "" {
			add(Problem, "Registrations", "No TIN. The declaration and the invoice are both matched against it.")
		}
		if strings.TrimSpace(regs.CPRSRef) == "" {
			add(Problem, "Registrations", "No Bureau of Customs client profile reference. The declaration is lodged against an accredited profile; without one it cannot be lodged at all.")
		}
		if s.Attributes.EcozoneLocator && strings.TrimSpace(regs.PEZARef) == "" {
			add(Caution, "Registrations", "The business is marked as an ecozone locator and no PEZA reference has been entered.")
		}
	}

	if s.PaymentTerm.BankExamines() && strings.TrimSpace(regs.BankName) == "" {
		add(Caution, "Registrations", "The documents go through a bank under these terms and no bank has been entered. The bank's name and address go on the draft and on the covering schedule.")
	}
	if strings.TrimSpace(regs.BankSwift) == "" && s.PaymentTerm != AdvancePayment {
		add(Caution, "Registrations", "No SWIFT/BIC for your bank. The buyer needs it to send the money, and it goes on the invoice.")
	}

	return out
}

// Blocking reports whether any check is a problem, which is what stamps the
// drafts DRAFT.
func Blocking(checks []Check) bool {
	for _, c := range checks {
		if c.Severity == Problem {
			return true
		}
	}
	return false
}
