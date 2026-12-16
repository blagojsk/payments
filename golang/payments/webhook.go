package payments

import (
	"slices"
	"strconv"
	"strings"
)

// InboundWebhook is one inbound webhook request, in the pieces an adapter needs to authenticate it.
//
// It is a whole request rather than a fixed list of named header fields, because the providers sign different
// things. Bankart's signature covers the method, a hash of the body, the Content-Type, the Date and the request
// URI; another provider may sign a timestamp and the body and carry it in one header of its own.
//
// The body must be the RAW bytes as received. Every signature scheme here covers the exact octets the provider
// transmitted, so a body that has been parsed and re-serialised will not verify, however identical it looks.
// This is the single most common way a working integration is reported as a broken one.
type InboundWebhook struct {
	method     string
	body       []byte
	requestURI string
	headers    map[string]string
}

// NewInboundWebhook copies body and headers so the caller may reuse its buffer. A header with an empty name is
// dropped, since it could never be read. Header names are looked up case-insensitively, because every layer
// between the provider and the handler is free to re-case them, and a missed header reads as a missing signature
// which is indistinguishable from an attack.
//
// requestURI is the path plus the query string if the callback URL registered one: Bankart signs what it sent.
func NewInboundWebhook(method string, body []byte, requestURI string, headers map[string]string) (InboundWebhook, error) {
	if method == "" {
		return InboundWebhook{}, invalid("method", "method must not be null")
	}
	if body == nil {
		return InboundWebhook{}, invalid("body", "body must not be null")
	}
	if requestURI == "" {
		return InboundWebhook{}, invalid("requestUri", "requestUri must not be null")
	}
	copied := make(map[string]string, len(headers))
	for name, value := range headers {
		if name != "" {
			copied[name] = value
		}
	}
	return InboundWebhook{method: method, body: slices.Clone(body), requestURI: requestURI, headers: copied}, nil
}

// PostWebhook is a POST webhook, which is what every provider modelled here sends.
func PostWebhook(body []byte, requestURI string, headers map[string]string) (InboundWebhook, error) {
	return NewInboundWebhook("POST", body, requestURI, headers)
}

// Method is the HTTP method.
func (w InboundWebhook) Method() string { return w.method }

// RequestURI is the path, plus the query string if there was one.
func (w InboundWebhook) RequestURI() string { return w.requestURI }

// Body returns a copy of the raw body, so a caller cannot change what was signed.
func (w InboundWebhook) Body() []byte { return slices.Clone(w.body) }

// BodyString is the body decoded as UTF-8, for a scheme that signs text rather than octets.
func (w InboundWebhook) BodyString() string { return string(w.body) }

// Headers returns a copy of the headers as stored, with their original spelling.
func (w InboundWebhook) Headers() map[string]string {
	out := make(map[string]string, len(w.headers))
	for name, value := range w.headers {
		out[name] = value
	}
	return out
}

// Header is one header by name, case-insensitively, and whether it was present.
func (w InboundWebhook) Header(name string) (string, bool) {
	for key, value := range w.headers {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return "", false
}

// String renders the request for a log line. The body is deliberately NOT rendered: it carries customer data and
// this string ends up in logs.
func (w InboundWebhook) String() string {
	names := make([]string, 0, len(w.headers))
	for name := range w.headers {
		names = append(names, strings.ToLower(name))
	}
	slices.Sort(names)
	return "InboundWebhook[method=" + w.method +
		", requestUri=" + w.requestURI +
		", bodyBytes=" + strconv.Itoa(len(w.body)) +
		", headers=[" + strings.Join(names, ", ") + "]]"
}
