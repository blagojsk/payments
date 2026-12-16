package bankart_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/blagojsk/payments/golang/internal/fixtures"
	"github.com/blagojsk/payments/golang/payments"
	"github.com/blagojsk/payments/golang/payments/bankart"
)

// The schedule, options and incremental-authorization operations, asserted at the wire.

const clScheduleID = "SC-7d2f-41a0-9c6e-b815-03fa-5e27"

func TestClientSchedules(t *testing.T) {
	ctx := context.Background()

	t.Run("start posts to the start path and signs it", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.schedulePath("start")
		g.ok(http.MethodPost, path, fixtures.Bankart("schedule-start-success.json"))
		request := clMust(bankart.NewStartScheduleRequestBuilder("b28d4e6f10c3a597e2d4").
			Every(6, bankart.PeriodUnitMonth, clAmount("9.99"), "EUR").
			StartDateTime("2026-04-14T01:00:00+00:00").
			Build())

		response, err := g.client(t).StartSchedule(ctx, request)
		if err != nil {
			t.Fatalf("StartSchedule: %v", err)
		}

		recorded := g.only(t)
		clAssertBasicAuth(t, recorded)
		clAssertSignature(t, recorded, http.MethodPost, path)

		body := clJSON(t, recorded.Body)
		clWantText(t, body, "b28d4e6f10c3a597e2d4", "registrationUuid")
		clWantText(t, body, "9.99", "amount") // a JSON string: amounts are strings on the wire
		if got := clNumber(t, body, "periodLength"); got != "6" {
			t.Errorf("periodLength = %s, want the number 6", got)
		}
		clWantText(t, body, "MONTH", "periodUnit")
		clWantText(t, body, "2026-04-14T01:00:00+00:00", "startDateTime")

		if !response.Success || response.ScheduleID != clScheduleID ||
			response.OldStatus != bankart.ScheduleNonExisting || response.NewStatus != bankart.ScheduleActive {
			t.Errorf("response = %+v", response)
		}
		if registration, ok := response.Registration(); !ok || registration != "b28d4e6f10c3a597e2d4" {
			t.Errorf("Registration = %q, %v", registration, ok)
		}
	})

	t.Run("update carries the schedule id in the path", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.schedulePath(clScheduleID + "/update")
		g.ok(http.MethodPost, path, fixtures.Bankart("schedule-start-success.json"))
		request := clMust(bankart.UpdateScheduleRequestOfAmount(clAmount("19.99")))

		if _, err := g.client(t).UpdateSchedule(ctx, clScheduleID, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.URI != path {
			t.Errorf("URI = %q, want %q", recorded.URI, path)
		}
		if want := `{"amount":"19.99"}`; string(recorded.Body) != want {
			t.Errorf("body = %s, want %s", recorded.Body, want)
		}
		clAssertSignature(t, recorded, http.MethodPost, path)
	})

	t.Run("get is the only schedule operation without a body", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.schedulePath(clScheduleID + "/get")
		g.ok(http.MethodGet, path, fixtures.Bankart("schedule-get-active.json"))

		response, err := g.client(t).ShowSchedule(ctx, clScheduleID)
		if err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.Method != http.MethodGet || recorded.URI != path {
			t.Errorf("request = %s %s", recorded.Method, recorded.URI)
		}
		if len(recorded.Body) != 0 {
			t.Errorf("a GET carries the body %q", recorded.Body)
		}
		clAssertSignature(t, recorded, http.MethodGet, path)
		clAssertBasicAuth(t, recorded)
		if response.NewStatus != bankart.ScheduleActive {
			t.Errorf("NewStatus = %q", response.NewStatus)
		}
		if response.ScheduledAt != "2026-04-14T09:00:00+00:00" {
			t.Errorf("ScheduledAt = %q", response.ScheduledAt)
		}
	})

	t.Run("pause and cancel send an empty object, which is the only body their schema permits", func(t *testing.T) {
		g := clNewGateway(t)
		pausePath := g.schedulePath(clScheduleID + "/pause")
		g.ok(http.MethodPost, pausePath, fixtures.Bankart("schedule-paused.json"))

		paused, err := g.client(t).PauseSchedule(ctx, clScheduleID)
		if err != nil {
			t.Fatal(err)
		}
		if paused.NewStatus != bankart.SchedulePaused {
			t.Errorf("pause: NewStatus = %q", paused.NewStatus)
		}
		recorded := g.only(t)
		if string(recorded.Body) != "{}" {
			t.Errorf("pause body = %q", recorded.Body)
		}
		clAssertSignature(t, recorded, http.MethodPost, pausePath)

		g.reset()
		cancelPath := g.schedulePath(clScheduleID + "/cancel")
		g.ok(http.MethodPost, cancelPath, fixtures.Bankart("schedule-cancelled.json"))

		cancelled, err := g.client(t).CancelSchedule(ctx, clScheduleID)
		if err != nil {
			t.Fatal(err)
		}
		if cancelled.NewStatus != bankart.ScheduleCancelled {
			t.Errorf("cancel: NewStatus = %q", cancelled.NewStatus)
		}
		recorded = g.only(t)
		if string(recorded.Body) != "{}" {
			t.Errorf("cancel body = %q", recorded.Body)
		}
		clAssertSignature(t, recorded, http.MethodPost, cancelPath)
	})

	t.Run("continue posts the date", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.schedulePath(clScheduleID + "/continue")
		g.ok(http.MethodPost, path, fixtures.Bankart("schedule-continued.json"))
		request := clMust(bankart.NewContinueScheduleRequest("2026-04-14T01:00:00+00:00"))

		response, err := g.client(t).ContinueSchedule(ctx, clScheduleID, request)
		if err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if want := `{"continueDateTime":"2026-04-14T01:00:00+00:00"}`; string(recorded.Body) != want {
			t.Errorf("body = %s, want %s", recorded.Body, want)
		}
		clAssertSignature(t, recorded, http.MethodPost, path)
		if response.OldStatus != bankart.SchedulePaused || response.NewStatus != bankart.ScheduleActive {
			t.Errorf("statuses = %q -> %q", response.OldStatus, response.NewStatus)
		}
	})

	t.Run("a schedule failure comes back as a response, not as an error", func(t *testing.T) {
		g := clNewGateway(t)
		g.ok(http.MethodPost, g.schedulePath(clScheduleID+"/pause"), fixtures.Bankart("schedule-error-7070.json"))

		response, err := g.client(t).PauseSchedule(ctx, clScheduleID)

		// Raising here would discard oldStatus/newStatus, which is the only thing that makes 7070 (a status
		// that does not allow the operation) actionable.
		if err != nil {
			t.Fatalf("PauseSchedule: %v", err)
		}
		if !response.IsError() {
			t.Error("the response does not report an error")
		}
		if response.ErrorCode == nil || *response.ErrorCode != 7070 {
			t.Errorf("ErrorCode = %v, want 7070", response.ErrorCode)
		}
		if response.OldStatus != bankart.SchedulePaused {
			t.Errorf("OldStatus = %q", response.OldStatus)
		}
		if response.ErrorMessage != "Schedule status does not allow this operation" {
			t.Errorf("ErrorMessage = %q", response.ErrorMessage)
		}
	})

	t.Run("a schedule id the gateway does not know comes back as a response too", func(t *testing.T) {
		g := clNewGateway(t)
		g.ok(http.MethodGet, g.schedulePath(clScheduleID+"/get"), fixtures.Bankart("schedule-error-7040.json"))

		response, err := g.client(t).ShowSchedule(ctx, clScheduleID)

		if err != nil {
			t.Fatalf("ShowSchedule: %v", err)
		}
		if !response.IsError() || response.ErrorCode == nil || *response.ErrorCode != 7040 {
			t.Errorf("response = %+v", response)
		}
	})

	t.Run("the schedule id is path encoded", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.schedulePath("SC%20WITH%20SPACES/get")
		g.ok(http.MethodGet, path, fixtures.Bankart("schedule-get-active.json"))

		if _, err := g.client(t).ShowSchedule(ctx, "SC WITH SPACES"); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.URI != path {
			t.Errorf("URI = %q, want %q", recorded.URI, path)
		}
		clAssertSignature(t, recorded, http.MethodGet, path)
	})

	t.Run("a schedule id with a slash cannot escape its path segment", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.schedulePath("..%2Fupdate/get")
		g.ok(http.MethodGet, path, fixtures.Bankart("schedule-get-active.json"))

		if _, err := g.client(t).ShowSchedule(ctx, "../update"); err != nil {
			t.Fatal(err)
		}

		if got := g.only(t).URI; got != path {
			t.Errorf("URI = %q, want %q", got, path)
		}
	})

	t.Run("start refuses an invalid request before sending anything", func(t *testing.T) {
		g := clNewGateway(t)

		overPrecise := clAmount("1.2345")

		if _, err := g.client(t).StartSchedule(ctx, bankart.StartScheduleRequest{}); !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("StartSchedule with no registrationUuid: err = %v", err)
		}
		if _, err := g.client(t).UpdateSchedule(ctx, clScheduleID, bankart.UpdateScheduleRequest{Amount: &overPrecise}); !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("UpdateSchedule with four decimals: err = %v", err)
		}
		if _, err := g.client(t).ContinueSchedule(ctx, clScheduleID, bankart.ContinueScheduleRequest{}); !errors.Is(err, payments.ErrInvalidArgument) {
			t.Errorf("ContinueSchedule with no date: err = %v", err)
		}
		g.noRequests(t)
	})

	// ------------------------------------------------------------------ embedded schedule

	t.Run("a debit-with-register carries the schedule inline", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("debit", `{"success":true,"uuid":"u","returnType":"FINISHED"}`)
		schedule := clMust(bankart.ScheduleEvery(1, bankart.PeriodUnitMonth, clAmount("9.99"), "EUR")).
			StartingAt("2026-04-14T01:00:00+00:00")
		payByLink := clMust(bankart.NewPayByLinkByEmail(clIntPtr(5)))
		request := clMust(bankart.NewPaymentRequestBuilder("tx-1", clAmount("9.99"), "EUR").
			WithRegister(true).
			Schedule(schedule).
			PayByLink(payByLink).
			Build())

		if _, err := g.client(t).Debit(ctx, request); err != nil {
			t.Fatal(err)
		}

		body := clJSON(t, g.only(t).Body)
		if !clBool(t, body, "withRegister") {
			t.Error("withRegister is not true")
		}
		clWantText(t, body, "MONTH", "schedule", "periodUnit")
		if got := clNumber(t, body, "schedule", "periodLength"); got != "1" {
			t.Errorf("schedule.periodLength = %s", got)
		}
		clWantText(t, body, "9.99", "schedule", "amount")
		clWantText(t, body, "2026-04-14T01:00:00+00:00", "schedule", "startDateTime")
		if !clBool(t, body, "payByLink", "sendByEmail") {
			t.Error("payByLink.sendByEmail is not true")
		}
		if got := clNumber(t, body, "payByLink", "expirationInMinute"); got != "5" {
			t.Errorf("payByLink.expirationInMinute = %s", got)
		}
	})

	t.Run("register carries an embedded schedule too", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("register", `{"success":true,"uuid":"u","returnType":"FINISHED"}`)
		request := clMust(bankart.NewRegisterRequestBuilder("tx-2").
			Schedule(clMust(bankart.ScheduleEvery(1, bankart.PeriodUnitYear, clAmount("99.00"), "EUR"))).
			PayByLink(clMust(bankart.NewPayByLinkWithoutEmail(nil))).
			Build())

		if _, err := g.client(t).Register(ctx, request); err != nil {
			t.Fatal(err)
		}

		body := clJSON(t, g.only(t).Body)
		clWantText(t, body, "YEAR", "schedule", "periodUnit")
		if clBool(t, body, "payByLink", "sendByEmail") {
			t.Error("payByLink.sendByEmail is true")
		}
		if clHas(body, "payByLink", "expirationInMinute") {
			t.Error("payByLink carries an expirationInMinute that was not set")
		}
	})

	// ------------------------------------------------------------------ incremental authorization

	t.Run("incremental authorization posts to its own path", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("incrementalAuthorization", `{"success":true,"uuid":"u-inc","returnType":"FINISHED"}`)
		request := clMust(bankart.NewIncrementalAuthorizationRequestBuilder("tx-3", "bcdef23456bcdef23456", clAmount("5.00"), "EUR").
			ReferenceSchemeLifecycleIdentifier("LC-1").
			AdditionalID1("a1").AdditionalID2("a2").
			ExtraData(map[string]string{"k": "v"}).
			MerchantMetaData("m").
			RedirectURLs("https://e/s", "https://e/c", "https://e/e", "https://e/cb").
			Description("Extra night").
			TransactionIndicator(bankart.IndicatorCardOnFile).
			Language("en").
			Build())

		if _, err := g.client(t).IncrementalAuthorization(ctx, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		clAssertSignature(t, recorded, http.MethodPost, g.transactionPath("incrementalAuthorization"))
		body := clJSON(t, recorded.Body)
		clWantText(t, body, "tx-3", "merchantTransactionId")
		clWantText(t, body, "bcdef23456bcdef23456", "referenceUuid")
		clWantText(t, body, "5.00", "amount")
		clWantText(t, body, "LC-1", "referenceSchemeLifecycleIdentifier")
		clWantText(t, body, "CARDONFILE", "transactionIndicator")
		clWantText(t, body, "https://e/cb", "callbackUrl")
		clWantText(t, body, "Extra night", "description")
		clWantText(t, body, "en", "language")
		clWantText(t, body, "v", "extraData", "k")
		clWantText(t, body, "a1", "additionalId1")
		clWantText(t, body, "a2", "additionalId2")
	})

	t.Run("incremental authorization has a shorthand", func(t *testing.T) {
		g := clNewGateway(t)
		g.stubTransaction("incrementalAuthorization", `{"success":true,"uuid":"u-inc","returnType":"FINISHED"}`)
		request := clMust(bankart.NewIncrementalAuthorizationRequest("tx-4", "ref", clAmount("1.00"), "EUR"))

		if _, err := g.client(t).IncrementalAuthorization(ctx, request); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if clHas(clJSON(t, recorded.Body), "description") {
			t.Errorf("the shorthand carries a description: %s", recorded.Body)
		}
		want := `{"merchantTransactionId":"tx-4","referenceUuid":"ref","amount":"1.00","currency":"EUR"}`
		if string(recorded.Body) != want {
			t.Errorf("body = %s, want %s", recorded.Body, want)
		}
	})

	// ------------------------------------------------------------------ options

	t.Run("the options identifier is a path segment, never a body field", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.optionsPath("bankList")
		g.ok(http.MethodPost, path, fixtures.Bankart("options-map.json"))

		response, err := g.client(t).Options(ctx, "bankList", bankart.OptionsRequestOf(map[string]any{"firstParam": "firstValue"}))
		if err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		if recorded.URI != path {
			t.Errorf("URI = %q, want %q", recorded.URI, path)
		}
		clAssertSignature(t, recorded, http.MethodPost, path)
		body := clJSON(t, recorded.Body)
		if clHas(body, "optionsName") || clHas(body, "identifier") {
			t.Errorf("the options name leaked into the body: %s", recorded.Body)
		}
		clWantText(t, body, "firstValue", "parameters", "firstParam")

		want := []bankart.Option{
			{Key: "bank1", Value: "First Example Bank"}, {Key: "bank2", Value: "Second Example Bank"},
			{Key: "bank3", Value: "Third Example Bank"}, {Key: "bank4", Value: "Fourth Example Bank"},
		}
		if !response.Success || !reflect.DeepEqual(response.Options, want) {
			t.Errorf("response = %+v, want options %v", response, want)
		}
	})

	t.Run("options parses both the map the example sends and the array the schema declares", func(t *testing.T) {
		g := clNewGateway(t)
		g.ok(http.MethodPost, g.optionsPath("bankList"), fixtures.Bankart("options-array.json"))

		response, err := g.client(t).Options(ctx, "bankList", bankart.OptionsRequestEmpty())
		if err != nil {
			t.Fatal(err)
		}

		want := []bankart.Option{{Key: "bank1", Value: "First Example Bank"}, {Key: "bank2", Value: "Second Example Bank"}}
		if !reflect.DeepEqual(response.Options, want) {
			t.Errorf("Options = %v, want %v", response.Options, want)
		}
		if want := `{"parameters":{}}`; string(g.only(t).Body) != want {
			t.Errorf("body = %s, want %s", g.only(t).Body, want)
		}
	})

	t.Run("options reports its failure under either spelling", func(t *testing.T) {
		g := clNewGateway(t)
		g.ok(http.MethodPost, g.optionsPath("bankList"), fixtures.Bankart("options-error.json"))

		response, err := g.client(t).Options(ctx, "bankList", bankart.OptionsRequestEmpty())
		if err != nil {
			t.Fatal(err)
		}

		if response.Success || len(response.Options) != 0 {
			t.Errorf("response = %+v", response)
		}
		if failure, ok := response.Failure(); !ok || failure != "Unknown option identifier 'unknownOption'." {
			t.Errorf("Failure = %q, %v", failure, ok)
		}
		if failure, ok := (bankart.OptionsResponse{Error: "declared spelling"}).Failure(); !ok || failure != "declared spelling" {
			t.Errorf("declared spelling: Failure = %q, %v", failure, ok)
		}
		if failure, ok := (bankart.OptionsResponse{Success: true}).Failure(); ok {
			t.Errorf("a success reports the failure %q", failure)
		}
	})

	t.Run("options tolerates an options field that is neither shape", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.optionsPath("bankList")
		g.ok(http.MethodPost, path, `{"success":true,"options":"unexpected"}`)

		response, err := g.client(t).Options(ctx, "bankList", bankart.OptionsRequestEmpty())
		if err != nil {
			t.Fatal(err)
		}
		if len(response.Options) != 0 {
			t.Errorf("Options = %v, want none", response.Options)
		}

		g.reset()
		g.ok(http.MethodPost, path, `{"success":true,"options":null}`)

		response, err = g.client(t).Options(ctx, "bankList", bankart.OptionsRequestEmpty())
		if err != nil {
			t.Fatal(err)
		}
		if len(response.Options) != 0 {
			t.Errorf("Options = %v, want none", response.Options)
		}
	})

	t.Run("the options name is path encoded", func(t *testing.T) {
		g := clNewGateway(t)
		path := g.optionsPath("bank%20list%2Fv2")
		g.ok(http.MethodPost, path, fixtures.Bankart("options-map.json"))

		if _, err := g.client(t).Options(ctx, "bank list/v2", bankart.OptionsRequestEmpty()); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		clAssertSignature(t, recorded, http.MethodPost, path)
	})

	t.Run("options sends Basic auth and the signature even though the endpoint needs neither", func(t *testing.T) {
		g := clNewGateway(t)
		g.ok(http.MethodPost, g.optionsPath("bankList"), fixtures.Bankart("options-map.json"))

		if _, err := g.client(t).Options(ctx, "bankList", bankart.OptionsRequestEmpty()); err != nil {
			t.Fatal(err)
		}

		recorded := g.only(t)
		clAssertBasicAuth(t, recorded)
		if recorded.Header.Get("X-Signature") == "" {
			t.Error("no X-Signature")
		}
	})
}
