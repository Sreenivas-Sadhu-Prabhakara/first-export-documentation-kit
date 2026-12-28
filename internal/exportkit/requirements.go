package exportkit

import (
	"sort"
	"strings"
)

// The document requirement engine.
//
// What this does and does not claim. Every document named here exists and is
// named as its issuing authority names it. Where a rule is fixed by a named
// instrument, the instrument is named and the requirement is marked statutory.
// Where it is a buyer's requirement, a carrier's requirement, a bank's
// requirement or a convention, it says so in those words. Where the tool knows
// that something applies but cannot state the current fee, validity or
// deadline, it does not state one: the figure is a parameter the user sets and
// it carries the label "check current rules".
//
// Nothing here is a finding about your goods. The tool cannot see your goods.
// A requirement raised because you ticked "contains a CITES-listed species" is
// raised because you ticked it; one that is not raised is not absent, it is
// unasked. The destination country's own import requirements are not in this
// tool at all and they are the half of the problem it cannot help with: ask
// your buyer what their customs needs on arrival.

// Status is how firmly a document is needed.
type Status string

const (
	// Required: the shipment does not go without it, or the money does not
	// come back without it.
	Required Status = "required"
	// Conditional: it applies to this shipment because of something that was
	// ticked, or because the buyer or the credit asked for it.
	Conditional Status = "conditional"
	// Recommended: not a requirement, but a first-time exporter is better off
	// with it than without.
	Recommended Status = "recommended"
	// NotNeeded drops the row.
	NotNeeded Status = "not-needed"
)

// Rank orders the statuses worst-first on the board.
func (s Status) Rank() int {
	switch s {
	case Required:
		return 0
	case Conditional:
		return 1
	case Recommended:
		return 2
	}
	return 3
}

// Stage is when in the order a document has to be dealt with.
type Stage string

const (
	// StageRegister: the registrations that have to exist before there can be
	// a shipment at all. These are the ones that sink a first order, because
	// they take weeks and nobody finds out they are missing until the buyer
	// has paid a deposit.
	StageRegister Stage = "register"
	// StageBefore: prepared and obtained before the goods are dispatched.
	StageBefore Stage = "before"
	// StageCustoms: filed at export clearance.
	StageCustoms Stage = "customs"
	// StageBank: presented to the bank or sent to the buyer after dispatch.
	StageBank Stage = "bank"
	// StageAfter: once the goods have gone.
	StageAfter Stage = "after"
)

// Label names the stage in the interface.
func (s Stage) Label() string {
	switch s {
	case StageRegister:
		return "Before you can export at all"
	case StageBefore:
		return "Before the goods are dispatched"
	case StageCustoms:
		return "Filed at export clearance"
	case StageBank:
		return "Presented to the bank or sent to the buyer"
	case StageAfter:
		return "After the goods have gone"
	}
	return string(s)
}

// AllStages lists the stages in order.
func AllStages() []Stage {
	return []Stage{StageRegister, StageBefore, StageCustoms, StageBank, StageAfter}
}

func stageOrder(s Stage) int {
	for i, stage := range AllStages() {
		if stage == s {
			return i
		}
	}
	return len(AllStages())
}

// Requirement is one document this shipment needs, with who issues it, why it
// is on the list, and what the requirement rests on.
type Requirement struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Issuer    string `json:"issuer"`
	Status    Status `json:"status"`
	Stage     Stage  `json:"stage"`
	Why       string `json:"why"`
	Basis     string `json:"basis"`
	Statutory bool   `json:"statutory"`
	Drafted   bool   `json:"drafted"`   // this tool produces a draft of it
	Held      bool   `json:"held"`      // the exporter has ticked it as in hand
	LeadDays  int    `json:"leadDays"`  // how long it is assumed to take
	StartBy   Date   `json:"startBy"`   // shipment date less the lead time
	Late      bool   `json:"late"`      // the start-by date has already gone
	Companion string `json:"companion"` // another Open MSME tool that goes deeper
}

// rule is one entry in the table below. applies decides whether the rule is on
// this shipment's list and how firmly.
type rule struct {
	code      string
	name      string
	issuer    string
	stage     Stage
	basis     string
	statutory bool
	drafted   bool
	companion string
	seq       int
	applies   func(s Shipment) (Status, string)
}

// always returns a rule that is always required, with one reason.
func always(why string) func(Shipment) (Status, string) {
	return func(Shipment) (Status, string) { return Required, why }
}

// when returns a rule that applies only when the test passes.
func when(test func(Shipment) bool, status Status, why string) func(Shipment) (Status, string) {
	return func(s Shipment) (Status, string) {
		if test(s) {
			return status, why
		}
		return NotNeeded, ""
	}
}

// ---------- the common rules, for either market ----------

