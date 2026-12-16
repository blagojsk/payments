package net.simonovski.payments.bankart.model;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatIllegalArgumentException;
import static org.assertj.core.api.Assertions.assertThatNullPointerException;

import java.math.BigDecimal;
import net.simonovski.payments.bankart.Fixtures;
import net.simonovski.payments.bankart.internal.Codec;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/**
 * The schedule vocabulary, against the specification's own examples including their contradictions.
 */
class ScheduleModelTest {

  @Test
  @DisplayName("NON-EXISTING parses, though the ScheduleStatus enum does not declare it")
  void undeclaredButObservedStatus() {
    // The /schedule/{apiKey}/start success example answers oldStatus: NON-EXISTING, a value the
    // spec's own ScheduleStatus enum omits. Degrading it to UNKNOWN would lose the one thing the
    // field says: that this schedule did not exist until this call.
    assertThat(ScheduleStatus.fromWire("NON-EXISTING")).isEqualTo(ScheduleStatus.NON_EXISTING);
    assertThat(ScheduleStatus.NON_EXISTING.wireValue()).isEqualTo("NON-EXISTING");
  }

  @Test
  void scheduleStatusDegradesForAnythingElse() {
    assertThat(ScheduleStatus.fromWire("ACTIVE")).isEqualTo(ScheduleStatus.ACTIVE);
    assertThat(ScheduleStatus.fromWire("paused")).isEqualTo(ScheduleStatus.PAUSED);
    assertThat(ScheduleStatus.fromWire("CANCELLED")).isEqualTo(ScheduleStatus.CANCELLED);
    assertThat(ScheduleStatus.fromWire("ERROR")).isEqualTo(ScheduleStatus.ERROR);
    assertThat(ScheduleStatus.fromWire("CREATE-PENDING")).isEqualTo(ScheduleStatus.CREATE_PENDING);
    assertThat(ScheduleStatus.fromWire("SUSPENDED-BY-ISSUER")).isEqualTo(ScheduleStatus.UNKNOWN);
    assertThat(ScheduleStatus.fromWire(null)).isEqualTo(ScheduleStatus.UNKNOWN);
    assertThat(ScheduleStatus.CREATE_PENDING.wireValue()).isEqualTo("CREATE-PENDING");
  }

  @Test
  void periodUnitHasFourValuesAndDegrades() {
    assertThat(SchedulePeriodUnit.fromWire("MONTH")).isEqualTo(SchedulePeriodUnit.MONTH);
    assertThat(SchedulePeriodUnit.fromWire("day")).isEqualTo(SchedulePeriodUnit.DAY);
    assertThat(SchedulePeriodUnit.fromWire("WEEK")).isEqualTo(SchedulePeriodUnit.WEEK);
    assertThat(SchedulePeriodUnit.fromWire("YEAR")).isEqualTo(SchedulePeriodUnit.YEAR);
    assertThat(SchedulePeriodUnit.fromWire("HOUR")).isEqualTo(SchedulePeriodUnit.UNKNOWN);
    assertThat(SchedulePeriodUnit.fromWire(null)).isEqualTo(SchedulePeriodUnit.UNKNOWN);
    assertThat(SchedulePeriodUnit.YEAR.wireValue()).isEqualTo("YEAR");
  }

  @Test
  @DisplayName("the error path parses, though the declared schema forbids its fields")
  void errorFieldsUndeclaredBySchema() {
    ScheduleResponse response = read("schedule-error-7070.json");

    assertThat(response.success()).isFalse();
    assertThat(response.isError()).isTrue();
    assertThat(response.errorCode()).isEqualTo(7070);
    assertThat(response.errorMessage()).isEqualTo("Schedule status does not allow this operation");
    assertThat(response.oldStatus()).isEqualTo(ScheduleStatus.PAUSED);
    assertThat(response.newStatus()).isEqualTo(ScheduleStatus.PAUSED);
  }

