package categories

type Category struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Type  *string `json:"type"`
	Icon  *string `json:"icon"`
	Color *string `json:"color"`
}

type CreateCategory struct {
	Name  string
	Type  *string
	Icon  *string
	Color *string
}

type categoryFieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