var commonRules = []rule{
	{
		code: "commercial-invoice", seq: 10, stage: StageBefore, drafted: true,
		name:    "Commercial invoice",
		issuer:  "You. Nobody issues it to you.",
		basis:   "Required by the destination's customs, by the carrier and, where a bank examines the documents, by the credit. Not by one named instrument.",
		applies: always("Every party in the chain works from this one document: your customs, the carrier, the buyer's customs, the buyer's bank. It is the first thing to get right and the commonest thing to get wrong."),
	},
	{
		code: "packing-list", seq: 20, stage: StageBefore, drafted: true,
		name:    "Packing list",
		issuer:  "You.",
		basis:   "Required by the carrier and by the destination's customs for examination. Not by one named instrument.",
		applies: always("What is in which carton, and what each weighs. Customs anywhere may open one carton and check it against this; a packing list that disagrees with the invoice is how a shipment gets held."),
	},
	{
		code: "proforma-invoice", seq: 5, stage: StageRegister,
		name:      "Proforma invoice, before the order",
		issuer:    "You.",
		basis:     "A commercial convention, not a requirement.",
		companion: "apparel-export-document-pack-generator",
		applies: func(s Shipment) (Status, string) {
			if s.PaymentTerm == CreditLC || s.PaymentTerm == AdvancePayment {
				return Recommended, "A buyer opening a credit or sending an advance needs a proforma to open it against, and the credit will be worded from whatever you sent. Get the description, the Incoterm and the port right there and the rest of the documents follow."
			}
			return Recommended, "The quote the buyer accepts. Everything after it is copied from it, so an error here is an error on every document."
		},
	},
	{
		code: "bill-of-lading", seq: 30, stage: StageBank,
		name:   "Bill of lading",
		issuer: "The shipping line or its agent, or your freight forwarder (a house bill of lading)",
		basis:  "The carrier's contract of carriage. Under a documentary credit it is the document that controls the goods, so its wording is dictated by the credit.",
		applies: when(func(s Shipment) bool { return s.Mode == BySea }, Required,
			"Your receipt for the goods and, in its negotiable form, the title to them. A buyer cannot collect a sea shipment without it. Check the consignee and notify party on it against the credit before the line issues it: correcting one afterwards costs money and days."),
	},
	{
		code: "air-waybill", seq: 30, stage: StageBank,
		name:   "Air waybill (AWB)",
		issuer: "The airline or its cargo agent",
		basis:  "The carrier's contract of carriage.",
		applies: when(func(s Shipment) bool { return s.Mode == ByAir }, Required,
			"The air equivalent of the bill of lading, but it is not a document of title: the goods are released to the named consignee, so consign an air shipment to the buyer's bank if you are relying on the bank to collect your money."),
	},
	{
		code: "courier-note", seq: 30, stage: StageBank,
		name:   "Courier consignment note (express air waybill)",
		issuer: "The courier",
		basis:  "The courier's contract of carriage.",
		applies: when(func(s Shipment) bool { return s.Mode == ByCourier }, Required,
			"The courier carries the goods and files the export declaration for you, which is why a courier shipment is the easy first export — and why it gives you no document of title and no bank-examinable transport document."),
	},
	{
		code: "postal-docs", seq: 30, stage: StageBank,
		name:   "Postal customs declaration (CN 22 or CN 23) and dispatch note",
		issuer: "You, on the post office's forms; the receipt comes from the post office",
		basis:  "Universal Postal Union forms, used by every postal operator: CN 22 for small items and CN 23 with a dispatch note for parcels.",
		applies: when(func(s Shipment) bool { return s.Mode == ByPost }, Required,
			"The post is the cheapest way to send a first small craft order and the weakest on paperwork: no document of title, limited tracking and limited cover. The commercial invoice still travels with the parcel."),
	},
	{
		code: "insurance", seq: 40, stage: StageBefore,
		name:   "Marine or air cargo insurance certificate or policy",
		issuer: "Your insurer, or your freight forwarder's open policy",
		basis:  "Under CIF and CIP, Incoterms 2020 makes cover the seller's obligation and sets a minimum level — Institute Cargo Clauses (C) under CIF, Clauses (A) under CIP. Which edition of Incoterms your contract names is yours to confirm.",
		applies: func(s Shipment) (Status, string) {
			if s.Term().SellerInsures() {
				return Required, "Under " + s.Term().Code + " you owe the buyer a policy or certificate they can claim on, made out so that it can be transferred to them. Under a credit the insured amount is normally 110% of the invoice value in the currency of the credit — read the credit."
			}
			return Recommended, "Under " + s.Term().Code + " insurance is not a document you owe the buyer, and that is exactly why first-time exporters skip it. The risk is still yours until the term says it passes, and on a craft shipment the goods are not replaceable."
		},
	},
	{
		code: "coo", seq: 50, stage: StageBefore, drafted: true,
		name:   "Certificate of origin (non-preferential)",
		issuer: "An authorised chamber of commerce or export promotion council",
		basis:  "Not a requirement of your own country's export law. It is required by the destination's customs or by the buyer, and the issuing agencies are the ones your own government has authorised to certify origin.",
		applies: func(s Shipment) (Status, string) {
			if s.Origin.Preferential {
				return NotNeeded, ""
			}
			if s.Origin.BuyerAsks {
				return Conditional, "Your buyer asked for one. A non-preferential certificate states only where the goods were made — it claims no duty concession."
			}
			return Recommended, "Ask the buyer whether their customs needs one before you ship. Many destinations do not, some do for particular goods, and finding out after the goods have left means couriering a certificate after them."
		},
	},
	{
		code: "coo-preferential", seq: 51, stage: StageBefore, drafted: true,
		name:   "Preferential certificate of origin",
		issuer: "The body the trade agreement names — which in some agreements is a customs authority and in others an authorised chamber or council",
		basis:  "The rules of origin of the trade agreement itself. The origin criterion you claim has to be one the agreement sets out, in the agreement's own words.",
		applies: when(func(s Shipment) bool { return s.Origin.Preferential }, Conditional,
			"You are claiming a preferential duty rate on arrival, so the certificate is what the buyer's customs will rely on. Get the origin criterion and the form right: a preferential claim that fails is a duty bill the buyer will pass back to you."),
	},
	{
		code: "inspection", seq: 60, stage: StageBefore,
		name:   "Certificate of inspection or pre-shipment inspection report",
		issuer: "The inspection agency the buyer names, or the buyer's own agent",
		basis:  "A buyer's or a credit's requirement, or in some destinations an import requirement. Not an export requirement of either market.",
		applies: func(s Shipment) (Status, string) {
			for _, want := range s.BuyerRequires {
				if strings.Contains(strings.ToLower(want), "inspect") {
					return Conditional, "You listed it among what the buyer asked for. Book the inspection against the dispatch date, not the shipment date: a failed inspection needs time to re-pack."
				}
			}
			if s.PaymentTerm == CreditLC {
				return Recommended, "Credits often call for an inspection certificate from a named agency. Read your credit now: if it names one, no other agency's certificate will do, and the inspection has to happen before the goods are sealed."
			}
			return NotNeeded, ""
		},
	},
	{
		code: "ispm15", seq: 70, stage: StageBefore,
		name:      "Heat-treated or fumigated wood packaging, with the IPPC mark",
		issuer:    "A treatment provider approved by your country's plant protection organisation; the mark goes on the wood itself",
		basis:     "ISPM 15, the International Standard for Phytosanitary Measures No. 15 of the International Plant Protection Convention, on wood packaging material in international trade.",
		statutory: true,
		applies: when(func(s Shipment) bool { return s.Attributes.WoodPackaging }, Conditional,
			"Solid wood crates, pallets and dunnage have to be treated and marked, or the destination can refuse, treat or destroy the consignment at your cost. The mark is stamped on the wood. Plywood, particle board and corrugated board are not solid wood and are outside the standard — which is why many craft exporters pack in board on purpose."),
	},
	{
		code: "fumigation", seq: 71, stage: StageBefore,
		name:   "Fumigation certificate",
		issuer: "A licensed fumigation provider",
		basis:  "An import requirement of some destinations and a frequent buyer requirement. Separate from the ISPM 15 marking of the packaging.",
		applies: func(s Shipment) (Status, string) {
			if !s.Attributes.PlantMaterial && !s.Attributes.Wood {
				return NotNeeded, ""
			}
			return Conditional, "Cane, bamboo, water hyacinth, seagrass and wooden goods carry pests. Some destinations require fumigation of the goods themselves, not only of the packaging. Ask the buyer which their customs requires before the goods are packed — it cannot be done afterwards."
		},
	},
	{
		code: "phyto", seq: 72, stage: StageBefore,
		name:      "Phytosanitary certificate",
		issuer:    "Your country's national plant protection organisation",
		basis:     "The International Plant Protection Convention: the certificate is issued by the exporting country's plant protection organisation when the importing country requires one.",
		statutory: true,
		applies: when(func(s Shipment) bool { return s.Attributes.PlantMaterial }, Conditional,
			"Where the goods themselves are plant material, the destination may require a phytosanitary certificate. Whether yours does is the importing country's rule, so the buyer has to tell you — and the inspection happens before the goods are sealed."),
	},
	{
		code: "cites", seq: 73, stage: StageRegister,
		name:      "CITES export permit",
		issuer:    "Your country's CITES Management Authority",
		basis:     "The Convention on International Trade in Endangered Species of Wild Fauna and Flora (CITES). A specimen of a listed species moves only on a permit issued before it is exported.",
		statutory: true,
		applies: when(func(s Shipment) bool { return s.Attributes.CITESListed }, Required,
			"This one is at the top of the list because it takes the longest and cannot be fixed afterwards. Several timbers used in craft are listed — rosewood (Dalbergia) among them — as are shell, coral, ivory and many reptile skins. A listed specimen shipped without a permit is seized, not delayed. If you are not certain whether your material is listed, find out before you accept the order."),
	},
	{
		code: "dangerous-goods", seq: 74, stage: StageBefore,
		name:   "Dangerous goods declaration",
		issuer: "You, on the carrier's form, signed by a trained shipper",
		basis:  "The IATA Dangerous Goods Regulations for air and the IMDG Code for sea, applied by the carrier.",
		applies: when(func(s Shipment) bool { return s.Attributes.Dangerous }, Conditional,
			"Lacquer, varnish, solvent-based paint, an aerosol, a lithium battery in a lamp or a toy — any of these makes the consignment dangerous goods, and an undeclared one is a serious matter with the carrier, not a paperwork slip. Tell the forwarder before you book."),
	},
	{
		code: "bill-of-exchange", seq: 80, stage: StageBank,
		name:   "Bill of exchange (draft)",
		issuer: "You draw it; your bank tells you on whom and at what tenor",
		basis:  "Drawn as the documentary credit or the collection instruction requires.",
		applies: func(s Shipment) (Status, string) {
			switch s.PaymentTerm {
			case CreditLC:
				return Conditional, "Where the credit calls for a draft, it states on whom it is drawn and at what tenor, and it has to be drawn exactly that way."
			case DocsAgainstPay, DocsAgainstAcc:
				return Conditional, "A documentary collection moves on a draft: against payment, the buyer pays to get the documents; against acceptance, the buyer accepts the draft and pays at its tenor — and you have parted with the documents against a promise."
			}
			return NotNeeded, ""
		},
	},
	{
		code: "lc-presentation", seq: 81, stage: StageBank,
		name:   "The documents the credit lists, presented within its presentation period",
		issuer: "You, through your bank",
		basis:  "The documentary credit itself. Where it is silent on the presentation period, UCP 600 allows twenty-one calendar days after the date of shipment and never later than the expiry of the credit.",
		applies: when(func(s Shipment) bool { return s.PaymentTerm == CreditLC }, Required,
			"Under a credit, the bank pays against documents, not against goods. It checks them against the credit and nothing else: a description that differs from the credit's wording, a late presentation or a missing copy is a discrepancy, and a discrepant presentation is paid at the buyer's discretion. Read the credit the day it arrives and ask for an amendment then, not after shipment."),
	},
	{
		code: "sample-declaration", seq: 90, stage: StageBefore,
		name:   "Invoice marked as a sample, with a value stated for customs",
		issuer: "You.",
		basis:  "A convention of sample shipments, not an instrument. Customs everywhere still needs a value.",
		applies: when(func(s Shipment) bool { return s.Attributes.Sample }, Conditional,
			"A sample is still imported goods. Mark the invoice \"sample — no commercial value, value declared for customs purposes only\" and put a realistic value on it. A zero or a token value is the classic way to have a sample held, revalued or charged duty on an assessed value you did not choose."),
	},
}

