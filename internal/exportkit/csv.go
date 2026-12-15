package exportkit

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// Two CSVs come out of this tool: the document list, to send to whoever is
// chasing the paperwork, and the packing list, because a forwarder will ask
// for it in a spreadsheet. Nothing comes in: the shipment is typed in the
// tool, where it can be checked as it is typed, and an import would have to
// re-validate every field anyway.

// WriteRequirementsCSV writes the document list.
func WriteRequirementsCSV(w io.Writer, ref string, reqs []Requirement) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"shipment", "stage", "status", "statutory", "in hand", "document", "issued by",
		"start by", "late", "lead days", "why", "what the requirement rests on",
	}); err != nil {
		return err
	}
	for _, req := range reqs {
		if err := out.Write([]string{
			ref,
			req.Stage.Label(),
			string(req.Status),
			boolCell(req.Statutory),
			boolCell(req.Held),
			req.Name,
			req.Issuer,
			req.StartBy.String(),
			boolCell(req.Late),
			fmt.Sprintf("%d", req.LeadDays),
			req.Why,
			req.Basis,
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// WritePackingCSV writes the carton runs, one row per run, with a totals row.
func WritePackingCSV(w io.Writer, s Shipment) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{
		"invoice", "carton from", "carton to", "cartons", "line", "description", "hs code",
		"per carton", "quantity", "unit", "net kg", "gross kg",
		"length cm", "width cm", "height cm", "cbm", "marks",
	}); err != nil {
		return err
	}
	for _, pkg := range s.Packages {
		description, hs, unit := "", "", ""
		if line, ok := s.Line(pkg.LineNo); ok {
			description, hs, unit = line.Description, line.HSCode, line.Unit
		}
		if err := out.Write([]string{
			s.InvoiceNo,
			fmt.Sprintf("%d", pkg.FromCarton),
			fmt.Sprintf("%d", pkg.ToCarton),
			fmt.Sprintf("%d", pkg.Count()),
			fmt.Sprintf("%d", pkg.LineNo),
			description,
			hs,
			FormatDecimal(pkg.QtyEach, QtyPlaces, false),
			FormatDecimal(pkg.TotalQty(), QtyPlaces, false),
			unit,
			kgPlain(pkg.TotalNetGrams()),
			kgPlain(pkg.TotalGrossGrams()),
			FormatDecimal(pkg.LengthMM, 1, false),
			FormatDecimal(pkg.WidthMM, 1, false),
			FormatDecimal(pkg.HeightMM, 1, false),
			cbm(pkg.TotalVolumeCubicMM()),
			pkg.Marks,
		}); err != nil {
			return err
		}
	}
	if err := out.Write([]string{
		s.InvoiceNo, "", "", fmt.Sprintf("%d", s.TotalCartons()), "", "TOTAL", "", "", "", "",
		kgPlain(s.TotalNetGrams()), kgPlain(s.TotalGrossGrams()), "", "", "",
		cbm(s.TotalVolumeCubicMM()), strings.TrimSpace(s.MarksAndNumbers),
	}); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// WriteDraftText writes a draft as plain text, which is what gets copied into
// an email to a broker or a forwarder. The same numbers, no layout.
func WriteDraftText(w io.Writer, d Draft) error {
	var b strings.Builder
	b.WriteString(strings.ToUpper(d.Title))
	b.WriteString("\n")
	if d.Stamp != "" {
		b.WriteString(d.Stamp + " — the problems listed below are unresolved\n")
	}
	b.WriteString(strings.Repeat("=", 72) + "\n\n")
	for _, problem := range d.Problems {
		b.WriteString("  ! " + problem + "\n")
	}
	if len(d.Problems) > 0 {
		b.WriteString("\n")
	}
	for _, block := range d.Blocks {
		b.WriteString(block.Heading + "\n")
		for _, pair := range block.Pairs {
			value := strings.ReplaceAll(pair.Value, "\n", "\n"+strings.Repeat(" ", 36))
			b.WriteString(fmt.Sprintf("  %-32s %s\n", pair.Label, value))
		}
		b.WriteString("\n")
	}
	for _, table := range d.Tables {
		b.WriteString(table.Heading + "\n")
		labels := make([]string, 0, len(table.Columns))
		for _, column := range table.Columns {
			labels = append(labels, column.Label)
		}
		b.WriteString("  " + strings.Join(labels, " | ") + "\n")
		for _, row := range table.Rows {
			b.WriteString("  " + strings.Join(row, " | ") + "\n")
		}
		if len(table.Totals) > 0 {
			b.WriteString("  " + strings.Join(table.Totals, " | ") + "\n")
		}
		b.WriteString("\n")
	}
	for _, declaration := range d.Declarations {
		b.WriteString(declaration + "\n")
	}
	if len(d.Declarations) > 0 {
		b.WriteString("\n")
	}
	for _, note := range d.Notes {
		b.WriteString("Note: " + note + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func boolCell(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
