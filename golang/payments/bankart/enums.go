package bankart

import "strings"

// Every enum here is a string type whose value is the Java constant's name ("CREATE_PENDING"), so a switch reads
// like the Java one and String() is free. The empty value is Java's null: absent from the document. The wire
// spelling, where it differs from the name, comes from Wire(); an UNKNOWN constant has no wire spelling because
// it exists only to carry a value this library does not model.

// wireTable maps constants to their wire text for parseWire and wire.
type wireTable[E ~string] []struct {
	value E
	wire  string
}

func (t wireTable[E]) parse(text string, unknown E) E {
	for _, entry := range t {
		if entry.value != unknown && strings.EqualFold(entry.wire, text) {
			return entry.value
		}
	}
	return unknown
}

func (t wireTable[E]) spell(value E) string {
	for _, entry := range t {
		if entry.value == value {
			return entry.wire
		}
	}
	return ""
}

// RedirectType is how the hosted page should be shown.
type RedirectType string

// The redirect types.
const (
	RedirectIframe   RedirectType = "IFRAME"
	RedirectFullPage RedirectType = "FULLPAGE"
	RedirectThreeDS  RedirectType = "THREE_DS"
	RedirectUnknown  RedirectType = "UNKNOWN"
)

var redirectTypes = wireTable[RedirectType]{
	{RedirectIframe, "iframe"}, {RedirectFullPage, "fullpage"}, {RedirectThreeDS, "3ds"}, {RedirectUnknown, ""},
}

// ParseRedirectType reads the wire text case-insensitively; anything unrecognised, including "", is
// [RedirectUnknown].
func ParseRedirectType(text string) RedirectType { return redirectTypes.parse(text, RedirectUnknown) }

// Wire is the text the gateway uses.
func (t RedirectType) Wire() string { return redirectTypes.spell(t) }

// ReturnType is what the gateway answered a transaction with.
type ReturnType string

// The return types.
const (
	ReturnFinished ReturnType = "FINISHED"
	ReturnRedirect ReturnType = "REDIRECT"
	ReturnHTML     ReturnType = "HTML"
	ReturnPending  ReturnType = "PENDING"
	ReturnError    ReturnType = "ERROR"
	ReturnUnknown  ReturnType = "UNKNOWN"
)

var returnTypes = wireTable[ReturnType]{
	{ReturnFinished, "FINISHED"}, {ReturnRedirect, "REDIRECT"}, {ReturnHTML, "HTML"},
	{ReturnPending, "PENDING"}, {ReturnError, "ERROR"}, {ReturnUnknown, ""},
}

// ParseReturnType reads the wire text case-insensitively; anything unrecognised is [ReturnUnknown].
func ParseReturnType(text string) ReturnType { return returnTypes.parse(text, ReturnUnknown) }

// Wire is the text the gateway uses.
func (t ReturnType) Wire() string { return returnTypes.spell(t) }

// ScheduleStatus is where a schedule stands.
type ScheduleStatus string

// The schedule statuses.
const (
	ScheduleActive        ScheduleStatus = "ACTIVE"
	SchedulePaused        ScheduleStatus = "PAUSED"
	ScheduleCancelled     ScheduleStatus = "CANCELLED"
	ScheduleError         ScheduleStatus = "ERROR"
	ScheduleCreatePending ScheduleStatus = "CREATE_PENDING"
	ScheduleNonExisting   ScheduleStatus = "NON_EXISTING"
	ScheduleUnknown       ScheduleStatus = "UNKNOWN"
)

var scheduleStatuses = wireTable[ScheduleStatus]{
	{ScheduleActive, "ACTIVE"}, {SchedulePaused, "PAUSED"}, {ScheduleCancelled, "CANCELLED"},
	{ScheduleError, "ERROR"}, {ScheduleCreatePending, "CREATE-PENDING"}, {ScheduleNonExisting, "NON-EXISTING"},
	{ScheduleUnknown, ""},
}