// ---------- India ----------

var indiaRules = []rule{
	{
		code: "iec", seq: 1, stage: StageRegister,
		name:      "Importer-Exporter Code (IEC)",
		issuer:    "Directorate General of Foreign Trade (DGFT), applied for on the DGFT portal",
		basis:     "The Foreign Trade (Development and Regulation) Act, 1992 and the Foreign Trade Policy: no person may export or import without an IEC, save for the exemptions the Policy sets out.",
		statutory: true,
		applies:   always("This is the registration that stops a first shipment. Nothing moves without it: the shipping bill is filed against it and the bank reports the proceeds against it. Get it before you quote, not after the order."),
	},
	{
		code: "iec-update", seq: 2, stage: StageRegister,
		name:      "Annual update of the IEC",
		issuer:    "DGFT, on the DGFT portal",
		basis:     "The DGFT requires an IEC to be updated electronically every year, even when nothing about the business has changed, and an IEC that is not updated is deactivated. The window and the consequence are the DGFT's to state — " + CheckRules + ".",
		statutory: true,
		companion: "rcmc-export-council-compass",
		applies:   always("An IEC that has lapsed for want of an update is the same as not having one, and nobody finds out until the shipping bill is rejected. The update window in this tool is a setting, because it is the DGFT's to change."),
	},
	{
		code: "ad-code", seq: 3, stage: StageRegister,
		name:   "AD code registration at the port of export",
		issuer: "Your bank issues the authorised dealer code letter; it is then registered against your IEC at each port, with Customs",
		basis:  "Customs practice: a shipping bill is filed against an AD code registered at that port, and the bank reports the realisation of the proceeds against the same code.",
		applies: func(s Shipment) (Status, string) {
			if s.Mode == BySea || s.Mode == ByAir {
				return Required, "It is registered per port. An AD code registered at Nhava Sheva does not help a shipment going out of Chennai, and the registration is not instant — this is the second thing that stops a first shipment. Register at the port you are actually shipping from."
			}
			return Conditional, "Your courier or the post office files the declaration, so you may not register an AD code for this shipment. Your bank still reports the proceeds against your IEC, so ask them what they need before the money arrives."
		},
	},
	{
		code: "rcmc", seq: 4, stage: StageRegister,
		name:      "Registration-cum-Membership Certificate (RCMC)",
		issuer:    "An export promotion council, commodity board or development authority — for handicrafts, the Export Promotion Council for Handicrafts (EPCH); for handlooms, the Handloom Export Promotion Council (HEPC)",
		basis:     "The Foreign Trade Policy: an exporter seeking a benefit under the Policy holds an RCMC from the relevant council. Which council registers your product line, and whether you need one at all to export, is a question with its own answers.",
		companion: "rcmc-export-council-compass",
		applies: func(s Shipment) (Status, string) {
			if s.Origin.BuyerAsks || s.Origin.Preferential {
				return Conditional, "Beyond the Policy benefits, a council is one of the bodies authorised to certify origin, so an RCMC is often the practical route to a certificate of origin for a craft exporter. Ask the council you would register with whether they issue one."
			}
			return Recommended, "Not needed to export as such. Needed for benefits under the Foreign Trade Policy, and useful for a first-time craft exporter for the certification, the buyer-seller meets and the fairs. The companion tool maps your product line to the council that registers it."
		},
	},
	{
		code: "gst-export-invoice", seq: 11, stage: StageBefore, drafted: true,
		name:      "Tax invoice carrying the export endorsement",
		issuer:    "You.",
		basis:     "Rule 46 of the Central Goods and Services Tax Rules, 2017: an invoice for an export carries an endorsement stating whether it is a supply made on payment of integrated tax or under a bond or Letter of Undertaking without payment of integrated tax, together with the details of the recipient.",
		statutory: true,
		applies: func(s Shipment) (Status, string) {
			if strings.TrimSpace(s.registrations().GSTIN) == "" {
				return Recommended, "You have not entered a GSTIN. If you are registered under GST, the export invoice carries the prescribed endorsement and the shipping bill is matched against it; if you are not registered, say so to your customs broker, because the shipping bill asks."
			}
			return Required, "The endorsement is not decoration: the refund of input tax, or the exemption under the Letter of Undertaking, runs off this invoice matching the shipping bill. The draft this tool produces carries the endorsement for the route you have chosen."
		},
	},
	{
		code: "lut", seq: 12, stage: StageRegister,
		name:      "Letter of Undertaking in Form GST RFD-11",
		issuer:    "Filed by you on the GST portal",
		basis:     "Rule 96A of the Central Goods and Services Tax Rules, 2017: a registered person exporting without payment of integrated tax furnishes a bond or Letter of Undertaking, undertaking to pay the tax with interest if the goods are not exported, or the proceeds not received, within the period allowed. The period and the validity of the undertaking are the rule's and the portal's — " + CheckRules + ".",
		statutory: true,
		applies: func(s Shipment) (Status, string) {
			if !s.registrations().UnderLUT {
				return NotNeeded, ""
			}
			return Required, "You have chosen to export without payment of integrated tax, which is the route that leaves no money with the department — but only while a valid Letter of Undertaking covers the invoice date. An LUT is filed for a financial year, so enter the date on your own acknowledgement and this tool will check the invoice against it."
		},
	},
	{
		code: "eway-bill", seq: 13, stage: StageBefore,
		name:      "E-way bill for the inland leg to the port",
		issuer:    "Generated by you or your transporter on the e-way bill portal",
		basis:     "Rule 138 of the Central Goods and Services Tax Rules, 2017, read with each State's own notification. The consignment-value threshold is not one national figure and the exemptions differ by State — " + CheckRules + ".",
		statutory: true,
		companion: "e-way-bill-bulk-generator-expiry",
		applies: func(s Shipment) (Status, string) {
			if s.Mode == ByPost {
				return NotNeeded, ""
			}
			return Conditional, "The goods have to get from your workshop to the port or the airport, and that movement is a domestic one. An e-way bill is generated for it where the consignment value is above the threshold that applies to you. The validity runs by distance and it expires — a truck held overnight can outlive its bill."
		},
	},
	{
		code: "shipping-bill", seq: 20, stage: StageCustoms, drafted: true,
		name:      "Shipping bill",
		issuer:    "Filed electronically with Indian Customs, in practice by your customs broker, and assessed by Customs",
		basis:     "Section 50 of the Customs Act, 1962: the exporter of goods makes entry of them by presenting a shipping bill, where the goods are to be exported in a vessel or an aircraft, or a bill of export where they go by land.",
		statutory: true,
		applies: when(func(s Shipment) bool { return s.Mode == BySea || s.Mode == ByAir }, Required,
			"This is the export declaration, and everything else is matched against it: your invoice, your GST refund, the bank's reporting of the proceeds, any scheme you claim. Your broker files it, but the particulars on it are yours and a wrong one is corrected by amendment, with time and fees. The data sheet this tool prints is what the broker asks you for."),
	},
	{
		code: "postal-bill-of-export", seq: 20, stage: StageCustoms, drafted: true,
		name:   "Postal bill of export",
		issuer: "Filed through a Foreign Post Office, with Customs there",
		basis:  "Exports by post are cleared at a Foreign Post Office. The forms, the offices and the procedure are the post office's and Customs' — " + CheckRules + ".",
		applies: when(func(s Shipment) bool { return s.Mode == ByPost }, Required,
			"A postal export is still a declared export: it is not a parcel to a friend. Clearance happens at a Foreign Post Office, and whether your IEC and bank details are recorded against it decides whether the proceeds can be reported properly. Ask the Foreign Post Office what it needs before you post."),
	},
	{
		code: "courier-shipping-bill", seq: 20, stage: StageCustoms, drafted: true,
		name:   "Courier shipping bill",
		issuer: "Filed by the authorised courier with Customs, on your behalf",
		basis:  "Courier consignments are cleared under the courier regulations by an authorised courier. The courier bill in use for a given kind of consignment, and the value limits on that route, are Customs' to set — " + CheckRules + ".",
		applies: when(func(s Shipment) bool { return s.Mode == ByCourier }, Required,
			"The courier files it, which is why this is the easiest first export — and why you must still give the courier your IEC, your AD-code or bank details and a correct invoice. What the courier files in your name is your declaration."),
	},
	{
		code: "scheme-claim", seq: 21, stage: StageCustoms,
		name:   "The scheme claimed on the shipping bill",
		issuer: "Declared on the shipping bill; administered by Customs and the DGFT",
		basis:  "Duty drawback under the Customs Act, 1962 and the drawback rules; the Remission of Duties and Taxes on Exported Products (RoDTEP) scheme under the Foreign Trade Policy, notified for Let Export Orders up to 31 December 2026 (DGFT Notification 41/2026-27; CBIC Circular 55/2026-Customs). The rates, the caps and the eligibility of a given ITC-HS line are the schedules' — this tool holds no rate at all, " + CheckRules + ".",
		applies: func(s Shipment) (Status, string) {
			if s.Mode == ByPost {
				return Recommended, "Whether a scheme can be claimed on a postal export at all is a question for the Foreign Post Office and your broker."
			}
			return Recommended, "A scheme has to be claimed on the shipping bill when it is filed. It cannot be added afterwards without an amendment, and a first-time exporter who leaves the declaration blank has quietly given up the remission. Decide with your broker before filing, and check the schedule for your own ITC-HS line. " + RoDTEPValidity(s)
		},
	},
	{
		code: "antiquity", seq: 75, stage: StageRegister,
		name:      "Antiquity registration, or a certificate that the article is not an antiquity",
		issuer:    "Archaeological Survey of India",
		basis:     "The Antiquities and Art Treasures Act, 1972: the export of an antiquity or an art treasure is prohibited otherwise than by the Central Government or an authorised agency, and the Act provides for the registration and certification of antiquities.",
		statutory: true,
		applies: when(func(s Shipment) bool { return s.Attributes.Antique }, Required,
			"You have marked the goods as possibly antique. This is not a documentation problem, it is a prohibition: a genuine antiquity does not leave the country in a craft consignment. A reproduction, a revival piece or an old-looking new piece is exportable, and a certificate saying it is not an antiquity is how you prove that to Customs. Settle it before the goods are packed."),
	},
	{
		code: "wood-export-policy", seq: 76, stage: StageRegister,
		name:   "Check your ITC-HS line in the export policy schedule",
		issuer: "DGFT — the ITC(HS) classification and export policy schedule",
		basis:  "The export of goods falling under some ITC-HS lines is free, under others restricted or prohibited or subject to a condition. Which applies to your line, today, is the schedule's answer — " + CheckRules + ".",
		applies: func(s Shipment) (Status, string) {
			if !s.Attributes.Wood && !s.Attributes.AnimalMaterial {
				return NotNeeded, ""
			}
			return Conditional, "Wooden articles and articles of animal origin sit in parts of the schedule where the export policy is not uniformly free, and a condition attached to a line can require a licence or a certificate that takes weeks. Look up your own eight-digit line rather than a similar one."
		},
	},
	{
		code: "handloom-mark", seq: 91, stage: StageBefore,
		name:   "Handloom Mark, if you are claiming handloom",
		issuer: "Ministry of Textiles, through the agency it has appointed to run the mark",
		basis:  "A certification mark, not a statutory export requirement. The agency, the fee and the conditions are the Ministry's — " + CheckRules + ".",
		applies: when(func(s Shipment) bool { return s.Attributes.Handloom }, Recommended,
			"You are claiming the goods are handloom or handicraft. The mark is a marketing claim the buyer can verify, not a document Customs asks for. Claiming handloom on an invoice without being able to back it is a different and larger problem."),
	},
	{
		code: "ebrc", seq: 100, stage: StageAfter,
		name:      "Electronic Bank Realisation Certificate (eBRC), and the bank closing the shipping bill",
		issuer:    "Generated on the DGFT platform once your bank has reported the realisation; the bank closes the bill in the Reserve Bank's Export Data Processing and Monitoring System (EDPMS)",
		basis:     "The Foreign Exchange Management Act, 1999 and, for an export from 1 October 2026, the " + FEMA2026Name + " (before that day, the " + FEMA2015Name + "): the full export value is to be realised and repatriated within the period allowed. Under regulation 5 of the 2026 Regulations that is nine months from shipment, or twelve when the export is invoiced or settled in rupees, and the bank can extend it; for an earlier export it depended on the date of export. The periods in this tool are settings labelled " + CheckRules + ".",
		statutory: true,
		companion: "export-proceeds-radar-edpms-ebrc",
		applies:   always("The shipment is not finished when the goods leave. Until your bank reports the money and the shipping bill is closed, the bill sits outstanding against your IEC, and an outstanding bill is what stops the next shipment and any scheme claim. Ask your bank for the inward remittance advice as soon as the money lands."),
	},
}

