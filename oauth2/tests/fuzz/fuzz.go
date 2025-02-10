// Package fuzz provides fuzzing tests for the OAuth2 module.
package fuzz

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/company/oauth2-module/oauth2/common"
)

// FuzzInput represents the input for fuzzing tests
type FuzzInput struct {
	Data []byte
}

// FuzzTarget defines a target for fuzzing
type FuzzTarget struct {
	Name        string
	Description string
	Fuzz        func(input FuzzInput) error
}

// Common fuzzing targets
var (
	TokenFuzzer = FuzzTarget{
		Name:        "Token",
		Description: "Fuzz token generation and validation",
		Fuzz:        FuzzToken,
	}

	ScopeFuzzer = FuzzTarget{
		Name:        "Scope",
		Description: "Fuzz scope parsing and validation",
		Fuzz:        FuzzScope,
	}

	URLFuzzer = FuzzTarget{
		Name:        "URL",
		Description: "Fuzz URL parsing and validation",
		Fuzz:        FuzzURL,
	}

	JSONFuzzer = FuzzTarget{
		Name:        "JSON",
		Description: "Fuzz JSON parsing and validation",
		Fuzz:        FuzzJSON,
	}

	HeaderFuzzer = FuzzTarget{
		Name:        "Header",
		Description: "Fuzz HTTP header parsing",
		Fuzz:        FuzzHeader,
	}
)

// FuzzToken fuzzes token generation and validation
func FuzzToken(input FuzzInput) error {
	// Try to use input as a token
	if len(input.Data) > 0 {
		token := string(input.Data)
		if err := validateFuzzedToken(token); err != nil {
			return err
		}
	}

	// Generate random token variations
	variations := []string{
		string(input.Data),
		base64Fuzz(input.Data),
		stringWithNulls(input.Data),
		stringWithControlChars(input.Data),
		stringWithUnicode(input.Data),
		stringWithRepeatedChars(input.Data),
		stringWithSQLInjection(input.Data),
		stringWithXSS(input.Data),
	}

	for _, token := range variations {
		if err := validateFuzzedToken(token); err != nil {
			return err
		}
	}

	return nil
}

// FuzzScope fuzzes scope parsing and validation
func FuzzScope(input FuzzInput) error {
	// Try to use input as scope
	if len(input.Data) > 0 {
		scope := string(input.Data)
		scopes := strings.Split(scope, " ")
		if err := validateFuzzedScopes(scopes); err != nil {
			return err
		}
	}

	// Generate random scope variations
	variations := [][]string{
		{string(input.Data)},
		strings.Split(string(input.Data), " "),
		{stringWithSpaces(input.Data)},
		{stringWithSpecialChars(input.Data)},
		generateRandomScopes(10),
		generateDuplicateScopes(string(input.Data)),
	}

	for _, scopes := range variations {
		if err := validateFuzzedScopes(scopes); err != nil {
			return err
		}
	}

	return nil
}

// FuzzURL fuzzes URL parsing and validation
func FuzzURL(input FuzzInput) error {
	// Try to use input as URL
	if len(input.Data) > 0 {
		urlStr := string(input.Data)
		if err := validateFuzzedURL(urlStr); err != nil {
			return err
		}
	}

	// Generate random URL variations
	variations := []string{
		string(input.Data),
		"https://" + string(input.Data),
		string(input.Data) + ".com",
		urlWithParams(string(input.Data)),
		urlWithFragment(string(input.Data)),
		urlWithSpecialChars(string(input.Data)),
		urlWithUnicode(string(input.Data)),
		urlWithXSS(string(input.Data)),
	}

	for _, urlStr := range variations {
		if err := validateFuzzedURL(urlStr); err != nil {
			return err
		}
	}

	return nil
}

// FuzzJSON fuzzes JSON parsing and validation
func FuzzJSON(input FuzzInput) error {
	// Try to use input as JSON
	if len(input.Data) > 0 {
		if err := validateFuzzedJSON(input.Data); err != nil {
			return err
		}
	}

	// Generate random JSON variations
	variations := [][]byte{
		input.Data,
		generateRandomJSON(),
		jsonWithNulls(input.Data),
		jsonWithUnicode(input.Data),
		jsonWithNestedObjects(input.Data),
		jsonWithLargeNumbers(input.Data),
		jsonWithSpecialStrings(input.Data),
		jsonWithDuplicateKeys(input.Data),
	}

	for _, data := range variations {
		if err := validateFuzzedJSON(data); err != nil {
			return err
		}
	}

	return nil
}

