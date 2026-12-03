import (
	// ... existing imports
	"math"
	"strconv"
)

// convertPriceStringToCents safely converts "450.00" or "450" to int64 45000
func convertPriceStringToCents(priceStr string) (int64, error) {
	// Remove any existing $ signs or commas just in case
	cleaned := strings.ReplaceAll(priceStr, "$", "")
	cleaned = strings.ReplaceAll(cleaned, ",", "")
	cleaned = strings.TrimSpace(cleaned)

	// Convert string to float
	priceFloat, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid price format")
	}

	// IMPORTANT: Financial rounding to avoid floating point errors.
	// Multiply by 100 to get cents, round to nearest whole number.
	cents := int64(math.Round(priceFloat * 100))

	if cents <= 0 {
		return 0, fmt.Errorf("price must be greater than zero")
	}

	return cents, nil
}