// ---------- the Philippines ----------

var philippineRules = []rule{
	{
		code: "bir-registration", seq: 1, stage: StageRegister,
		name:      "BIR registration and registered sales invoices",
		issuer:    "Bureau of Internal Revenue, at the revenue district office covering your address",
		basis:     "Registration with the BIR and the issue of registered invoices are requirements of the National Internal Revenue Code, as amended.",
		statutory: true,
		applies:   always("Your TIN and your registered invoice series are what the export declaration and the bank are matched against. An export sale is still a sale that has to be invoiced the way the Bureau requires."),
	},
	{
		code: "dti-business-name", seq: 2, stage: StageRegister,
		name:      "Business name registration (sole proprietor) or SEC registration (corporation, partnership, OPC)",
		issuer:    "Department of Trade and Industry for a business name; Securities and Exchange Commission for a company or partnership",
		basis:     "The registration the form of your business requires. Which one, and what it costs, depends on the form — " + CheckRules + ".",
		companion: "first-export-onboarding-wizard-ph",
		applies:   always("Everything downstream is registered in this name, and a name that does not match between the registration, the TIN and the invoice is a correction at every counter. The companion wizard sequences the whole set of first registrations."),
	},
	{
		code: "cprs", seq: 3, stage: StageRegister,
		name:    "Bureau of Customs accreditation in the Client Profile Registration System (CPRS)",
		issuer:  "Bureau of Customs, through its Account Management Office",
		basis:   "An exporter lodges a declaration through the Bureau's electronic system against an accredited client profile. The documentary requirements, the fees and the validity of the accreditation are the Bureau's — " + CheckRules + ".",
		applies: always("This is the Philippine equivalent of the registration that stops a first shipment: without an accredited profile the declaration cannot be lodged, and accreditation is not same-day. Start it before you accept the order."),
	},
	{
		code: "export-declaration", seq: 20, stage: StageCustoms, drafted: true,
		name:      "Export declaration lodged with the Bureau of Customs",
		issuer:    "Lodged electronically with the Bureau of Customs, in practice by your customs broker or your forwarder",
		basis:     "The Customs Modernization and Tariff Act (Republic Act No. 10863): goods for export are declared to the Bureau of Customs, which clears them for loading.",
		statutory: true,
		applies:   always("This is the export declaration everything else is matched against. Your broker lodges it, but the particulars are yours. The data sheet this tool prints is the set of fields the broker will ask you for, gathered from what you have already typed."),
	},
	{
		code: "phyto-ph", seq: 72, stage: StageBefore,
		name:      "Phytosanitary certificate (Philippines)",
		issuer:    "Bureau of Plant Industry, Department of Agriculture",
		basis:     "The Bureau of Plant Industry is the Philippine national plant protection organisation for the purposes of the International Plant Protection Convention and issues the phytosanitary certificate for plant products leaving the country.",
		statutory: true,
		applies: when(func(s Shipment) bool { return s.Attributes.PlantMaterial }, Conditional,
			"Where the goods themselves are plant material and the destination requires a certificate, this is the office that issues it. The inspection happens before the goods are sealed, so book it against the packing date."),
	},
	{
		code: "denr-forest", seq: 76, stage: StageRegister,
		name:   "DENR clearance for wood and forest products",
		issuer: "Department of Environment and Natural Resources",
		basis:  "The movement and export of wood and other forest products is regulated by the DENR. Which permit or certificate your product needs, and whether the species is restricted at all, is the Department's answer — " + CheckRules + ".",
		applies: when(func(s Shipment) bool { return s.Attributes.Wood }, Conditional,
			"Wooden craft — carving, furniture, kitchenware — sits inside the forest products regime, and the clearance is tied to where the wood came from. Settle the paperwork for the raw material before you take an export order against it."),
	},
	{
		code: "philfida", seq: 77, stage: StageRegister,
		name:   "Philippine Fiber Industry Development Authority (PhilFIDA) registration or clearance",
		issuer: "Philippine Fiber Industry Development Authority, Department of Agriculture",
		basis:  "PhilFIDA is the government authority for the Philippine fibre industry, abaca among them, and the fibre trade is regulated. Whether your particular product needs a registration, a permit or nothing at all is PhilFIDA's answer — " + CheckRules + ".",
		applies: when(func(s Shipment) bool { return s.Attributes.PhilippineFibre }, Conditional,
			"Abaca, piña and the other Philippine fibres are a regulated trade, and a finished handicraft is treated differently from raw or semi-processed fibre. Ask PhilFIDA which side of that line your product falls on before you quote."),
	},
	{
		code: "peza", seq: 78, stage: StageCustoms,
		name:   "PEZA export documents and gate pass",
		issuer: "Philippine Economic Zone Authority",
		basis:  "A locator in an economic zone exports under the zone authority's own procedure, alongside the customs declaration. The forms and the sequence are the Authority's — " + CheckRules + ".",
		applies: when(func(s Shipment) bool { return s.Attributes.EcozoneLocator }, Conditional,
			"You have marked the business as an ecozone locator, so the goods leave the zone under the Authority's documents as well as the Bureau's. The zone office will tell you the order; it is not the same as a shipment from outside a zone."),
	},
	{
		code: "proceeds-ph", seq: 100, stage: StageAfter,
		name:    "Export proceeds through the banking system",
		issuer:  "Your bank reports the inward remittance",
		basis:   "How export proceeds are to be received and reported is set by the Bangko Sentral ng Pilipinas and applied by your bank — " + CheckRules + ".",
		applies: always("Ask your bank, before the first shipment, how they want the proceeds to arrive and what they will need from you to credit and report them. Finding out after a wire has arrived and been held is the expensive order of events."),
	},
}

