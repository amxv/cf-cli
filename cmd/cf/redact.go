package main

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// sensitivity says whether a reported value may be shown. The zero value is
// secret, so a line that forgets to say, or says something unknown, is masked.
type sensitivity int

const (
	secretValue sensitivity = iota
	plainValue
)

const redactedText = "REDACTED"

// reportResolution is the only way doctor prints a resolved value.
func reportResolution(label string, kind sensitivity, resolver func() (string, error)) {
	value, err := resolver()
	if err != nil {
		fmt.Printf("❌ %s: %s\n", label, err)
		return
	}
	if kind != plainValue {
		value = maskSecret(value)
	}
	fmt.Printf("✅ %s: %s\n", label, value)
}

// maskSecret keeps just enough of a long secret to recognize it. Anything
// shorter than a real Cloudflare token or R2 key is hidden completely, and the
// mask has a fixed width so it does not give away the length.
func maskSecret(value string) string {
	const minLength, shown = 32, 4
	runes := []rune(strings.TrimSpace(value))
	if len(runes) < minLength {
		return "********"
	}
	return string(runes[:shown]) + "..." + string(runes[len(runes)-shown:])
}

// redactDestinationConf shows where a Logpush job writes. A destination URL
// carries its credentials as parameters, so only parameters known to be harmless
// keep their value.
func redactDestinationConf(value string) string {
	base, query, found := strings.Cut(value, "?")
	if !found {
		return value
	}
	params := strings.Split(query, "&")
	for i, param := range params {
		name, _, hasValue := strings.Cut(param, "=")
		switch {
		case !hasValue:
			params[i] = redactedText
		case name != "account-id":
			params[i] = name + "=" + redactedText
		}
	}
	return base + "?" + strings.Join(params, "&")
}

// redactAPIError removes a secret that was part of the request from the messages
// Cloudflare sent back, which can quote the request. Error codes are kept.
func redactAPIError(err error, secret string) error {
	var apiErr cloudflareAPIError
	if secret == "" || !errors.As(err, &apiErr) {
		return err
	}
	replacer := strings.NewReplacer(url.QueryEscape(secret), redactedText, secret, redactedText)
	messages := make([]apiMessage, len(apiErr.Messages))
	for i, message := range apiErr.Messages {
		messages[i] = apiMessage{Code: message.Code, Message: replacer.Replace(message.Message)}
	}
	return cloudflareAPIError{Messages: messages}
}