  @Test
  @DisplayName("registrationUuid is read although the schema names the field registrationId")
  void bothRegistrationSpellings() {
    ScheduleResponse fromExample = read("schedule-start-success.json");

    assertThat(fromExample.registrationUuid()).isEqualTo("b28d4e6f10c3a597e2d4");
    assertThat(fromExample.registrationId()).isNull();
    assertThat(fromExample.registration()).contains("b28d4e6f10c3a597e2d4");
    assertThat(fromExample.oldStatus()).isEqualTo(ScheduleStatus.NON_EXISTING);
    assertThat(fromExample.newStatus()).isEqualTo(ScheduleStatus.ACTIVE);
    assertThat(fromExample.scheduledAt()).isEqualTo("2026-04-14T09:00:00+00:00");

    ScheduleResponse asDeclared =
        new ScheduleResponse(
            true,
            "SC-1",
            "REG-1",
            null,
            ScheduleStatus.ACTIVE,
            ScheduleStatus.ACTIVE,
            null,
            null,
            null,
            null);
    assertThat(asDeclared.registration()).contains("REG-1");

    ScheduleResponse neither =
        new ScheduleResponse(true, "SC-1", null, null, null, null, null, null, null, null);
    assertThat(neither.registration()).isEmpty();
  }

  @Test
  void pauseAndCancelAnswerWithoutAScheduledAt() {
    assertThat(read("schedule-paused.json").newStatus()).isEqualTo(ScheduleStatus.PAUSED);
    assertThat(read("schedule-paused.json").scheduledAt()).isNull();
    assertThat(read("schedule-cancelled.json").newStatus()).isEqualTo(ScheduleStatus.CANCELLED);
    assertThat(read("schedule-continued.json").scheduledAt())
        .isEqualTo("2026-04-20T08:41:37+00:00");
    assertThat(read("schedule-error-7040.json").errorCode()).isEqualTo(7040);
  }

  @Test
  void startScheduleSerialisesTheDocumentedExampleBody() throws Exception {
    StartScheduleRequest request =
        StartScheduleRequest.builder("b28d4e6f10c3a597e2d4")
            .every(6, SchedulePeriodUnit.MONTH, new BigDecimal("9.99"), "EUR")
            .startDateTime("2026-04-14T01:00:00+00:00")
            .merchantMetaData("plan=basic")
            .callbackUrl("https://example.com/callback")
            .build();

    assertThat(Codec.write(request))
        .contains("\"registrationUuid\":\"b28d4e6f10c3a597e2d4\"")
        .contains("\"amount\":\"9.99\"")
        .contains("\"currency\":\"EUR\"")
        .contains("\"periodLength\":6")
        .contains("\"periodUnit\":\"MONTH\"")
        .contains("\"startDateTime\":\"2026-04-14T01:00:00+00:00\"")
        .contains("\"merchantMetaData\":\"plan=basic\"")
        .contains("\"callbackUrl\":\"https://example.com/callback\"");
  }

  @Test
  @DisplayName("an update body carries only what is being changed")
  void updateScheduleOmitsEverythingElse() throws Exception {
    assertThat(Codec.write(UpdateScheduleRequest.ofAmount(new BigDecimal("9.99"))))
        .isEqualTo("{\"amount\":\"9.99\"}");

    UpdateScheduleRequest full =
        UpdateScheduleRequest.builder()
            .registrationUuid("b28d4e6f10c3a597e2d4")
            .amount(new BigDecimal("19.99"))
            .currency("EUR")
            .periodLength(1)
            .periodUnit(SchedulePeriodUnit.YEAR)
            .startDateTime("2020-01-01T00:00:00+00:00")
            .merchantMetaData("m")
            .callbackUrl("https://example.com/cb")
            .build();

    assertThat(Codec.write(full))
        .contains("\"periodUnit\":\"YEAR\"")
        .contains("\"registrationUuid\":\"b28d4e6f10c3a597e2d4\"")
        .contains("\"callbackUrl\":\"https://example.com/cb\"")
        .contains("\"merchantMetaData\":\"m\"")
        .contains("\"startDateTime\":\"2020-01-01T00:00:00+00:00\"");
  }

  @Test
  void requestsRejectWhatTheGatewayWouldRejectAtADistance() {
    assertThatIllegalArgumentException()
        .isThrownBy(() -> StartScheduleRequest.builder(" ").build())
        .withMessageContaining("registrationUuid");
    assertThatIllegalArgumentException()
        .isThrownBy(
            () -> StartScheduleRequest.builder("reg").amount(new BigDecimal("1.00001")).build());
    assertThatIllegalArgumentException()
        .isThrownBy(() -> UpdateScheduleRequest.ofAmount(new BigDecimal("1.00001")));
    assertThatIllegalArgumentException()
        .isThrownBy(() -> ContinueScheduleRequest.at(""))
        .withMessageContaining("continueDateTime");
  }