// registrations is a hook so a rule can read the kit's registrations through
// the shipment. The kit sets it before evaluating; a shipment evaluated on its
// own carries the empty set, which makes the rules fall back to their softer
// wording rather than asserting something about numbers nobody gave.
func (s Shipment) registrations() Registrations { return s.regs }

// Requirements works out which documents this shipment needs. asOf is the day
// the question is asked, used only to mark a start-by date that has gone.
func Requirements(s Shipment, regs Registrations, p Params, asOf Date) []Requirement {
	p.Normalise()
	s.regs = regs

	rules := make([]rule, 0, len(commonRules)+len(indiaRules)+len(philippineRules))
	rules = append(rules, commonRules...)
	switch s.Market {
	case Philippines:
		rules = append(rules, philippineRules...)
	default:
		rules = append(rules, indiaRules...)
	}

	out := make([]Requirement, 0, len(rules))
	for _, r := range rules {
		status, why := r.applies(s)
		if status == NotNeeded {
			continue
		}
		req := Requirement{
			Code:      r.code,
			Name:      r.name,
			Issuer:    r.issuer,
			Status:    status,
			Stage:     r.stage,
			Why:       why,
			Basis:     r.basis,
			Statutory: r.statutory,
			Drafted:   r.drafted,
			Held:      s.Holds(r.code),
			LeadDays:  p.Lead(r.code),
			Companion: r.companion,
		}
		if !s.ShipBy.Zero() {
			req.StartBy = s.ShipBy.AddDays(-req.LeadDays)
			req.Late = !req.Held && !asOf.Zero() && req.StartBy.Before(asOf)
		}
		out = append(out, req)
	}

	// Anything the buyer or the credit asked for that is not already on the
	// list goes on it in the buyer's own words. The tool has no idea what the
	// document is; it knows only that somebody who is paying asked for it.
	for i, want := range s.BuyerRequires {
		if matchesExisting(out, want) {
			continue
		}
		out = append(out, Requirement{
			Code:     "buyer-" + itoa(i+1),
			Name:     want,
			Issuer:   "Ask the buyer who they expect to issue it",
			Status:   Conditional,
			Stage:    StageBefore,
			Why:      "You listed this among what the buyer or the credit asked for. This tool knows nothing about it beyond that — find out who issues it and how long it takes before you confirm the shipment date.",
			Basis:    "The buyer's or the credit's requirement, in their words.",
			Held:     s.Holds("buyer-" + itoa(i+1)),
			LeadDays: p.Lead("buyer"),
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if stageOrder(a.Stage) != stageOrder(b.Stage) {
			return stageOrder(a.Stage) < stageOrder(b.Stage)
		}
		if a.Status.Rank() != b.Status.Rank() {
			return a.Status.Rank() < b.Status.Rank()
		}
		return a.Name < b.Name
	})
	return out
}

// matchesExisting reports whether a buyer's free-text document is plainly one
// of the documents already on the list, so "commercial invoice" typed into the
// buyer's list does not produce a second row.
func matchesExisting(reqs []Requirement, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return true
	}
	for _, req := range reqs {
		name := strings.ToLower(req.Name)
		if strings.Contains(name, want) || strings.Contains(want, strings.ToLower(req.Code)) {
			return true
		}
	}
	return false
}

