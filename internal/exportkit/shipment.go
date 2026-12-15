package exportkit

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// A Shipment is the one record every document in this tool is generated from.
// The point of typing it once is that the commercial invoice, the packing
// list, the certificate-of-origin request and the customs declaration sheet
// are then computed from the same numbers, so a quantity or a total cannot
// differ between them — which is the single commonest reason a bank refuses a
// first-time exporter's documents.

// Market is the country the goods are exported FROM, which decides which
// customs declaration and which authorities apply.
type Market string

const (
	India       Market = "IN"
	Philippines Market = "PH"
)

// Label names the market in the interface.
func (m Market) Label() string {
	switch m {
	case India:
		return "India"
	case Philippines:
		return "Philippines"
	}
	return string(m)
}

// HomeCurrency is the currency the customs declaration states a value in.
func (m Market) HomeCurrency() string {
	if m == Philippines {
		return "PHP"
	}
	return "INR"
}

// AllMarkets lists the markets, for the picker.
func AllMarkets() []Market { return []Market{India, Philippines} }

// ParseMarket reads a market code.
func ParseMarket(raw string) (Market, error) {
	switch Market(strings.ToUpper(strings.TrimSpace(raw))) {
	case India:
		return India, nil
	case Philippines:
		return Philippines, nil
	}
	return "", fmt.Errorf("%q is not a market this tool covers: use IN or PH", raw)
}

// Mode is how the goods leave the country. It decides the transport document
// and which declaration is filed, and by whom.
type Mode string

const (
	BySea     Mode = "sea"
	ByAir     Mode = "air"
	ByCourier Mode = "courier"
	ByPost    Mode = "post"
)

// Label names the mode in the interface.
func (m Mode) Label() string {
	switch m {
	case BySea:
		return "Sea freight"
	case ByAir:
		return "Air freight"
	case ByCourier:
		return "Courier / express"
	case ByPost:
		return "Post"
	}
	return string(m)
}

// AllModes lists the modes, for the picker.
func AllModes() []Mode { return []Mode{BySea, ByAir, ByCourier, ByPost} }

// ParseMode reads a mode code.
func ParseMode(raw string) (Mode, error) {
	switch Mode(strings.ToLower(strings.TrimSpace(raw))) {
	case BySea:
		return BySea, nil
	case ByAir:
		return ByAir, nil
	case ByCourier:
		return ByCourier, nil
	case ByPost:
		return ByPost, nil
	}
	return "", fmt.Errorf("%q is not a mode: use sea, air, courier or post", raw)
}

// Payment is how the exporter is to be paid, which decides whether a bank is
// going to examine the documents — and therefore how exact they have to be.
type Payment string

const (
	AdvancePayment Payment = "advance"
	CreditLC       Payment = "lc"
	DocsAgainstPay Payment = "dp"
	DocsAgainstAcc Payment = "da"
	OpenAccount    Payment = "open"
)

// Label names the payment term in the interface.
func (p Payment) Label() string {
	switch p {
	case AdvancePayment:
		return "Advance payment"
	case CreditLC:
		return "Documentary credit (letter of credit)"
	case DocsAgainstPay:
		return "Documents against payment (D/P)"
	case DocsAgainstAcc:
		return "Documents against acceptance (D/A)"
	case OpenAccount:
		return "Open account"
	}
	return string(p)
}

// BankExamines reports whether a bank will examine the documents against a
// term before releasing them or paying. Under a credit or a collection the
// documents are the transaction; on open account or advance payment they are
// only the buyer's and the customs'.
func (p Payment) BankExamines() bool {
	return p == CreditLC || p == DocsAgainstPay || p == DocsAgainstAcc
}

// AllPayments lists the terms, for the picker.
func AllPayments() []Payment {
	return []Payment{AdvancePayment, CreditLC, DocsAgainstPay, DocsAgainstAcc, OpenAccount}
}

// ParsePayment reads a payment term.
func ParsePayment(raw string) (Payment, error) {
	switch Payment(strings.ToLower(strings.TrimSpace(raw))) {
	case AdvancePayment:
		return AdvancePayment, nil
	case CreditLC:
		return CreditLC, nil
	case DocsAgainstPay:
		return DocsAgainstPay, nil
	case DocsAgainstAcc:
		return DocsAgainstAcc, nil
	case OpenAccount:
		return OpenAccount, nil
	}
	return "", fmt.Errorf("%q is not a payment term: use advance, lc, dp, da or open", raw)
}

