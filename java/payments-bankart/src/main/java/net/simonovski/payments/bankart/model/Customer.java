package net.simonovski.payments.bankart.model;

import java.util.Map;

/**
 * Customer data attached to a transaction.
 *
 * <p>Every field is optional to the gateway, but supplying billing and shipping detail is what
 * feeds the 3-D Secure 2 frictionless flow — the docs' phrasing is to provide as much as you have.
 */
public record Customer(
    String identification,
    String firstName,
    String lastName,
    String birthDate,
    String gender,
    String billingAddress1,
    String billingAddress2,
    String billingCity,
    String billingPostcode,
    String billingState,
    String billingCountry,
    String billingPhone,
    String shippingFirstName,
    String shippingLastName,
    String shippingCompany,
    String shippingAddress1,
    String shippingAddress2,
    String shippingCity,
    String shippingPostcode,
    String shippingState,
    String shippingCountry,
    String shippingPhone,
    String company,
    String email,
    Boolean emailVerified,
    String ipAddress,
    String nationalId,
    Map<String, String> extraData,
    PaymentData paymentData) {

  public static Builder builder() {
    return new Builder();
  }

  /** Twenty-nine optional fields is past the point where positional construction is readable. */
  public static final class Builder {
    private String identification;
    private String firstName;
    private String lastName;
    private String birthDate;
    private String gender;
    private String billingAddress1;
    private String billingAddress2;
    private String billingCity;
    private String billingPostcode;
    private String billingState;
    private String billingCountry;
    private String billingPhone;
    private String shippingFirstName;
    private String shippingLastName;
    private String shippingCompany;
    private String shippingAddress1;
    private String shippingAddress2;
    private String shippingCity;
    private String shippingPostcode;
    private String shippingState;
    private String shippingCountry;
    private String shippingPhone;
    private String company;
    private String email;
    private Boolean emailVerified;
    private String ipAddress;
    private String nationalId;
    private Map<String, String> extraData;
    private PaymentData paymentData;

    public Builder identification(final String v) {
      this.identification = v;
      return this;
    }

    public Builder firstName(final String v) {
      this.firstName = v;
      return this;
    }

    public Builder lastName(final String v) {
      this.lastName = v;
      return this;
    }

    public Builder birthDate(final String v) {
      this.birthDate = v;
      return this;
    }

    public Builder gender(final String v) {
      this.gender = v;
      return this;
    }

    public Builder billingAddress1(final String v) {
      this.billingAddress1 = v;
      return this;
    }

    public Builder billingAddress2(final String v) {
      this.billingAddress2 = v;
      return this;
    }

    public Builder billingCity(final String v) {
      this.billingCity = v;
      return this;
    }

    public Builder billingPostcode(final String v) {
      this.billingPostcode = v;
      return this;
    }

    public Builder billingState(final String v) {
      this.billingState = v;
      return this;
    }

    public Builder billingCountry(final String v) {
      this.billingCountry = v;
      return this;
    }

    public Builder billingPhone(final String v) {
      this.billingPhone = v;
      return this;
    }

    public Builder shippingFirstName(final String v) {
      this.shippingFirstName = v;
      return this;
    }

    public Builder shippingLastName(final String v) {
      this.shippingLastName = v;
      return this;
    }

    public Builder shippingCompany(final String v) {
      this.shippingCompany = v;
      return this;
    }

    public Builder shippingAddress1(final String v) {
      this.shippingAddress1 = v;
      return this;
    }

    public Builder shippingAddress2(final String v) {
      this.shippingAddress2 = v;
      return this;
    }

    public Builder shippingCity(final String v) {
      this.shippingCity = v;
      return this;
    }

    public Builder shippingPostcode(final String v) {
      this.shippingPostcode = v;
      return this;
    }

    public Builder shippingState(final String v) {
      this.shippingState = v;
      return this;
    }

    public Builder shippingCountry(final String v) {
      this.shippingCountry = v;
      return this;
    }

    public Builder shippingPhone(final String v) {
      this.shippingPhone = v;
      return this;
    }

    public Builder company(final String v) {
      this.company = v;
      return this;
    }

    public Builder email(final String v) {
      this.email = v;
      return this;
    }

    public Builder emailVerified(final Boolean v) {
      this.emailVerified = v;
      return this;
    }

    public Builder ipAddress(final String v) {
      this.ipAddress = v;
      return this;
    }

    public Builder nationalId(final String v) {
      this.nationalId = v;
      return this;
    }

    public Builder extraData(final Map<String, String> v) {
      this.extraData = v;
      return this;
    }

    public Builder paymentData(final PaymentData v) {
      this.paymentData = v;
      return this;
    }

    public Customer build() {
      return new Customer(
          identification,
          firstName,
          lastName,
          birthDate,
          gender,
          billingAddress1,
          billingAddress2,
          billingCity,
          billingPostcode,
          billingState,
          billingCountry,
          billingPhone,
          shippingFirstName,
          shippingLastName,
          shippingCompany,
          shippingAddress1,
          shippingAddress2,
          shippingCity,
          shippingPostcode,
          shippingState,
          shippingCountry,
          shippingPhone,
          company,
          email,
          emailVerified,
          ipAddress,
          nationalId,
          extraData,
          paymentData);
    }
  }
}
