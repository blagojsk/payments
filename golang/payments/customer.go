package payments

// Customer is the buyer, in the few fields every provider modelled here understands.
//
// Deliberately thin. Widening it to the union of every provider's fields would put fields on the SPI that most
// adapters must silently drop, which reads at the call site exactly like a field that works. A caller who needs
// a provider's richer customer builds that provider's request directly; the adapter's own types stay reachable
// below the SPI.
//
// Every field is optional; an empty one is absent.
type Customer struct {
	// Reference is the caller's own identifier for this buyer, echoed back where a provider supports it.
	Reference string
	Email     string
	// Name is the buyer's full name as one string, because the providers disagree on splitting it.
	Name string
	// CountryCode is ISO 3166-1 alpha-2, upper case.
	CountryCode string
	// VATNumber is the buyer's VAT identification number, for a business buyer.
	VATNumber string
}

// CustomerWithEmail is the common case: a buyer known by an email address alone.
func CustomerWithEmail(email string) Customer { return Customer{Email: email} }

// CustomerBuilder builds a [Customer] field by field.
type CustomerBuilder struct{ c Customer }

// NewCustomerBuilder starts an empty customer.
func NewCustomerBuilder() *CustomerBuilder { return &CustomerBuilder{} }

// Reference sets [Customer.Reference].
func (b *CustomerBuilder) Reference(v string) *CustomerBuilder { b.c.Reference = v; return b }

// Email sets [Customer.Email].
func (b *CustomerBuilder) Email(v string) *CustomerBuilder { b.c.Email = v; return b }

// Name sets [Customer.Name].
func (b *CustomerBuilder) Name(v string) *CustomerBuilder { b.c.Name = v; return b }

// CountryCode sets [Customer.CountryCode].
func (b *CustomerBuilder) CountryCode(v string) *CustomerBuilder { b.c.CountryCode = v; return b }

// VATNumber sets [Customer.VATNumber].
func (b *CustomerBuilder) VATNumber(v string) *CustomerBuilder { b.c.VATNumber = v; return b }

// Build returns the customer.
func (b *CustomerBuilder) Build() Customer { return b.c }