// Incoterm is the delivery term. The tool uses it for exactly two things: to
// decide whether freight and insurance belong in the invoice value, and to
// decide whether an insurance document is one the seller owes. It is the
// Incoterms 2020 set; which edition your contract names is yours to confirm.
type Incoterm struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	CarriageBy    string `json:"carriageBy"`    // "seller" or "buyer"
	InsuranceBy   string `json:"insuranceBy"`   // "seller", "buyer" or ""
	SeaOnly       bool   `json:"seaOnly"`       // the four maritime-only terms
	PlacePrompt   string `json:"placePrompt"`   // what the named place means
	SellerClears  bool   `json:"sellerClears"`  // seller handles export clearance
	ImportClearer string `json:"importClearer"` // who clears on import
}

var incoterms = []Incoterm{
	{"EXW", "Ex Works", "buyer", "", false, "named place of delivery", false, "buyer"},
	{"FCA", "Free Carrier", "buyer", "", false, "named place of delivery", true, "buyer"},
	{"FAS", "Free Alongside Ship", "buyer", "", true, "named port of shipment", true, "buyer"},
	{"FOB", "Free On Board", "buyer", "", true, "named port of shipment", true, "buyer"},
	{"CFR", "Cost and Freight", "seller", "", true, "named port of destination", true, "buyer"},
	{"CIF", "Cost, Insurance and Freight", "seller", "seller", true, "named port of destination", true, "buyer"},
	{"CPT", "Carriage Paid To", "seller", "", false, "named place of destination", true, "buyer"},
	{"CIP", "Carriage and Insurance Paid To", "seller", "seller", false, "named place of destination", true, "buyer"},
	{"DAP", "Delivered at Place", "seller", "", false, "named place of destination", true, "buyer"},
	{"DPU", "Delivered at Place Unloaded", "seller", "", false, "named place of destination", true, "buyer"},
	{"DDP", "Delivered Duty Paid", "seller", "", false, "named place of destination", true, "seller"},
}

// Incoterms lists the terms in the conventional order.
func Incoterms() []Incoterm {
	out := make([]Incoterm, len(incoterms))
	copy(out, incoterms)
	return out
}

// LookupIncoterm finds a term by its three-letter code.
func LookupIncoterm(code string) (Incoterm, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, t := range incoterms {
		if t.Code == code {
			return t, true
		}
	}
	return Incoterm{}, false
}

// SellerPaysFreight reports whether the main carriage is the seller's cost and
// therefore belongs in the invoice value.
func (t Incoterm) SellerPaysFreight() bool { return t.CarriageBy == "seller" }

// SellerInsures reports whether the seller owes the buyer an insurance
// document. Only CIF and CIP make insurance the seller's obligation; under
// every other term the exporter may still insure their own risk, and should,
// but the certificate is not a document the buyer can demand.
func (t Incoterm) SellerInsures() bool { return t.InsuranceBy == "seller" }

// Party is a name and an address as it is to be printed on a document.
type Party struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	City    string `json:"city"`
	Country string `json:"country"`
	Contact string `json:"contact"`
	TaxRef  string `json:"taxRef"` // the buyer's VAT/EORI/TIN, if they gave one
}

// Blank reports whether nothing has been typed into the party at all.
func (p Party) Blank() bool {
	return strings.TrimSpace(p.Name) == "" && strings.TrimSpace(p.Address) == ""
}

