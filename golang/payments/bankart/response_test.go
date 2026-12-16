package bankart

import (
	"errors"
	"testing"

	"github.com/blagojsk/payments/golang/payments"
)

// The helpers on the response types. Reading them is covered in codec_read_test.go; this is what a caller does
// with what was read.

func TestTransactionResponseHelpers(t *testing.T) {
	t.Run("an error return type or an unsuccessful response is an error", func(t *testing.T) {
		respEqual(t, "ERROR", TransactionResponse{Success: true, ReturnType: ReturnError}.IsError(), true)
		respEqual(t, "unsuccessful", TransactionResponse{ReturnType: ReturnFinished}.IsError(), true)
		respEqual(t, "finished", TransactionResponse{Success: true, ReturnType: ReturnFinished}.IsError(), false)
	})

	t.Run("only a REDIRECT return type is a redirect", func(t *testing.T) {
		respEqual(t, "REDIRECT", TransactionResponse{ReturnType: ReturnRedirect}.IsRedirect(), true)
		respEqual(t, "FINISHED", TransactionResponse{ReturnType: ReturnFinished}.IsRedirect(), false)
	})

	t.Run("the remaining amount renders each scalar kind as text", func(t *testing.T) {
		cases := map[string]string{
			`{"remainingAmount":"5.00"}`: "5.00",
			`{"remainingAmount":5.50}`:   "5.50",
			`{"remainingAmount":true}`:   "true",
			`{"remainingAmount":false}`:  "false",
			`{"remainingAmount":[1,2]}`:  "[1,2]",
		}
		for extra, want := range cases {
			got, ok := respTransaction(t, `{"extraData":`+extra+`}`).RemainingAmount()
			respEqual(t, extra+" present", ok, true)
			respEqual(t, extra, got, want)
		}
	})

	t.Run("the remaining amount is absent when missing or null", func(t *testing.T) {
		for _, body := range []string{`{}`, `{"extraData":{}}`, `{"extraData":{"remainingAmount":null}}`} {
			_, ok := respTransaction(t, body).RemainingAmount()
			respEqual(t, body, ok, false)
		}
	})
}

func TestScheduleResponseHelpers(t *testing.T) {
	t.Run("an unsuccessful response is an error", func(t *testing.T) {
		respEqual(t, "unsuccessful", ScheduleResponse{}.IsError(), true)
		respEqual(t, "successful", ScheduleResponse{Success: true}.IsError(), false)
	})

	t.Run("no registration under either spelling is absent", func(t *testing.T) {
		_, ok := ScheduleResponse{}.Registration()

		respEqual(t, "present", ok, false)
	})
}

func TestRedirectResult(t *testing.T) {
	response := TransactionResponse{
		UUID: "u", PurchaseID: "p", PaymentMethod: "Creditcard",
		RedirectURL: "https://pay.example/x", RedirectType: RedirectIframe,
	}

	t.Run("takes the redirect out of a response", func(t *testing.T) {
		result, err := NewRedirectResult(response)

		respEqual(t, "error", err, nil)
		respEqual(t, "result", result, RedirectResult{
			RedirectURL: "https://pay.example/x", RedirectType: RedirectIframe, UUID: "u", PurchaseID: "p",
			PaymentMethod: "Creditcard",
		})
		respEqual(t, "IsIframe", result.IsIframe(), true)
	})

	t.Run("a full-page redirect is not an iframe", func(t *testing.T) {
		response.RedirectType = RedirectFullPage
		result, _ := NewRedirectResult(response)

		respEqual(t, "IsIframe", result.IsIframe(), false)
	})

	t.Run("refuses a response with no redirect url", func(t *testing.T) {
		for _, url := range []string{"", "   "} {
			response.RedirectURL = url
			_, err := NewRedirectResult(response)

			if !errors.Is(err, payments.ErrInvalidArgument) {
				t.Errorf("redirectUrl %q: error %v does not match ErrInvalidArgument", url, err)
			}
		}
	})
}

func TestReturnDataVariants(t *testing.T) {
	t.Run("every variant answers its discriminator", func(t *testing.T) {
		cases := []struct {
			variant ReturnData
			want    string
		}{
			{CardData{Kind: "cardData"}, "cardData"},
			{ReturnPhoneData{Kind: "phoneData"}, "phoneData"},
			{ReturnIbanData{Kind: "ibanData"}, "ibanData"},
			{ReturnWalletData{Kind: "walletData"}, "walletData"},
		}
		for _, c := range cases {
			c.variant.returnData()
			respEqual(t, c.want+" Type()", c.variant.Type(), c.want)
		}
	})
}
