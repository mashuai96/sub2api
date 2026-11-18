package service

// VideoParameterError describes configured/protocol limits, not an inferred
// provider guarantee. Only non-secret parameter values belong in this payload.
type VideoParameterError struct {
	Model      string
	Param      string
	Received   any
	Allowed    any
	Source     string
	Message    string
	Cause      error
	OmitFields []string
}

func (e *VideoParameterError) Error() string { return e.Message }
func (e *VideoParameterError) Unwrap() error { return e.Cause }

func videoParameterError(model, param string, received, allowed any, message string, cause error) error {
	return &VideoParameterError{
		Model: model, Param: param, Received: received, Allowed: allowed,
		Source: "configured_model_capabilities", Message: message, Cause: cause,
	}
}

func unsupportedVideoFieldsError(model, param string, fields, allowed []string, message string) error {
	result := &VideoParameterError{Model: model, Param: param, Received: fields, Allowed: allowed,
		Source: "configured_model_capabilities", Message: message}
	for _, field := range fields {
		if field != "generate_audio" && field != "watermark" {
			return result
		}
	}
	result.OmitFields = append([]string(nil), fields...)
	result.Message += "; omit these fields entirely (false still supplies a value). Without a supported control, audio or watermark behavior is not guaranteed"
	return result
}
