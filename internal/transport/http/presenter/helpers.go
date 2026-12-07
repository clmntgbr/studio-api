package presenter

func optionalNonEmptyString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