  @Test
  void continueScheduleCarriesOnlyItsDate() throws Exception {
    assertThat(Codec.write(ContinueScheduleRequest.at("2026-04-14T01:00:00+00:00")))
        .isEqualTo("{\"continueDateTime\":\"2026-04-14T01:00:00+00:00\"}");
  }

  @Test
  @DisplayName(
      "the embedded Schedule requires the amount and cadence the standalone request may omit")
  void embeddedScheduleIsStricter() throws Exception {
    Schedule schedule =
        Schedule.every(1, SchedulePeriodUnit.MONTH, new BigDecimal("9.99"), "EUR")
            .startingAt("2026-04-14T01:00:00+00:00")
            .withCallbackUrl("https://example.com/callback")
            .withMerchantMetaData("m");

    assertThat(Codec.write(schedule))
        .contains("\"amount\":\"9.99\"")
        .contains("\"periodLength\":1")
        .contains("\"periodUnit\":\"MONTH\"")
        .contains("\"startDateTime\":\"2026-04-14T01:00:00+00:00\"")
        .contains("\"callbackUrl\":\"https://example.com/callback\"")
        .contains("\"merchantMetaData\":\"m\"");

    assertThatNullPointerException()
        .isThrownBy(() -> Schedule.every(1, SchedulePeriodUnit.MONTH, null, "EUR"));
    assertThatNullPointerException()
        .isThrownBy(() -> new Schedule(BigDecimal.ONE, "EUR", 1, null, null, null, null));
    assertThatNullPointerException()
        .isThrownBy(
            () ->
                new Schedule(
                    BigDecimal.ONE, "EUR", null, SchedulePeriodUnit.DAY, null, null, null));
    assertThatIllegalArgumentException()
        .isThrownBy(() -> Schedule.every(1, SchedulePeriodUnit.MONTH, BigDecimal.ONE, ""));
    assertThatIllegalArgumentException()
        .isThrownBy(() -> Schedule.every(-1, SchedulePeriodUnit.MONTH, BigDecimal.ONE, "EUR"))
        .withMessageContaining("periodLength");
    assertThatIllegalArgumentException()
        .isThrownBy(
            () -> Schedule.every(1, SchedulePeriodUnit.MONTH, new BigDecimal("1.00001"), "EUR"));
  }

  @Test
  @DisplayName("the embedded Schedule refuses the UNKNOWN period unit, naming it")
  void embeddedScheduleRefusesAnUnknownPeriodUnit() {
    assertThatIllegalArgumentException()
        .isThrownBy(
            () ->
                new Schedule(
                    BigDecimal.ONE, "EUR", 1, SchedulePeriodUnit.UNKNOWN, null, null, null))
        .withMessageContaining("periodUnit");
    assertThatIllegalArgumentException()
        .isThrownBy(() -> Schedule.every(1, SchedulePeriodUnit.UNKNOWN, BigDecimal.ONE, "EUR"))
        .withMessageContaining("periodUnit");
  }

  @Test
  void scheduleDataReadsOffATransactionResponse() throws Exception {
    String json =
        """
                {
                  "success": true,
                  "uuid": "7f3c91e2a4d05b8e6c15",
                  "returnType": "FINISHED",
                  "scheduleData": {
                    "scheduleId": "SC-7d2f-41a0-9c6e-b815-03fa-5e27",
                    "scheduleStatus": "ACTIVE",
                    "scheduledAt": "2026-04-14T09:00:00+00:00",
                    "merchantMetaData": "plan=basic"
                  }
                }""";

    ScheduleData data = Codec.read(json, TransactionResponse.class).scheduleData();

    assertThat(data.scheduleId()).isEqualTo("SC-7d2f-41a0-9c6e-b815-03fa-5e27");
    assertThat(data.scheduleStatus()).isEqualTo(ScheduleStatus.ACTIVE);
    assertThat(data.scheduledAt()).isEqualTo("2026-04-14T09:00:00+00:00");
    assertThat(data.merchantMetaData()).isEqualTo("plan=basic");
  }

  private ScheduleResponse read(final String fixture) {
    try {
      return Codec.read(Fixtures.load(fixture), ScheduleResponse.class);
    } catch (Exception e) {
      throw new IllegalStateException(e);
    }
  }
}