// Block renders the party as the address block a document prints.
func (p Party) Block() string {
	parts := []string{}
	for _, line := range []string{p.Name, p.Address, strings.TrimSpace(p.City + " " + p.Country), p.Contact} {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	if ref := strings.TrimSpace(p.TaxRef); ref != "" {
		parts = append(parts, "Tax / EORI reference: "+ref)
	}
	return strings.Join(parts, "\n")
}

func (p *Party) normalise() {
	p.Name = clip(p.Name)
	p.Address = clip(p.Address)
	p.City = clip(p.City)
	p.Country = clip(p.Country)
	p.Contact = clip(p.Contact)
	p.TaxRef = clip(p.TaxRef)
}

// Registrations are the exporter's own numbers, typed once and printed on
// everything. The tool checks the shape of the ones with a published shape and
// says nothing about the rest: it has no way to verify that a number is live.
type Registrations struct {
	// India
	IEC         string `json:"iec"`
	ADCode      string `json:"adCode"`
	GSTIN       string `json:"gstin"`
	PAN         string `json:"pan"`
	UnderLUT    bool   `json:"underLUT"`
	RCMCNumber  string `json:"rcmcNumber"`
	RCMCCouncil string `json:"rcmcCouncil"`
	UdyamNumber string `json:"udyamNumber"`
	BankName    string `json:"bankName"`
	BankAccount string `json:"bankAccount"`
	BankSwift   string `json:"bankSwift"`
	BankIFSC    string `json:"bankIfsc"`
	BankAddress string `json:"bankAddress"`
	// Philippines
	TIN          string `json:"tin"`
	CPRSRef      string `json:"cprsRef"`
	PEZARef      string `json:"pezaRef"`
	BusinessName string `json:"businessName"` // DTI business name registration
}

func (r *Registrations) normalise() {
	r.IEC = clipUpper(r.IEC)
	r.ADCode = clip(r.ADCode)
	r.GSTIN = clipUpper(r.GSTIN)
	r.PAN = clipUpper(r.PAN)
	r.RCMCNumber = clip(r.RCMCNumber)
	r.RCMCCouncil = clip(r.RCMCCouncil)
	r.UdyamNumber = clipUpper(r.UdyamNumber)
	r.BankName = clip(r.BankName)
	r.BankAccount = clip(r.BankAccount)
	r.BankSwift = clipUpper(r.BankSwift)
	r.BankIFSC = clipUpper(r.BankIFSC)
	r.BankAddress = clip(r.BankAddress)
	r.TIN = clip(r.TIN)
	r.CPRSRef = clip(r.CPRSRef)
	r.PEZARef = clip(r.PEZARef)
	r.BusinessName = clip(r.BusinessName)
}

// Attributes are the facts about the goods that change which documents the
// shipment needs. They are questions, not findings: ticking "contains a
// CITES-listed species" tells the tool to raise the permit; leaving it clear
// tells the tool nothing, because the tool cannot look at your goods.
type Attributes struct {
	WoodPackaging   bool `json:"woodPackaging"`   // crates, pallets, dunnage of solid wood
	PlantMaterial   bool `json:"plantMaterial"`   // bamboo, cane, water hyacinth, seagrass, dried flowers
	AnimalMaterial  bool `json:"animalMaterial"`  // leather, horn, bone, shell, wool, feather
	CITESListed     bool `json:"citesListed"`     // any species listed in a CITES appendix
	Wood            bool `json:"wood"`            // the goods themselves are wood or a forest product
	PhilippineFibre bool `json:"philippineFibre"` // abaca, piña, buri, raffia and the like
	FoodContact     bool `json:"foodContact"`     // tableware, storage, anything sold for food use
	Handloom        bool `json:"handloom"`        // handloom or handicraft mark claimed
	Antique         bool `json:"antique"`         // anything that could be treated as an antiquity
	Sample          bool `json:"sample"`          // a sample or no-commercial-value shipment
	EcozoneLocator  bool `json:"ecozoneLocator"`  // registered in a Philippine economic zone
	Dangerous       bool `json:"dangerous"`       // lacquer, solvent, battery, aerosol in the pack
}

// Origin is what the shipment claims about where the goods were made, and
// whether a preferential rate is being claimed on arrival.
type Origin struct {
	Country      string `json:"country"`      // country of origin as declared
	Region       string `json:"region"`       // state, province or district, for a CoO
	Preferential bool   `json:"preferential"` // a preferential certificate is wanted
	Agreement    string `json:"agreement"`    // the trade agreement named by the buyer
	Criterion    string `json:"criterion"`    // the origin criterion claimed, in the agreement's own words
	BuyerAsks    bool   `json:"buyerAsks"`    // the buyer asked for a certificate of origin
	IssuingBody  string `json:"issuingBody"`  // the chamber, council or office applying to
}

func (o *Origin) normalise() {
	o.Country = clip(o.Country)
	o.Region = clip(o.Region)
	o.Agreement = clip(o.Agreement)
	o.Criterion = clip(o.Criterion)
	o.IssuingBody = clip(o.IssuingBody)
}

// Line is one line of the commercial invoice.
type Line struct {
	No          int    `json:"no"`
	Description string `json:"description"`
	HSCode      string `json:"hsCode"`
	Quantity    int64  `json:"quantity"`  // scaled by 10^QtyPlaces
	Unit        string `json:"unit"`      // PCS, SET, MTR, KGS, DOZ
	UnitPrice   int64  `json:"unitPrice"` // invoice currency, minor units
	Material    string `json:"material"`  // what it is made of, which a CoO asks for
	OriginState string `json:"originState"`
}

// Amount is quantity × unit price in the invoice currency's minor units.
func (l Line) Amount() int64 { return LineAmount(l.Quantity, l.UnitPrice) }

func (l *Line) normalise() {
	l.Description = clip(l.Description)
	l.HSCode = strings.Map(keepHSDigit, clipUpper(l.HSCode))
	l.Unit = clipUpper(l.Unit)
	l.Material = clip(l.Material)
	l.OriginState = clip(l.OriginState)
	if l.Quantity < 0 {
		l.Quantity = 0
	}
	if l.UnitPrice < 0 {
		l.UnitPrice = 0
	}
}

// keepHSDigit strips the spaces and dots an HS code is written with, leaving
// the digits that go on a declaration.
func keepHSDigit(r rune) rune {
	if unicode.IsDigit(r) {
		return r
	}
	return -1
}

// Package is a run of identically packed cartons: "cartons 1 to 12, each
// holding 20 pieces of line 1". A craft shipment is packed in runs, and a run
// is what a packing list actually prints.
type Package struct {
	FromCarton int    `json:"fromCarton"`
	ToCarton   int    `json:"toCarton"`
	LineNo     int    `json:"lineNo"`
	QtyEach    int64  `json:"qtyEach"`  // per carton, scaled by 10^QtyPlaces
	NetGrams   int64  `json:"netGrams"` // per carton
	GrossGrams int64  `json:"grossGrams"`
	LengthMM   int64  `json:"lengthMm"`
	WidthMM    int64  `json:"widthMm"`
	HeightMM   int64  `json:"heightMm"`
	Marks      string `json:"marks"`
}

// Count is how many cartons are in the run.
func (p Package) Count() int {
	if p.ToCarton < p.FromCarton {
		return 0
	}
	return p.ToCarton - p.FromCarton + 1
}

// TotalQty is the quantity packed across the whole run, scaled.
func (p Package) TotalQty() int64 { return p.QtyEach * int64(p.Count()) }

// TotalNetGrams and TotalGrossGrams are the run's weights.
func (p Package) TotalNetGrams() int64   { return p.NetGrams * int64(p.Count()) }
func (p Package) TotalGrossGrams() int64 { return p.GrossGrams * int64(p.Count()) }

// VolumeCubicMM is one carton's outside volume.
func (p Package) VolumeCubicMM() int64 { return p.LengthMM * p.WidthMM * p.HeightMM }

// TotalVolumeCubicMM is the run's outside volume.
func (p Package) TotalVolumeCubicMM() int64 { return p.VolumeCubicMM() * int64(p.Count()) }

// Label renders the carton numbers the way a packing list prints them.
func (p Package) Label() string {
	if p.Count() <= 0 {
		return ""
	}
	if p.FromCarton == p.ToCarton {
		return fmt.Sprintf("%d", p.FromCarton)
	}
	return fmt.Sprintf("%d–%d", p.FromCarton, p.ToCarton)
}

func (p *Package) normalise() {
	p.Marks = clip(p.Marks)
	for _, v := range []*int64{&p.QtyEach, &p.NetGrams, &p.GrossGrams, &p.LengthMM, &p.WidthMM, &p.HeightMM} {
		if *v < 0 {
			*v = 0
		}
	}
	if p.FromCarton < 0 {
		p.FromCarton = 0
	}
	if p.ToCarton < p.FromCarton {
		p.ToCarton = p.FromCarton
	}
}

// Charges are the costs added on top of the goods under the delivery term, in
// the invoice currency's minor units. Whether each belongs on the invoice at
// all is decided by the Incoterm, and the checks say so when it does not.
type Charges struct {
	Freight   int64  `json:"freight"`
	Insurance int64  `json:"insurance"`
	Other     int64  `json:"other"`
	OtherWhat string `json:"otherWhat"`
	Discount  int64  `json:"discount"`
}

// Shipment is one export order and everything the documents need to say
// about it.
type Shipment struct {
	Ref    string `json:"ref"` // the exporter's own reference; the key in the kit
	Market Market `json:"market"`

	Buyer     Party `json:"buyer"`
	Consignee Party `json:"consignee"` // left blank when the buyer is the consignee
	NotifyTo  Party `json:"notifyTo"`

	InvoiceNo   string `json:"invoiceNo"`
	InvoiceDate Date   `json:"invoiceDate"`
	OrderRef    string `json:"orderRef"`
	OrderDate   Date   `json:"orderDate"`
	LCNumber    string `json:"lcNumber"`
	LCDate      Date   `json:"lcDate"`
	LCExpiry    Date   `json:"lcExpiry"`

	Mode          Mode    `json:"mode"`
	IncotermCode  string  `json:"incotermCode"`
	IncotermPlace string  `json:"incotermPlace"`
	PaymentTerm   Payment `json:"paymentTerm"`
	PaymentDays   int     `json:"paymentDays"` // days of credit on D/A or open account

	PlaceOfReceipt     string `json:"placeOfReceipt"`
	PortOfLoading      string `json:"portOfLoading"`
	PortOfDischarge    string `json:"portOfDischarge"`
	FinalDestination   string `json:"finalDestination"`
	DestinationCountry string `json:"destinationCountry"`
	CarrierRef         string `json:"carrierRef"` // vessel and voyage, flight, or consignment number
	ShipBy             Date   `json:"shipBy"`     // the day the goods are to leave
	MarksAndNumbers    string `json:"marksAndNumbers"`

	Currency     string `json:"currency"`
	ExchangeRate int64  `json:"exchangeRate"` // home currency per unit, scaled by 10^RatePlaces

	Lines    []Line    `json:"lines"`
	Packages []Package `json:"packages"`
	Charges  Charges   `json:"charges"`

	Origin     Origin     `json:"origin"`
	Attributes Attributes `json:"attributes"`

	BuyerRequires []string `json:"buyerRequires"` // extra documents the buyer or the credit calls for
	Held          []string `json:"held"`          // requirement codes the exporter has in hand
	Notes         string   `json:"notes"`

	// regs is the kit's registrations, attached by Requirements and the draft
	// builders so a rule can ask whether the exporter has a GSTIN without the
	// registrations being copied into every shipment in the data file. It is
	// unexported, so it is never marshalled.
	regs Registrations
}

// WithRegistrations returns a copy of the shipment carrying the kit's
// registration numbers, which is what the drafts print on their face.
func (s Shipment) WithRegistrations(r Registrations) Shipment {
	s.regs = r
	return s
}

// NewShipment is a shipment with the defaults a form starts from.
func NewShipment(market Market) Shipment {
	return Shipment{
		Market:        market,
		Mode:          BySea,
		IncotermCode:  "FOB",
		PaymentTerm:   AdvancePayment,
		Currency:      "USD",
		Lines:         []Line{},
		Packages:      []Package{},
		BuyerRequires: []string{},
		Held:          []string{},
		Origin:        Origin{Country: market.Label()},
	}
}

// Term is the delivery term, falling back to FOB when nothing valid is set so
// that a half-filled form still produces a draft rather than an error page.
func (s Shipment) Term() Incoterm {
	if t, ok := LookupIncoterm(s.IncotermCode); ok {
		return t
	}
	t, _ := LookupIncoterm("FOB")
	return t
}

// Cur is the invoice currency, falling back to US dollars.
func (s Shipment) Cur() Currency {
	if c, ok := LookupCurrency(s.Currency); ok {
		return c
	}
	c, _ := LookupCurrency("USD")
	return c
}

// Home is the currency the customs declaration states a value in.
func (s Shipment) Home() Currency {
	c, _ := LookupCurrency(s.Market.HomeCurrency())
	return c
}

// GoodsValue is the sum of the invoice lines, before charges and discount.
func (s Shipment) GoodsValue() int64 {
	var total int64
	for _, line := range s.Lines {
		total += line.Amount()
	}
	return total
}

// InvoiceTotal is what the invoice asks the buyer for: the goods, less any
// discount, plus the charges that the delivery term makes the seller's.
func (s Shipment) InvoiceTotal() int64 {
	total := s.GoodsValue() - s.Charges.Discount
	total += s.Charges.Other
	if s.Term().SellerPaysFreight() {
		total += s.Charges.Freight
	}
	if s.Term().SellerInsures() {
		total += s.Charges.Insurance
	}
	return total
}

// FOBValue is the value of the goods at the point of export: the invoice total
// less the freight and insurance the seller added to carry them onwards. It is
// the figure a shipping bill or an export declaration asks for.
func (s Shipment) FOBValue() int64 {
	total := s.InvoiceTotal()
	if s.Term().SellerPaysFreight() {
		total -= s.Charges.Freight
	}
	if s.Term().SellerInsures() {
		total -= s.Charges.Insurance
	}
	return total
}

// HomeFOBValue is the FOB value in the home currency, or zero when no
// exchange rate has been given. A customs declaration wants the home-currency
// figure; the rate to use is the one the authority publishes for the period,
// which this tool does not have, so the user types it.
func (s Shipment) HomeFOBValue() int64 {
	if s.ExchangeRate <= 0 {
		return 0
	}
	return Convert(s.FOBValue(), s.Cur(), s.ExchangeRate, s.Home())
}

// TotalCartons counts the cartons across every run.
func (s Shipment) TotalCartons() int {
	total := 0
	for _, p := range s.Packages {
		total += p.Count()
	}
	return total
}

// TotalNetGrams, TotalGrossGrams and TotalVolumeCubicMM sum the packing list.
func (s Shipment) TotalNetGrams() int64 {
	var total int64
	for _, p := range s.Packages {
		total += p.TotalNetGrams()
	}
	return total
}

func (s Shipment) TotalGrossGrams() int64 {
	var total int64
	for _, p := range s.Packages {
		total += p.TotalGrossGrams()
	}
	return total
}

func (s Shipment) TotalVolumeCubicMM() int64 {
	var total int64
	for _, p := range s.Packages {
		total += p.TotalVolumeCubicMM()
	}
	return total
}

// PackedQty is the quantity packed for one invoice line, scaled.
func (s Shipment) PackedQty(lineNo int) int64 {
	var total int64
	for _, p := range s.Packages {
		if p.LineNo == lineNo {
			total += p.TotalQty()
		}
	}
	return total
}

// Line finds an invoice line by its number.
func (s Shipment) Line(no int) (Line, bool) {
	for _, line := range s.Lines {
		if line.No == no {
			return line, true
		}
	}
	return Line{}, false
}

// Holds reports whether the exporter has ticked a requirement as in hand.
func (s Shipment) Holds(code string) bool {
	for _, held := range s.Held {
		if held == code {
			return true
		}
	}
	return false
}

// SetHeld ticks or unticks a requirement.
func (s *Shipment) SetHeld(code string, held bool) {
	kept := make([]string, 0, len(s.Held)+1)
	for _, existing := range s.Held {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	if held {
		kept = append(kept, code)
	}
	sort.Strings(kept)
	s.Held = kept
}

// ConsigneeOrBuyer is who the goods are consigned to, which is the buyer
// unless a different consignee was given.
func (s Shipment) ConsigneeOrBuyer() Party {
	if s.Consignee.Blank() {
		return s.Buyer
	}
	return s.Consignee
}

// Destination is the country the goods are going to, falling back to the
// buyer's country.
func (s Shipment) Destination() string {
	if d := strings.TrimSpace(s.DestinationCountry); d != "" {
		return d
	}
	return strings.TrimSpace(s.Buyer.Country)
}

// Normalise trims, clamps and renumbers so that whatever reached the struct —
// a form, a hand-edited data file, an older build — is in the one shape the
// rest of the package expects.
func (s *Shipment) Normalise() {
	s.Ref = clip(s.Ref)
	if s.Market != Philippines {
		s.Market = India
	}
	if _, err := ParseMode(string(s.Mode)); err != nil {
		s.Mode = BySea
	}
	if _, err := ParsePayment(string(s.PaymentTerm)); err != nil {
		s.PaymentTerm = AdvancePayment
	}
	if _, ok := LookupIncoterm(s.IncotermCode); !ok {
		s.IncotermCode = "FOB"
	}
	s.IncotermCode = strings.ToUpper(strings.TrimSpace(s.IncotermCode))
	if _, ok := LookupCurrency(s.Currency); !ok {
		s.Currency = "USD"
	}
	s.Currency = strings.ToUpper(strings.TrimSpace(s.Currency))

	s.Buyer.normalise()
	s.Consignee.normalise()
	s.NotifyTo.normalise()
	s.Origin.normalise()

	for _, field := range []*string{
		&s.InvoiceNo, &s.OrderRef, &s.LCNumber, &s.IncotermPlace, &s.PlaceOfReceipt,
		&s.PortOfLoading, &s.PortOfDischarge, &s.FinalDestination, &s.DestinationCountry,
		&s.CarrierRef, &s.MarksAndNumbers, &s.Notes, &s.Charges.OtherWhat,
	} {
		*field = clip(*field)
	}

	if s.PaymentDays < 0 || s.PaymentDays > 3650 {
		s.PaymentDays = 0
	}
	if s.ExchangeRate < 0 {
		s.ExchangeRate = 0
	}
	for _, v := range []*int64{&s.Charges.Freight, &s.Charges.Insurance, &s.Charges.Other, &s.Charges.Discount} {
		if *v < 0 {
			*v = 0
		}
	}

	if len(s.Lines) > MaxLines {
		s.Lines = s.Lines[:MaxLines]
	}
	if s.Lines == nil {
		s.Lines = []Line{}
	}
	for i := range s.Lines {
		s.Lines[i].normalise()
		s.Lines[i].No = i + 1
	}

	if len(s.Packages) > MaxPackages {
		s.Packages = s.Packages[:MaxPackages]
	}
	if s.Packages == nil {
		s.Packages = []Package{}
	}
	for i := range s.Packages {
		s.Packages[i].normalise()
	}
	sort.SliceStable(s.Packages, func(i, j int) bool {
		return s.Packages[i].FromCarton < s.Packages[j].FromCarton
	})

	if s.BuyerRequires == nil {
		s.BuyerRequires = []string{}
	}
	kept := s.BuyerRequires[:0]
	for _, want := range s.BuyerRequires {
		if want = clip(want); want != "" {
			kept = append(kept, want)
		}
	}
	s.BuyerRequires = kept
	if s.Held == nil {
		s.Held = []string{}
	}
	sort.Strings(s.Held)
}

// Validate refuses a shipment that cannot be saved at all. Everything softer
// than this — a missing weight, an HS code that is too short, a packed
// quantity that does not match — is a check reported against the documents,
// not a refusal to save, because a draft is something you work on.
func (s Shipment) Validate() error {
	if strings.TrimSpace(s.Ref) == "" {
		return fmt.Errorf("the shipment needs a reference of your own, so you can find it again")
	}
	if len(s.Lines) > MaxLines {
		return fmt.Errorf("a shipment in this tool holds at most %d invoice lines", MaxLines)
	}
	if len(s.Packages) > MaxPackages {
		return fmt.Errorf("a shipment in this tool holds at most %d carton runs", MaxPackages)
	}
	for _, line := range s.Lines {
		if line.Quantity > MaxQty || line.UnitPrice > MaxMinor {
			return fmt.Errorf("line %d: that figure is larger than this tool will hold", line.No)
		}
	}
	return nil
}

// clip trims a field and caps its length.
func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxTextLen {
		s = s[:MaxTextLen]
	}
	return s
}

func clipUpper(s string) string { return strings.ToUpper(clip(s)) }
