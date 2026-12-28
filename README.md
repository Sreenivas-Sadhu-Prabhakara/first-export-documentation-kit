# First-Export Documentation Kit

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source
tools for micro and small businesses in India and the Philippines.

Explainer: <https://sreenivas-sadhu-prabhakara.github.io/first-export-documentation-kit/>

A single-binary tool for a first craft export order. It works out **which documents this shipment
actually needs** — from the market the goods leave, how they travel, how you are paid and what the
goods are made of — and **drafts the four that can be drafted from the order itself**: the
commercial invoice, the packing list, the certificate-of-origin request, and the data sheet the
customs declaration is filed from.

It runs on your own machine, serves a small web interface from the binary, and keeps everything in
one local JSON file. It makes no outbound network call of any kind.

## What it does

### 1. The document list

Type the order in once. The tool produces every document the shipment needs, grouped into the stage
it has to be dealt with — *before you can export at all*, *before the goods are dispatched*, *filed
at export clearance*, *presented to the bank*, *after the goods have gone* — and for each one:

- **who issues it**, by name;
- **why it is on your list** for this shipment;
- **what the requirement rests on** — a named instrument where there is one, and the words "a
  buyer's requirement", "the carrier's contract" or "a convention" where there is not;
- **when to start it**, working back from your shipment date by a lead time you set;
- a tick when you have it in hand, saved with the shipment.

The list changes with the shipment, not with a dropdown. Sea freight asks for a bill of lading; air
freight an air waybill; post the UPU customs declaration. A courier shipment moves the customs
declaration onto the courier. CIF and CIP make insurance a document you *owe the buyer*; every other
Incoterm makes it a recommendation. A documentary credit adds the draft and the presentation period.
Solid wood packaging raises ISPM 15; plant material raises the phytosanitary certificate; a
CITES-listed species raises a permit at the top of the list, where it cannot be missed.

### 2. The four drafts

All four are computed from the same record, so **a quantity, a weight or a total cannot differ
between them** — which is the commonest reason a first-time exporter's documents are refused.

| Draft | What it is |
|---|---|
| **Commercial invoice** | A document you issue. Parties, references, transport, terms, line table, the build-up from the goods to the invoice value under your Incoterm, the total in figures **and in words**, and the declarations — including the GST export endorsement for the route you have chosen. |
| **Packing list** | A document you issue. Carton runs, per-run and total net/gross weight and CBM, shipping marks, and an **invoiced-against-packed reconciliation on its own face**. |
| **Certificate of origin — application data sheet** | *Not* a certificate. The answers the issuing body's form asks for, including the origin criterion when a preferential claim is being made, and what to attach. |
| **Shipping bill / export declaration — data sheet** | *Not* a declaration. The particulars your customs broker will ask you for, gathered from what you already typed, with the home-currency value at your exchange rate. |

Each draft prints, downloads as plain text, and is stamped **DRAFT** with the problems on its face
while anything does not add up.

### 3. The checks

Run before anything is printed, and split between what will be refused (**problem**) and what is
worth a look (**caution**):

- pieces packed per line must equal pieces invoiced;
- carton numbers must not overlap, and gaps are flagged;
- gross weight below net; missing weights or dimensions;
- HS codes: fewer than six digits is an error, six is a caution (the declaration wants the full
  national code), more than ten is flagged;
- **charges against the Incoterm** — freight on an FOB invoice inflates the value declared for
  export, and no freight under CFR understates it; insurance is the seller's obligation only under
  CIF and CIP; one of the four maritime-only terms on an air or courier shipment;
- GSTIN length and its PAN segment against the PAN; IEC length against the PAN;
- the invoice date against the Letter of Undertaking validity *you* entered, and the RCMC validity;
- an IEC not updated for over a year;
- Philippine shipments: TIN, Bureau of Customs client profile, PEZA reference for an ecozone locator;
- a preferential origin claim with no agreement or no criterion named;
- a documentary credit expiring before the shipment, or before the presentation period runs out;
- a CITES-listed shipment with no permit ticked as in hand.

## Who it's for

First-time craft exporters, artisan cooperatives, handicraft and handloom units in **India** and the
**Philippines** — the ones whose first order stalls not on the goods but on paperwork nobody warned
them about. It is just as useful on the fiftieth order, because the checks do not get bored.

## The named rules it implements

Every row names a real instrument or a real body. Where a fee, a validity or a deadline could not be
stated with confidence it is **a user-editable parameter labelled "check current rules"**, and the
tool's arithmetic follows your figure the moment you set one.