// ParseScheduleStatus reads the wire text case-insensitively; anything unrecognised is [ScheduleUnknown].
func ParseScheduleStatus(text string) ScheduleStatus {
	return scheduleStatuses.parse(text, ScheduleUnknown)
}

// Wire is the text the gateway uses, e.g. "CREATE-PENDING".
func (s ScheduleStatus) Wire() string { return scheduleStatuses.spell(s) }

// SchedulePeriodUnit is the unit of a schedule's period.
type SchedulePeriodUnit string

// The schedule period units.
const (
	PeriodUnitDay     SchedulePeriodUnit = "DAY"
	PeriodUnitWeek    SchedulePeriodUnit = "WEEK"
	PeriodUnitMonth   SchedulePeriodUnit = "MONTH"
	PeriodUnitYear    SchedulePeriodUnit = "YEAR"
	PeriodUnitUnknown SchedulePeriodUnit = "UNKNOWN"
)

var periodUnits = wireTable[SchedulePeriodUnit]{
	{PeriodUnitDay, "DAY"}, {PeriodUnitWeek, "WEEK"}, {PeriodUnitMonth, "MONTH"}, {PeriodUnitYear, "YEAR"},
	{PeriodUnitUnknown, ""},
}

// ParseSchedulePeriodUnit reads the wire text case-insensitively; anything unrecognised is [PeriodUnitUnknown].
func ParseSchedulePeriodUnit(text string) SchedulePeriodUnit {
	return periodUnits.parse(text, PeriodUnitUnknown)
}

// Wire is the text the gateway uses.
func (u SchedulePeriodUnit) Wire() string { return periodUnits.spell(u) }

// ThreeDSecureMode is whether 3-D Secure is attempted.
type ThreeDSecureMode string

// The 3-D Secure modes.
const (
	ThreeDSOff       ThreeDSecureMode = "OFF"
	ThreeDSOptional  ThreeDSecureMode = "OPTIONAL"
	ThreeDSMandatory ThreeDSecureMode = "MANDATORY"
	ThreeDSUnknown   ThreeDSecureMode = "UNKNOWN"
)

var threeDSModes = wireTable[ThreeDSecureMode]{
	{ThreeDSOff, "OFF"}, {ThreeDSOptional, "OPTIONAL"}, {ThreeDSMandatory, "MANDATORY"}, {ThreeDSUnknown, ""},
}

// ParseThreeDSecureMode reads the wire text case-insensitively; anything unrecognised is [ThreeDSUnknown].
func ParseThreeDSecureMode(text string) ThreeDSecureMode {
	return threeDSModes.parse(text, ThreeDSUnknown)
}

// Wire is the text the gateway uses.
func (m ThreeDSecureMode) Wire() string { return threeDSModes.spell(m) }

// TokenType says which kind of stored token a deregister removes. It is request-only, so it has no parser.
type TokenType string

// The token types.
const (
	TokenAll TokenType = "ALL"
	TokenPAN TokenType = "PAN"
	TokenNT  TokenType = "NT"
)

// Wire is the text the gateway uses.
func (t TokenType) Wire() string { return string(t) }

// TransactionIndicator declares where a charge sits in a series, which the card schemes require to be accurate.
type TransactionIndicator string

// The transaction indicators.
const (
	IndicatorSingle                      TransactionIndicator = "SINGLE"
	IndicatorInitial                     TransactionIndicator = "INITIAL"
	IndicatorRecurring                   TransactionIndicator = "RECURRING"
	IndicatorCardOnFile                  TransactionIndicator = "CARDONFILE"
	IndicatorCardOnFileMerchantInitiated TransactionIndicator = "CARDONFILE_MERCHANT_INITIATED"
	IndicatorMOTO                        TransactionIndicator = "MOTO"
	IndicatorUnknown                     TransactionIndicator = "UNKNOWN"
)

