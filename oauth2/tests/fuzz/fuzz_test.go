package fuzz

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenFuzzer(t *testing.T) {
	t.Run("Valid Tokens", func(t *testing.T) {
		validInputs := [][]byte{
			[]byte("validtoken123"),
			[]byte("abcdefghijklmnop"),
			[]byte("ABCDEFGHIJKLMNOP"),
			[]byte("12345678901234567890"),
		}

		for _, input := range validInputs {
			err := TokenFuzzer.Fuzz(FuzzInput{Data: input})
			assert.NoError(t, err)
		}
	})

	t.Run("Invalid Tokens", func(t *testing.T) {
		invalidInputs := [][]byte{
			[]byte(""),
			bytes.Repeat([]byte("a"), 5000),
			[]byte{0xFF, 0xFE, 0xFD},
			[]byte("<script>alert(1)</script>"),
		}

		for _, input := range invalidInputs {
			err := TokenFuzzer.Fuzz(FuzzInput{Data: input})
			assert.Error(t, err)
		}
	})

	t.Run("Random Mutations", func(t *testing.T) {
		seed := time.Now().UnixNano()
		rand.Seed(seed)
		t.Logf("Using seed: %d", seed)

		base := []byte("basetoken123")
		for i := 0; i < 1000; i++ {
			mutated := make([]byte, len(base))
			copy(mutated, base)
			
			// Random mutations
			for j := 0; j < len(mutated); j++ {
				if rand.Float32() < 0.1 {
					mutated[j] = byte(rand.Intn(256))
				}
			}

			TokenFuzzer.Fuzz(FuzzInput{Data: mutated})
		}
	})
}

func TestScopeFuzzer(t *testing.T) {
	t.Run("Valid Scopes", func(t *testing.T) {
		validInputs := [][]byte{
			[]byte("read"),
			[]byte("read write"),
			[]byte("read write delete"),
			[]byte("scope1 scope2 scope3"),
		}

		for _, input := range validInputs {
			err := ScopeFuzzer.Fuzz(FuzzInput{Data: input})
			assert.NoError(t, err)
		}
	})

	t.Run("Invalid Scopes", func(t *testing.T) {
		invalidInputs := [][]byte{
			[]byte(""),
			[]byte(" "),
			[]byte("read/write"),
			[]byte("read read"), // Duplicate
		}

		for _, input := range invalidInputs {
			err := ScopeFuzzer.Fuzz(FuzzInput{Data: input})
			assert.Error(t, err)
		}
	})

	t.Run("Random Scope Generation", func(t *testing.T) {
		for i := 0; i < 100; i++ {
			scopes := generateRandomScopes(rand.Intn(10))
			input := []byte(strings.Join(scopes, " "))
			ScopeFuzzer.Fuzz(FuzzInput{Data: input})
		}
	})
}

func TestURLFuzzer(t *testing.T) {
	t.Run("Valid URLs", func(t *testing.T) {
		validInputs := [][]byte{
			[]byte("https://example.com"),
			[]byte("http://localhost:8080"),
			[]byte("https://example.com/path?key=value"),
			[]byte("https://example.com#fragment"),
		}

		for _, input := range validInputs {
			err := URLFuzzer.Fuzz(FuzzInput{Data: input})
			assert.NoError(t, err)
		}
	})

	t.Run("Invalid URLs", func(t *testing.T) {
		invalidInputs := [][]byte{
			[]byte(""),
			[]byte("not a url"),
			[]byte("http://"),
			[]byte("https://<script>alert(1)</script>"),
		}

		for _, input := range invalidInputs {
			err := URLFuzzer.Fuzz(FuzzInput{Data: input})
			assert.Error(t, err)
		}
	})

	t.Run("URL Parameters", func(t *testing.T) {
		base := "https://example.com"
		for i := 0; i < 100; i++ {
			params := url.Values{}
			numParams := rand.Intn(5) + 1
			for j := 0; j < numParams; j++ {
				key := fmt.Sprintf("key%d", j)
				value := stringWithSpecialChars([]byte(fmt.Sprintf("value%d", j)))
				params.Set(key, value)
			}
			urlStr := base + "?" + params.Encode()
			URLFuzzer.Fuzz(FuzzInput{Data: []byte(urlStr)})
		}
	})
}