| Rule | Source | What the tool does with it |
|---|---|---|
| No person may export without an **Importer-Exporter Code (IEC)** | Foreign Trade (Development and Regulation) Act, 1992; the Foreign Trade Policy. Issued by the **DGFT** | Always required for India, at the top of the list with a long lead time. Length checked against the PAN. |
| An IEC is **updated electronically every year** or it is deactivated | A DGFT requirement; the window and the consequence are the DGFT's — **check current rules** | Records the date you last updated; flags an IEC more than a year old. The April–June window is a setting. |
| **AD code** registered at the port of export | Customs practice: the shipping bill is filed against it, and the bank reports realisation against it | Required for sea and air; a question for courier and post, where somebody else declares. |
| **Shipping bill** (vessel or aircraft), **bill of export** (land) | **Section 50 of the Customs Act, 1962** | The India declaration data sheet. By post it becomes a postal bill of export at a Foreign Post Office; by courier, a courier shipping bill filed by the authorised courier. |
| **Export declaration** lodged with the **Bureau of Customs** | **Customs Modernization and Tariff Act (Republic Act No. 10863)** | The Philippine declaration data sheet. |
| Bureau of Customs **Client Profile Registration System (CPRS)** accreditation | A declaration is lodged against an accredited client profile; the requirements, fees and validity are the Bureau's — **check current rules** | Required for the Philippines; checked before the drafts. |
| An export invoice carries the **prescribed export endorsement** | **Rule 46 of the Central Goods and Services Tax Rules, 2017** | Prints the endorsement for the route chosen — under a Letter of Undertaking, or on payment of integrated tax. With no GSTIN entered it prints none and says why. |
| Export **without payment of integrated tax** under a **Letter of Undertaking in Form GST RFD-11** | **Rule 96A of the CGST Rules, 2017**. Period and validity: **check current rules** | Raised when that route is chosen; the invoice date is checked against the LUT validity *you* enter. |
| **E-way bill** for the inland leg to the port | **Rule 138 of the CGST Rules, 2017**, read with each State's notification. The consignment-value threshold is not one national figure — **check current rules** | Raised for the domestic movement; no threshold is asserted. |
| **ISPM 15** — treated and marked wood packaging | International Standard for Phytosanitary Measures No. 15, **International Plant Protection Convention** | Raised by the *packaging* flag, not the goods flag: plywood and corrugated board are outside the standard. |
| **Phytosanitary certificate** | The **IPPC**: issued by the exporting country's national plant protection organisation. In the Philippines, the **Bureau of Plant Industry**, Department of Agriculture | Raised when the goods themselves are plant material. |
| **CITES export permit** | **Convention on International Trade in Endangered Species of Wild Fauna and Flora** | Required, statutory, first stage, longest lead time; and a blocking check when no permit is ticked, because it cannot be fixed after the goods leave. |
| Export of an **antiquity** is prohibited; registration and certification by the **Archaeological Survey of India** | **Antiquities and Art Treasures Act, 1972** | Raised when the goods are marked as possibly antique, with a blocking check. |
| **Certificate of origin** — non-preferential, from an authorised chamber or council; preferential, under a trade agreement's rules of origin | Not an export requirement of either market: it is the destination's or the buyer's. India's authorised agencies include the **Export Promotion Council for Handicrafts (EPCH)** and the **Handloom Export Promotion Council (HEPC)** | Builds the application data sheet, with the origin criterion when a preference is claimed. |
| **RCMC** from an export promotion council | The Foreign Trade Policy: held by an exporter seeking a benefit under the Policy | Recommended, with its validity checked against the invoice date. Which council registers your line is a **different tool's job** — see below. |
| **Insurance** under **CIF** and **CIP**: minimum cover Institute Cargo Clauses (C) and (A) | Incoterms 2020. Which edition your contract names is yours to confirm | Required only under those two terms; recommended under every other, and the premium is kept out of the invoice value where the term does not put it there. |
| **UCP 600** presentation period where a credit is silent: 21 calendar days after shipment, never later than the expiry | The credit itself governs; read your own | A setting. The shipment date, the presentation period and the credit expiry are checked against each other. |
| **eBRC**, and the bank closing the shipping bill in **EDPMS**; the **realisation period** | FEMA, 1999. For an export **from 1 October 2026**: **Foreign Exchange Management (Export and Import of Goods and Services) Regulations, 2026 (FEMA 23(R)/2026-RB)**, regulation 5 — **9 months** from shipment, **12 months** when invoiced or settled in rupees; the bank can extend. Source: <https://www.rbi.org.in/Scripts/NotificationUser.aspx?Id=13277> (in force 1 October 2026, read 22 December 2026). For an export **before 1 October 2026**: the Foreign Exchange Management (Export of Goods and Services) Regulations, 2015, under which the period depended on the date of export — the figure your bank confirms | The tool picks the period by the shipment date and the invoice currency, from three settings labelled "check current rules" (9 and 12 shipped for the 2026 Regulations; your own figure for earlier exports). One line on the declaration sheet and one requirement after the shipment. |
| **RoDTEP** end date | DGFT Notification 41/2026-27 (30 September 2026): RoDTEP continues to **31 December 2026**; CBIC Circular 55/2026-Customs (10 December 2026): the **Let Export Order date** decides. Sources: <https://taxguru.in/dgft/rodtep-scheme-extended-december-31-2026-dta-aa-sez-eou-exports.html>, <https://newsonair.gov.in/government-extends-rodtep-scheme-upto-31st-december-2026/>, <https://raspinternational.in/blog/rodtep-extended-december-2026/> (read 22 and 29 December 2026; no later extension found) | A shipment planned after 31 December 2026 is told "scheme validity not confirmed" on the scheme-claim row and the declaration sheet. Duty drawback is not affected. The tool holds no RoDTEP rate. |
| **Dangerous goods declaration** | IATA Dangerous Goods Regulations (air); IMDG Code (sea) | Raised when lacquer, solvent, an aerosol or a battery is in the pack. |
| **DENR** clearance for wood and forest products; **PhilFIDA** for Philippine fibres; **PEZA** for ecozone locators | The Department's, the Authority's and the Zone's own regimes — **check current rules** | Raised by the matching flag, naming the body and asking you to confirm what applies. |