// FuzzHeader fuzzes HTTP header parsing
func FuzzHeader(input FuzzInput) error {
	// Try to use input as header
	if len(input.Data) > 0 {
		header := string(input.Data)
		if err := validateFuzzedHeader(header); err != nil {
			return err
		}
	}

	// Generate random header variations
	variations := []string{
		string(input.Data),
		headerWithSpaces(input.Data),
		headerWithNewlines(input.Data),
		headerWithSpecialChars(input.Data),
		headerWithUnicode(input.Data),
		headerWithInjection(input.Data),
	}

	for _, header := range variations {
		if err := validateFuzzedHeader(header); err != nil {
			return err
		}
	}

	return nil
}

// Helper functions for generating fuzzed inputs

func base64Fuzz(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	// Randomly modify base64 characters
	b64 := make([]byte, len(data))
	copy(b64, data)
	for i := 0; i < len(b64); i++ {
		if rand.Float32() < 0.1 {
			b64[i] = byte(rand.Intn(255))
		}
	}
	return string(b64)
}

func stringWithNulls(data []byte) string {
	if len(data) == 0 {
		return string([]byte{0})
	}
	// Insert null bytes randomly
	result := make([]byte, 0, len(data)*2)
	for _, b := range data {
		if rand.Float32() < 0.1 {
			result = append(result, 0)
		}
		result = append(result, b)
	}
	return string(result)
}

func stringWithControlChars(data []byte) string {
	if len(data) == 0 {
		return string([]byte{1, 2, 3})
	}
	// Insert control characters randomly
	result := make([]byte, 0, len(data)*2)
	for _, b := range data {
		if rand.Float32() < 0.1 {
			result = append(result, byte(rand.Intn(32)))
		}
		result = append(result, b)
	}
	return string(result)
}

func stringWithUnicode(data []byte) string {
	if len(data) == 0 {
		return "τεστ"
	}
	// Insert unicode characters randomly
	var buf bytes.Buffer
	for _, b := range data {
		if rand.Float32() < 0.1 {
			buf.WriteRune(rune(rand.Intn(0x10FFFF)))
		}
		buf.WriteByte(b)
	}
	return buf.String()
}

func stringWithRepeatedChars(data []byte) string {
	if len(data) == 0 {
		return "aaa"
	}
	// Repeat characters randomly
	var buf bytes.Buffer
	for _, b := range data {
		count := rand.Intn(5)
		for i := 0; i < count; i++ {
			buf.WriteByte(b)
		}
	}
	return buf.String()
}

func stringWithSQLInjection(data []byte) string {
	injections := []string{
		"' OR '1'='1",
		"'; DROP TABLE users; --",
		"' UNION SELECT * FROM users; --",
		"' AND 1=CONVERT(int, (SELECT @@version)); --",
	}
	return injections[rand.Intn(len(injections))]
}

func stringWithXSS(data []byte) string {
	xss := []string{
		"<script>alert(1)</script>",
		"<img src=x onerror=alert(1)>",
		"javascript:alert(1)",
		"'><script>alert(document.cookie)</script>",
	}
	return xss[rand.Intn(len(xss))]
}

func stringWithSpaces(data []byte) string {
	if len(data) == 0 {
		return " "
	}
	// Insert spaces randomly
	var buf bytes.Buffer
	for _, b := range data {
		if rand.Float32() < 0.1 {
			buf.WriteString(" ")
		}
		buf.WriteByte(b)
	}
	return buf.String()
}

func stringWithSpecialChars(data []byte) string {
	if len(data) == 0 {
		return "!@#$%"
	}
	special := "!@#$%^&*()_+-=[]{}|;:,.<>?"
	// Insert special characters randomly
	var buf bytes.Buffer
	for _, b := range data {
		if rand.Float32() < 0.1 {
			buf.WriteByte(special[rand.Intn(len(special))])
		}
		buf.WriteByte(b)
	}
	return buf.String()
}

func generateRandomScopes(count int) []string {
	scopes := make([]string, count)
	for i := 0; i < count; i++ {
		scopes[i] = fmt.Sprintf("scope%d", rand.Intn(1000))
	}
	return scopes
}

func generateDuplicateScopes(base string) []string {
	count := rand.Intn(5) + 2
	scopes := make([]string, count)
	for i := 0; i < count; i++ {
		scopes[i] = base
	}
	return scopes
}

func urlWithParams(base string) string {
	params := url.Values{}
	params.Set("key1", "value1")
	params.Set("key2", stringWithSpecialChars([]byte("value2")))
	return base + "?" + params.Encode()
}

