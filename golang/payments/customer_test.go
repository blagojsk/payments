package payments_test

import (
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

func TestCustomer(t *testing.T) {
	coreRun(t, "CustomerWithEmail sets only the email", func(t *testing.T) {
		customer := payments.CustomerWithEmail("buyer@example.com")
		coreEqual(t, "Email", customer.Email, "buyer@example.com")
		coreEqual(t, "Reference", customer.Reference, "")
		coreEqual(t, "Name", customer.Name, "")
		coreEqual(t, "CountryCode", customer.CountryCode, "")
		coreEqual(t, "VATNumber", customer.VATNumber, "")
	})

	coreRun(t, "the builder sets every field", func(t *testing.T) {
		customer := payments.NewCustomerBuilder().
			Reference("cust-1").
			Email("buyer@example.com").
			Name("Buyer Name").
			CountryCode("MK").
			VATNumber("MK1234567").
			Build()

		coreEqual(t, "Reference", customer.Reference, "cust-1")
		coreEqual(t, "Email", customer.Email, "buyer@example.com")
		coreEqual(t, "Name", customer.Name, "Buyer Name")
		coreEqual(t, "CountryCode", customer.CountryCode, "MK")
		coreEqual(t, "VATNumber", customer.VATNumber, "MK1234567")
	})

	coreRun(t, "an empty builder yields a customer with every field absent", func(t *testing.T) {
		coreEqual(t, "customer", payments.NewCustomerBuilder().Build(), payments.Customer{})
	})
}