// Summary counts the list, for the panel at the top of the page.
type Summary struct {
	Required    int    `json:"required"`
	Conditional int    `json:"conditional"`
	Recommended int    `json:"recommended"`
	Held        int    `json:"held"`
	Outstanding int    `json:"outstanding"` // required or conditional and not held
	Late        int    `json:"late"`
	NextStart   Date   `json:"nextStart"`
	NextName    string `json:"nextName"`
}

// Summarise counts a requirement list.
func Summarise(reqs []Requirement) Summary {
	var out Summary
	for _, req := range reqs {
		switch req.Status {
		case Required:
			out.Required++
		case Conditional:
			out.Conditional++
		case Recommended:
			out.Recommended++
		}
		if req.Held {
			out.Held++
			continue
		}
		if req.Status == Required || req.Status == Conditional {
			out.Outstanding++
			if req.Late {
				out.Late++
			}
			if !req.StartBy.Zero() && (out.NextStart.Zero() || req.StartBy.Before(out.NextStart)) {
				out.NextStart, out.NextName = req.StartBy, req.Name
			}
		}
	}
	return out
}

// itoa avoids pulling strconv in for one digit.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// RoDTEPValidity is the dated caution on RoDTEP for this shipment. The Let
// Export Order date decides; the tool knows only the planned shipment date, so
// it judges by that and says so. Duty drawback is not affected.
func RoDTEPValidity(s Shipment) string {
	last := RoDTEPLastLEO.Long()
	if !s.ShipBy.Zero() && s.ShipBy.After(RoDTEPLastLEO) {
		return "RoDTEP: scheme validity not confirmed for this shipment. RoDTEP is notified only for a Let Export Order dated up to " + last + ", and no extension had been found in a search on 29 December 2026 — do not price the order on it until one is notified. Duty drawback is not affected."
	}
	return "RoDTEP is notified only for a Let Export Order dated up to " + last + "; the Let Export Order date decides, not the date you planned to ship, so if it slips past that day the scheme's validity is not confirmed. Duty drawback is not affected."
}
