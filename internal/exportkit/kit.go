package exportkit

import (
	"fmt"
	"sort"
	"strings"
)

// Kit is everything the tool holds: the exporter's own details and
// registration numbers, typed once, the figures they have set, and the
// shipments. The exporter's side is shared across shipments because it does
// not change between orders, and re-keying an IEC or a bank's SWIFT code onto
// every document is exactly where a wrong digit comes from.
type Kit struct {
	Exporter      Party         `json:"exporter"`
	Registrations Registrations `json:"registrations"`
	Params        Params        `json:"params"`
	Shipments     []Shipment    `json:"shipments"`
}

// New is an empty kit with the shipped parameters.
func New() *Kit {
	return &Kit{Params: DefaultParams(), Shipments: []Shipment{}}
}

// Normalise puts a loaded or hand-edited kit into the one shape the rest of
// the package expects.
func (k *Kit) Normalise() {
	k.Exporter.normalise()
	k.Registrations.normalise()
	k.Params.Normalise()
	if k.Shipments == nil {
		k.Shipments = []Shipment{}
	}
	if len(k.Shipments) > MaxShipments {
		k.Shipments = k.Shipments[:MaxShipments]
	}
	for i := range k.Shipments {
		k.Shipments[i].Normalise()
	}
	sort.SliceStable(k.Shipments, func(i, j int) bool {
		a, b := k.Shipments[i], k.Shipments[j]
		// Newest invoice first, because that is the one being worked on.
		if !a.InvoiceDate.Equal(b.InvoiceDate) {
			return b.InvoiceDate.Before(a.InvoiceDate)
		}
		return a.Ref < b.Ref
	})
}

// Find returns a shipment by its reference, carrying the kit's registrations.
func (k *Kit) Find(ref string) (Shipment, bool) {
	ref = strings.TrimSpace(ref)
	for _, s := range k.Shipments {
		if strings.EqualFold(s.Ref, ref) {
			return s.WithRegistrations(k.Registrations), true
		}
	}
	return Shipment{}, false
}

// Put saves a shipment, replacing the one with the same reference. The
// reference is the key: saving under a reference that already exists is how
// an edit is made.
func (k *Kit) Put(s Shipment) (Shipment, error) {
	s.Normalise()
	if err := s.Validate(); err != nil {
		return Shipment{}, err
	}
	for i, existing := range k.Shipments {
		if strings.EqualFold(existing.Ref, s.Ref) {
			k.Shipments[i] = s
			k.Normalise()
			saved, _ := k.Find(s.Ref)
			return saved, nil
		}
	}
	if len(k.Shipments) >= MaxShipments {
		return Shipment{}, fmt.Errorf("this tool holds at most %d shipments; delete one you have finished with", MaxShipments)
	}
	k.Shipments = append(k.Shipments, s)
	k.Normalise()
	saved, _ := k.Find(s.Ref)
	return saved, nil
}

// Remove deletes a shipment by reference, reporting whether there was one.
func (k *Kit) Remove(ref string) bool {
	ref = strings.TrimSpace(ref)
	for i, s := range k.Shipments {
		if strings.EqualFold(s.Ref, ref) {
			k.Shipments = append(k.Shipments[:i], k.Shipments[i+1:]...)
			return true
		}
	}
	return false
}

// Requirements is the document list for one shipment.
func (k *Kit) Requirements(ref string, asOf Date) ([]Requirement, error) {
	s, ok := k.Find(ref)
	if !ok {
		return nil, fmt.Errorf("there is no shipment with the reference %q in this kit", ref)
	}
	return Requirements(s, k.Registrations, k.Params, asOf), nil
}

// Checks is the consistency report for one shipment.
func (k *Kit) Checks(ref string, asOf Date) ([]Check, error) {
	s, ok := k.Find(ref)
	if !ok {
		return nil, fmt.Errorf("there is no shipment with the reference %q in this kit", ref)
	}
	return Checks(s, k.Registrations, k.Params, asOf), nil
}

// Drafts builds every document the tool generates for one shipment.
func (k *Kit) Drafts(ref string, asOf Date) ([]Draft, error) {
	s, ok := k.Find(ref)
	if !ok {
		return nil, fmt.Errorf("there is no shipment with the reference %q in this kit", ref)
	}
	checks := Checks(s, k.Registrations, k.Params, asOf)
	return BuildDrafts(s, k.Exporter, k.Registrations, k.Params, checks), nil
}