func TestJSONFuzzer(t *testing.T) {
	t.Run("Valid JSON", func(t *testing.T) {
		validInputs := [][]byte{
			[]byte(`{}`),
			[]byte(`{"key":"value"}`),
			[]byte(`{"number":123,"bool":true,"null":null}`),
			[]byte(`{"array":[1,2,3],"object":{"nested":"value"}}`),
		}

		for _, input := range validInputs {
			err := JSONFuzzer.Fuzz(FuzzInput{Data: input})
			assert.NoError(t, err)
		}
	})

	t.Run("Invalid JSON", func(t *testing.T) {
		invalidInputs := [][]byte{
			[]byte(""),
			[]byte("{"),
			[]byte(`{"unclosed":"value`),
			[]byte(`{"invalid":undefined}`),
		}

		for _, input := range invalidInputs {
			err := JSONFuzzer.Fuzz(FuzzInput{Data: input})
			assert.Error(t, err)
		}
	})

	t.Run("Random JSON Generation", func(t *testing.T) {
		for i := 0; i < 100; i++ {
			data := generateRandomJSON()
			JSONFuzzer.Fuzz(FuzzInput{Data: data})
		}
	})
}

func TestHeaderFuzzer(t *testing.T) {
	t.Run("Valid Headers", func(t *testing.T) {
		validInputs := [][]byte{
			[]byte("X-Test: value"),
			[]byte("Content-Type: application/json"),
			[]byte("Authorization: Bearer token"),
			[]byte("Custom-Header: value1, value2"),
		}

		for _, input := range validInputs {
			err := HeaderFuzzer.Fuzz(FuzzInput{Data: input})
			assert.NoError(t, err)
		}
	})

	t.Run("Invalid Headers", func(t *testing.T) {
		invalidInputs := [][]byte{
			[]byte(""),
			[]byte(": value"),
			[]byte("Header: value1\r\nHeader: value2"),
			[]byte("Header: <script>alert(1)</script>"),
		}

		for _, input := range invalidInputs {
			err := HeaderFuzzer.Fuzz(FuzzInput{Data: input})
			assert.Error(t, err)
		}
	})

	t.Run("Header Variations", func(t *testing.T) {
		base := []byte("X-Test")
		variations := []string{
			headerWithSpaces(base),
			headerWithSpecialChars(base),
			headerWithUnicode(base),
		}

		for _, header := range variations {
			HeaderFuzzer.Fuzz(FuzzInput{Data: []byte(header)})
		}
	})
}

func TestHelperFunctions(t *testing.T) {
	t.Run("String Mutations", func(t *testing.T) {
		input := []byte("test")
		mutations := []string{
			base64Fuzz(input),
			stringWithNulls(input),
			stringWithControlChars(input),
			stringWithUnicode(input),
			stringWithRepeatedChars(input),
			stringWithSQLInjection(input),
			stringWithXSS(input),
		}

		for _, mutation := range mutations {
			assert.NotEqual(t, string(input), mutation)
		}
	})

	t.Run("JSON Mutations", func(t *testing.T) {
		input := []byte(`{"key":"value"}`)
		mutations := [][]byte{
			jsonWithNulls(input),
			jsonWithUnicode(input),
			jsonWithNestedObjects(input),
			jsonWithLargeNumbers(input),
			jsonWithSpecialStrings(input),
			jsonWithDuplicateKeys(input),
		}

		for _, mutation := range mutations {
			assert.NotEqual(t, string(input), string(mutation))
		}
	})

	t.Run("Random Generators", func(t *testing.T) {
		assert.Len(t, generateRandomScopes(5), 5)
		assert.NotEmpty(t, generateRandomJSON())
		assert.NotEmpty(t, generateRandomArray())
		assert.NotEmpty(t, generateRandomObject())
	})
}

func TestFuzzTargetRegistration(t *testing.T) {
	targets := []FuzzTarget{
		TokenFuzzer,
		ScopeFuzzer,
		URLFuzzer,
		JSONFuzzer,
		HeaderFuzzer,
	}

	for _, target := range targets {
		assert.NotEmpty(t, target.Name)
		assert.NotEmpty(t, target.Description)
		assert.NotNil(t, target.Fuzz)
	}
}

func BenchmarkFuzzers(b *testing.B) {
	input := []byte("benchmark_input")

	b.Run("TokenFuzzer", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			TokenFuzzer.Fuzz(FuzzInput{Data: input})
		}
	})

	b.Run("ScopeFuzzer", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			ScopeFuzzer.Fuzz(FuzzInput{Data: input})
		}
	})

	b.Run("URLFuzzer", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			URLFuzzer.Fuzz(FuzzInput{Data: input})
		}
	})

	b.Run("JSONFuzzer", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			JSONFuzzer.Fuzz(FuzzInput{Data: input})
		}
	})

	b.Run("HeaderFuzzer", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			HeaderFuzzer.Fuzz(FuzzInput{Data: input})
		}
	})
}