**Tool conventions, not law:** the lead times that produce the "start by" dates (no authority in
either market publishes a service standard anyone could quote); the stage each document is grouped
into; the HS-code length thresholds; which checks are a problem and which a caution.

## Install & run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o first-export-documentation-kit .
./first-export-documentation-kit

# or run it straight from the source directory
go run .

# choose a different port or data file
./first-export-documentation-kit -addr 127.0.0.1:8137 -data ~/export-kit.json

# run the tests
go test ./...
```

Then open `http://127.0.0.1:8080/`. It binds to the loopback address, so it is not reachable from
your network unless you deliberately change `-addr`.

Start with **You & your numbers** — your business details, your registration numbers and the periods
you want the tool to use — then **Load the worked example** to see a filled-in order you can take
apart. Every number in the example is invented.

## Scope and accuracy — what it does **not** do

- **It files nothing.** The shipping bill and the export declaration are filed by a customs broker or
  a courier; the certificate of origin is issued by a chamber or a council. The tool prints the
  particulars they will ask you for and says so on the face of every sheet.
- **It does not know the destination's import requirements.** That is the other half of the problem
  and the tool says so plainly: ask your buyer what their customs needs on arrival.
- **It cannot see your goods.** Every product flag is a question you answer. A document it has not
  raised is one it was not asked about, never a finding that you do not need it.
- **It holds no fee table and no rate.** Not a certificate-of-origin fee, not a drawback or RoDTEP
  rate, not a scheme eligibility. Those are set by the issuing body or by a schedule, they change,
  and a stale number in a tool is worse than no number.
- **The realisation period is a setting, picked by date.** From 1 October 2026 the tool ships the 2026
  Regulations' 9 and 12 months as editable figures; for an earlier export it uses the figure you
  confirm with your bank. It does not track a bank's extension for a particular shipment, nor the
  date-of-sale rule for goods sent to a warehouse abroad. A sister tool in this catalogue once hardcoded
  a period that later changed; that is why none of these is a constant.
- **RoDTEP is judged by the planned shipment date.** The Let Export Order date decides; if it slips past
  31 December 2026 the scheme's validity is not confirmed, whatever the planned date said.
- **It does not verify a number is live.** It checks the shapes that have a published shape — GSTIN
  length and its PAN segment, IEC length — and says nothing about the rest.
- **It does not classify your goods.** It judges the *length* of an HS code; it will not tell you
  which code is right. Ask your broker, and look up your own eight-digit line.
- **No network, no accounts, no telemetry.** The interface is embedded in the binary, the tool binds
  to loopback, and it makes no outbound request of any kind. The portal addresses in the interface
  are plain text for you to copy into your own browser.

It is a planning and drafting aid. It is not legal advice, it is not a customs broker, and it is not
connected to any government system. Confirm every requirement, period and figure with the authority
named against it before you act on anything here.

## What other Open MSME tools do instead

Deliberate gaps — duplicating any of these would be two places for them to go out of date.

| Question | Tool |
|---|---|
| Which council registers my product line, and which RCMC do I need? | [rcmc-export-council-compass](https://sreenivas-sadhu-prabhakara.github.io/rcmc-export-council-compass/) |
| Which registrations, in which order, before my first shipment? | [first-export-onboarding-wizard-ph](https://sreenivas-sadhu-prabhakara.github.io/first-export-onboarding-wizard-ph/) |
| Is the money back in time, and is the shipping bill closed in EDPMS? | [export-proceeds-radar-edpms-ebrc](https://sreenivas-sadhu-prabhakara.github.io/export-proceeds-radar-edpms-ebrc/) |
| A garment order's proforma, invoice and packing list with style and size breakdowns | [apparel-export-document-pack-generator](https://sreenivas-sadhu-prabhakara.github.io/apparel-export-document-pack-generator/) |

## What it stores

One JSON file, at the path given by `-data`, printed when the tool starts and shown in the
interface. It holds your business details, your registration numbers, your buyers, your prices and
your ticks. It is written with owner-only permissions, and written atomically — to a temporary file
in the same directory, then renamed into place — so an interrupted write cannot corrupt what you
already had. Back it up by copying that one file.

Money is held in integer minor units throughout — cents, paise, centavos — and quantities in
thousandths. No binary float touches a price or a total, which is why the figures on the invoice, the
packing list and the declaration sheet are the same figures and not merely close.

## Licence

MIT. See [LICENSE](LICENSE).