var indicators = wireTable[TransactionIndicator]{
	{IndicatorSingle, "SINGLE"}, {IndicatorInitial, "INITIAL"}, {IndicatorRecurring, "RECURRING"},
	{IndicatorCardOnFile, "CARDONFILE"}, {IndicatorCardOnFileMerchantInitiated, "CARDONFILE-MERCHANT-INITIATED"},
	{IndicatorMOTO, "MOTO"}, {IndicatorUnknown, ""},
}

// ParseTransactionIndicator reads the wire text case-insensitively; anything unrecognised is [IndicatorUnknown].
func ParseTransactionIndicator(text string) TransactionIndicator {
	return indicators.parse(text, IndicatorUnknown)
}

// Wire is the text the gateway uses.
func (i TransactionIndicator) Wire() string { return indicators.spell(i) }

// TransactionType is what kind of transaction a response or notification describes.
type TransactionType string

// The transaction types.
const (
	TypeDebit                TransactionType = "DEBIT"
	TypePreauthorize         TransactionType = "PREAUTHORIZE"
	TypeCapture              TransactionType = "CAPTURE"
	TypeVoid                 TransactionType = "VOID"
	TypeRefund               TransactionType = "REFUND"
	TypePayout               TransactionType = "PAYOUT"
	TypeRegister             TransactionType = "REGISTER"
	TypeDeregister           TransactionType = "DEREGISTER"
	TypeChargeback           TransactionType = "CHARGEBACK"
	TypeChargebackReversal   TransactionType = "CHARGEBACK_REVERSAL"
	TypeIncrementalAuthorize TransactionType = "INCREMENTAL_AUTHORIZATION"
	TypeDispute              TransactionType = "DISPUTE"
	TypeDisputeReversal      TransactionType = "DISPUTE_REVERSAL"
	TypeUnknown              TransactionType = "UNKNOWN"
)

var transactionTypes = wireTable[TransactionType]{
	{TypeDebit, "DEBIT"}, {TypePreauthorize, "PREAUTHORIZE"}, {TypeCapture, "CAPTURE"}, {TypeVoid, "VOID"},
	{TypeRefund, "REFUND"}, {TypePayout, "PAYOUT"}, {TypeRegister, "REGISTER"}, {TypeDeregister, "DEREGISTER"},
	{TypeChargeback, "CHARGEBACK"}, {TypeChargebackReversal, "CHARGEBACK-REVERSAL"},
	{TypeIncrementalAuthorize, "INCREMENTAL-AUTHORIZATION"}, {TypeDispute, "DISPUTE"},
	{TypeDisputeReversal, "DISPUTE-REVERSAL"}, {TypeUnknown, ""},
}

// ParseTransactionType reads the wire text case-insensitively; anything unrecognised is [TypeUnknown].
func ParseTransactionType(text string) TransactionType {
	return transactionTypes.parse(text, TypeUnknown)
}

// Wire is the text the gateway uses, e.g. "CHARGEBACK-REVERSAL".
func (t TransactionType) Wire() string { return transactionTypes.spell(t) }

// NotificationResult is the outcome a callback reports.
type NotificationResult string

// The notification results.
const (
	ResultOK      NotificationResult = "OK"
	ResultPending NotificationResult = "PENDING"
	ResultError   NotificationResult = "ERROR"
	ResultUnknown NotificationResult = "UNKNOWN"
)

var notificationResults = wireTable[NotificationResult]{
	{ResultOK, "OK"}, {ResultPending, "PENDING"}, {ResultError, "ERROR"}, {ResultUnknown, ""},
}

// ParseNotificationResult reads the wire text case-insensitively; anything unrecognised is [ResultUnknown].
func ParseNotificationResult(text string) NotificationResult {
	return notificationResults.parse(text, ResultUnknown)
}

// Wire is the text the gateway uses.
func (r NotificationResult) Wire() string { return notificationResults.spell(r) }
