// Package jsonx centralizes JSON parsing and encoding for the application.
//
// Decoding uses encoding/json/v2's strict defaults: object names match Go
// fields exactly, duplicate names are rejected, and invalid UTF-8 is rejected.
// Encoding uses v1 wire options so existing API, database, and queue payloads
// keep their JSON field names, omitempty rules, and null slice/map values.
package jsonx

import (
	"io"

	jsonv1 "encoding/json"
	jsonv2 "encoding/json/v2"
)

// RawMessage and Number retain the standard types used by existing models.
type RawMessage = jsonv1.RawMessage

// Number retains the standard JSON number representation used by existing models.
type Number = jsonv1.Number

// Codec exposes JSON operations as methods so call sites share one wire
// contract. Generic methods keep the codec's namespace and type inference.
type Codec struct{}

// Wire applies the repository's JSON wire contract.
var Wire Codec

// Marshal encodes a value with the compatibility options used for existing
// HTTP, database, and queue payloads.
func (Codec) Marshal[T any](value T) ([]byte, error) {
	return jsonv2.Marshal(value, jsonv1.DefaultOptionsV1())
}

// Unmarshal decodes a value with encoding/json/v2's strict defaults.
func (Codec) Unmarshal[T any](data []byte, destination *T) error {
	return jsonv2.Unmarshal(data, destination)
}

// Decode returns a value decoded with encoding/json/v2's strict defaults.
func (Codec) Decode[T any](data []byte) (T, error) {
	var destination T
	err := jsonv2.Unmarshal(data, &destination)
	return destination, err
}

// Marshal and Unmarshal preserve the familiar call shape while routing through
// the shared codec.
// Marshal encodes one value with the existing wire format.
func Marshal[T any](value T) ([]byte, error) {
	return Wire.Marshal(value)
}

// Unmarshal decodes one value with exact field-name matching.
func Unmarshal(data []byte, destination any) error {
	return jsonv2.Unmarshal(data, destination)
}

// Decoder reads one JSON value with encoding/json/v2's strict decoding rules.
type Decoder struct {
	reader io.Reader
}

// NewDecoder returns a v2-backed decoder for a single JSON value.
func NewDecoder(reader io.Reader) *Decoder {
	return &Decoder{reader: reader}
}

// Decode reads one value from the reader with strict v2 rules.
func (decoder *Decoder) Decode(destination any) error {
	return jsonv2.UnmarshalRead(decoder.reader, destination)
}

// Valid reports whether data is one valid JSON value under v2 rules.
func Valid(data []byte) bool {
	var value any
	return jsonv2.Unmarshal(data, &value) == nil
}
