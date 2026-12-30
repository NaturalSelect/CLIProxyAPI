package auth

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/credentialweight"
)

// NOTE: WeightsFromMultipliers uses a common decimal scale so integer weights preserve the input ratios exactly.
func WeightsFromMultipliers(multipliers []string) ([]int64, error) {
	weights := make([]int64, len(multipliers))
	places := make([]int, len(multipliers))
	maxPlaces := 0
	for i, value := range multipliers {
		whole, fraction, _ := strings.Cut(value, ".")
		if whole == "" && fraction != "" {
			whole = "0"
		}
		fraction = strings.TrimRight(fraction, "0")
		digits, err := strconv.ParseUint(whole+fraction, 10, 63)
		if err != nil {
			return nil, fmt.Errorf("multiplier %d must be a non-negative decimal", i+1)
		}
		weights[i] = int64(digits)
		places[i] = len(fraction)
		maxPlaces = max(maxPlaces, places[i])
	}

	hasPositive := false
	for i, weight := range weights {
		if weight == 0 {
			continue
		}
		hasPositive = true
		for p := places[i]; p < maxPlaces; p++ {
			if weight > credentialweight.Max/10 {
				return nil, fmt.Errorf("multiplier %d scales above the maximum weight of %d", i+1, credentialweight.Max)
			}
			weight *= 10
		}
		if _, err := credentialweight.Normalize(weight); err != nil {
			return nil, fmt.Errorf("multiplier %d: %w", i+1, err)
		}
		weights[i] = weight
	}
	if !hasPositive {
		return nil, fmt.Errorf("at least one multiplier must be positive")
	}
	return weights, nil
}

// ValidateAuthWeight validates every explicit credential weight source.
func ValidateAuthWeight(auth *Auth) error {
	if auth == nil {
		return nil
	}
	if rawWeight, ok := auth.Attributes[AttributeWeight]; ok {
		if _, errParse := credentialweight.ParseString(rawWeight); errParse != nil {
			return fmt.Errorf("invalid attributes weight: %w", errParse)
		}
	}
	if rawWeight, ok := auth.Metadata[AttributeWeight]; ok {
		if _, errParse := credentialweight.ParseValue(rawWeight); errParse != nil {
			return fmt.Errorf("invalid metadata weight: %w", errParse)
		}
	}
	return nil
}

// ApplyAuthWeightMetadata validates the auth and applies a source metadata weight.
func ApplyAuthWeightMetadata(auth *Auth, metadata map[string]any) error {
	if errWeight := ValidateAuthWeight(auth); errWeight != nil {
		return errWeight
	}
	if auth == nil || metadata == nil {
		return nil
	}
	rawWeight, ok := metadata[AttributeWeight]
	if !ok {
		return nil
	}
	weight, errParse := credentialweight.ParseValue(rawWeight)
	if errParse != nil {
		return fmt.Errorf("invalid metadata weight: %w", errParse)
	}
	if auth.Attributes == nil {
		auth.Attributes = make(map[string]string)
	}
	auth.Attributes[AttributeWeight] = strconv.FormatInt(weight, 10)
	return nil
}

// RoutingWeight returns the effective weight and whether a valid explicit
// override was present. An invalid legacy override stays out of weighted pools.
func (a *Auth) RoutingWeight() (int64, bool) {
	if a != nil {
		if raw := strings.TrimSpace(a.Attributes[AttributeWeight]); raw != "" {
			weight, err := credentialweight.ParseString(raw)
			return weight, err == nil
		}
		if raw, ok := a.Metadata[AttributeWeight]; ok {
			weight, err := credentialweight.ParseValue(raw)
			return weight, err == nil
		}
	}
	return credentialweight.Default, false
}