func urlWithFragment(base string) string {
	return base + "#" + stringWithSpecialChars([]byte("fragment"))
}

func urlWithSpecialChars(base string) string {
	return strings.ReplaceAll(base, "a", "%20")
}

func urlWithUnicode(base string) string {
	return base + "τεστ"
}

func urlWithXSS(base string) string {
	return base + "<script>alert(1)</script>"
}

func generateRandomJSON() []byte {
	obj := map[string]interface{}{
		"string":  stringWithSpecialChars([]byte("value")),
		"number":  rand.Int63(),
		"float":   rand.Float64(),
		"bool":    rand.Intn(2) == 1,
		"null":    nil,
		"array":   generateRandomArray(),
		"object":  generateRandomObject(),
		"unicode": stringWithUnicode([]byte("value")),
	}
	data, _ := json.Marshal(obj)
	return data
}

func generateRandomArray() []interface{} {
	length := rand.Intn(5)
	arr := make([]interface{}, length)
	for i := 0; i < length; i++ {
		switch rand.Intn(3) {
		case 0:
			arr[i] = rand.Int63()
		case 1:
			arr[i] = stringWithSpecialChars([]byte("value"))
		case 2:
			arr[i] = nil
		}
	}
	return arr
}

func generateRandomObject() map[string]interface{} {
	count := rand.Intn(3)
	obj := make(map[string]interface{})
	for i := 0; i < count; i++ {
		key := fmt.Sprintf("key%d", i)
		obj[key] = stringWithSpecialChars([]byte("value"))
	}
	return obj
}

func jsonWithNulls(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("a"), []byte{0})
}

func jsonWithUnicode(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("a"), []byte("τ"))
}

func jsonWithNestedObjects(data []byte) []byte {
	obj := map[string]interface{}{
		"level1": map[string]interface{}{
			"level2": map[string]interface{}{
				"level3": string(data),
			},
		},
	}
	result, _ := json.Marshal(obj)
	return result
}

func jsonWithLargeNumbers(data []byte) []byte {
	obj := map[string]interface{}{
		"maxInt":   9223372036854775807,
		"minInt":   -9223372036854775808,
		"overflow": "9223372036854775808",
	}
	result, _ := json.Marshal(obj)
	return result
}

func jsonWithSpecialStrings(data []byte) []byte {
	obj := map[string]interface{}{
		"null":      "null",
		"undefined": "undefined",
		"empty":     "",
		"spaces":    "   ",
		"unicode":   "τεστ",
	}
	result, _ := json.Marshal(obj)
	return result
}

func jsonWithDuplicateKeys(data []byte) []byte {
	// Note: Go's json.Marshal prevents duplicate keys
	// This is a string representation with duplicate keys
	return []byte(`{"key":"value1","key":"value2"}`)
}

func headerWithSpaces(data []byte) string {
	return "Header: " + stringWithSpaces(data)
}

func headerWithNewlines(data []byte) string {
	return "Header: value1\r\nHeader: value2"
}

func headerWithSpecialChars(data []byte) string {
	return "Header: " + stringWithSpecialChars(data)
}

func headerWithUnicode(data []byte) string {
	return "Header: " + stringWithUnicode(data)
}

func headerWithInjection(data []byte) string {
	return "Header: " + stringWithXSS(data)
}

// Validation functions

func validateFuzzedToken(token string) error {
	if !utf8.ValidString(token) {
		return common.ErrInvalidTokenFormat
	}
	if len(token) > 4096 {
		return common.ErrInvalidTokenLength
	}
	return nil
}

func validateFuzzedScopes(scopes []string) error {
	seen := make(map[string]bool)
	for _, scope := range scopes {
		if scope == "" {
			return common.ErrInvalidScope
		}
		if seen[scope] {
			return common.ErrDuplicateScope
		}
		seen[scope] = true
	}
	return nil
}

func validateFuzzedURL(urlStr string) error {
	if urlStr == "" {
		return common.ErrInvalidURL
	}
	_, err := url.Parse(urlStr)
	return err
}

func validateFuzzedJSON(data []byte) error {
	if len(data) == 0 {
		return common.ErrInvalidJSON
	}
	var v interface{}
	return json.Unmarshal(data, &v)
}

func validateFuzzedHeader(header string) error {
	if header == "" {
		return common.ErrInvalidHeader
	}
	if strings.Contains(header, "\r\n") {
		return common.ErrInvalidHeader
	}
	return nil
}